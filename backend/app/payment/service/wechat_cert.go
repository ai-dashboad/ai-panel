package service

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// wechatNotifyTolerance is the max |now - Wechatpay-Timestamp| accepted for a notify.
	wechatNotifyTolerance = 5 * time.Minute
	// wechatCertTTL is how long a downloaded platform certificate set is trusted before a refresh.
	wechatCertTTL = 12 * time.Hour
	// wechatCertMinRefetch rate-limits refetches triggered by unknown serials (forged headers must not
	// be able to turn the notify endpoint into a request amplifier against api.mch.weixin.qq.com).
	wechatCertMinRefetch = 30 * time.Second
)

// wechatCertFetcher returns the WeChat Pay platform public keys by certificate serial number (upper-case hex).
// Production uses wechatProvider.downloadCerts; tests inject their own.
type wechatCertFetcher func(ctx context.Context) (map[string]*rsa.PublicKey, error)

// wechatCertCache caches platform certificates. It is shared by all provider instances of the same
// merchant configuration because providers are rebuilt per request.
type wechatCertCache struct {
	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time // last successful fetch
	triedAt   time.Time // last fetch attempt (success or failure)
}

func newWechatCertCache() *wechatCertCache { return &wechatCertCache{} }

var (
	wechatCachesMu sync.Mutex
	wechatCaches   = map[string]*wechatCertCache{}
)

// sharedWechatCache returns the process-wide cache for a merchant/gateway/key combination.
func sharedWechatCache(mchID, apiBase, apiV3Key string) *wechatCertCache {
	sum := sha256.Sum256([]byte(apiV3Key))
	k := mchID + "|" + apiBase + "|" + fmt.Sprintf("%x", sum[:8])
	wechatCachesMu.Lock()
	defer wechatCachesMu.Unlock()
	c := wechatCaches[k]
	if c == nil {
		c = newWechatCertCache()
		wechatCaches[k] = c
	}
	return c
}

// lookup returns the platform key for serial, refreshing the set when stale or when the serial is unknown
// (certificate rotation). Fails closed on any problem.
func (c *wechatCertCache) lookup(ctx context.Context, serial string, now time.Time, fetch wechatCertFetcher) (*rsa.PublicKey, error) {
	serial = strings.ToUpper(strings.TrimSpace(serial))
	if serial == "" {
		return nil, errors.New("wechat: missing Wechatpay-Serial")
	}
	if fetch == nil {
		return nil, errors.New("wechat: no platform certificate source")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	fresh := c.keys != nil && now.Sub(c.fetchedAt) < wechatCertTTL
	if fresh {
		if k := c.keys[serial]; k != nil {
			return k, nil
		}
	}
	// Stale cache or unknown serial: refresh, but not more often than wechatCertMinRefetch.
	if !c.triedAt.IsZero() && now.Sub(c.triedAt) < wechatCertMinRefetch {
		if fresh {
			return nil, errors.New("wechat: unknown platform certificate serial")
		}
		return nil, errors.New("wechat: platform certificates unavailable")
	}
	c.triedAt = now
	keys, err := fetch(ctx)
	if err != nil {
		return nil, fmt.Errorf("wechat: fetch platform certificates: %w", err)
	}
	if len(keys) == 0 {
		return nil, errors.New("wechat: no platform certificates returned")
	}
	norm := make(map[string]*rsa.PublicKey, len(keys))
	for s, k := range keys {
		norm[strings.ToUpper(s)] = k
	}
	c.keys, c.fetchedAt = norm, now
	if k := norm[serial]; k != nil {
		return k, nil
	}
	return nil, errors.New("wechat: unknown platform certificate serial")
}

// downloadCerts calls GET /v3/certificates (signed with the merchant key) and decrypts every returned
// certificate with the APIv3 key (AES-256-GCM). Expired / not-yet-valid certificates are skipped.
func (p *wechatProvider) downloadCerts(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	const path = "/v3/certificates"
	now := p.deps.now()
	auth, err := p.wechatAuthorization(http.MethodGet, path, nil, now.Unix(), randHex(16))
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.apiBase+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Accept", "application/json")
	resp, err := p.deps.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("certificates endpoint returned HTTP %d", resp.StatusCode)
	}
	return parseWechatCertificates(body, p.apiV3Key, now)
}

// parseWechatCertificates decodes a /v3/certificates response body into serial -> public key.
func parseWechatCertificates(body []byte, apiV3Key string, now time.Time) (map[string]*rsa.PublicKey, error) {
	var out struct {
		Data []struct {
			SerialNo    string `json:"serial_no"`
			EncryptCert struct {
				Algorithm      string `json:"algorithm"`
				Nonce          string `json:"nonce"`
				AssociatedData string `json:"associated_data"`
				Ciphertext     string `json:"ciphertext"`
			} `json:"encrypt_certificate"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, errors.New("bad certificates json")
	}
	keys := map[string]*rsa.PublicKey{}
	for _, d := range out.Data {
		if d.EncryptCert.Algorithm != "AEAD_AES_256_GCM" {
			continue
		}
		pemBytes, err := wechatDecrypt(apiV3Key, d.EncryptCert.Nonce, d.EncryptCert.AssociatedData, d.EncryptCert.Ciphertext)
		if err != nil {
			return nil, fmt.Errorf("decrypt certificate %s: %w", d.SerialNo, err)
		}
		block, _ := pem.Decode(pemBytes)
		if block == nil {
			return nil, fmt.Errorf("certificate %s is not PEM", d.SerialNo)
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse certificate %s: %w", d.SerialNo, err)
		}
		if now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
			continue
		}
		pub, ok := cert.PublicKey.(*rsa.PublicKey)
		if !ok {
			continue
		}
		keys[strings.ToUpper(d.SerialNo)] = pub
	}
	if len(keys) == 0 {
		return nil, errors.New("no usable platform certificates in response")
	}
	return keys, nil
}

// verifyNotifySignature authenticates a WeChat Pay v3 callback: timestamp freshness, then RSA-SHA256 over
// "timestamp\nnonce\nbody\n" with the platform certificate named by Wechatpay-Serial. Fails closed.
func (p *wechatProvider) verifyNotifySignature(ctx context.Context, h http.Header, body []byte) error {
	ts := strings.TrimSpace(h.Get("Wechatpay-Timestamp"))
	nonce := strings.TrimSpace(h.Get("Wechatpay-Nonce"))
	sigB64 := strings.TrimSpace(h.Get("Wechatpay-Signature"))
	serial := strings.TrimSpace(h.Get("Wechatpay-Serial"))
	if ts == "" || nonce == "" || sigB64 == "" || serial == "" {
		return fmt.Errorf("wechat: missing signature headers: %w", ErrBadSignature)
	}
	if st := strings.TrimSpace(h.Get("Wechatpay-Signature-Type")); st != "" && st != "WECHATPAY2-SHA256-RSA2048" {
		return fmt.Errorf("wechat: unsupported signature type %q: %w", st, ErrBadSignature)
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return fmt.Errorf("wechat: bad timestamp: %w", ErrBadSignature)
	}
	now := p.deps.now()
	if d := now.Sub(time.Unix(sec, 0)); d > wechatNotifyTolerance || d < -wechatNotifyTolerance {
		return fmt.Errorf("wechat: timestamp outside tolerance: %w", ErrBadSignature)
	}
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		return fmt.Errorf("wechat: bad signature encoding: %w", ErrBadSignature)
	}
	fetch := p.fetchCerts
	if fetch == nil {
		fetch = p.downloadCerts
	}
	cache := p.certCache
	if cache == nil {
		cache = sharedWechatCache(p.mchID, p.apiBase, p.apiV3Key)
	}
	pub, err := cache.lookup(ctx, serial, now, fetch)
	if err != nil {
		return err
	}
	h256 := sha256.Sum256([]byte(ts + "\n" + nonce + "\n" + string(body) + "\n"))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, h256[:], sig); err != nil {
		return ErrBadSignature
	}
	return nil
}
