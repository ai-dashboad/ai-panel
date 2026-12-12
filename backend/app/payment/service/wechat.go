package service

import (
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

const wechatAPIBase = "https://api.mch.weixin.qq.com"

// WeChat Pay v3 Native (code_url).
// Request signing: RSA-SHA256 with the merchant key. Notify authenticity: the Wechatpay-Signature
// header is verified (RSA-SHA256 over "timestamp\nnonce\nbody\n") against the platform certificate
// named by Wechatpay-Serial (downloaded from GET /v3/certificates, cached, see wechat_cert.go), the
// timestamp must be within 5 minutes, and only then is the resource decrypted with the APIv3 key
// (AES-256-GCM). Any failure rejects the notify (fail closed).
type wechatProvider struct {
	mchID    string
	appID    string
	serialNo string
	apiV3Key string
	apiBase  string
	priv     *rsa.PrivateKey
	privErr  error
	deps     *Deps
	// fetchCerts overrides the platform-certificate source (tests); nil = GET /v3/certificates.
	fetchCerts wechatCertFetcher
	// certCache overrides the shared certificate cache (tests); nil = process-wide cache.
	certCache *wechatCertCache
}

func wechatSpec() Spec {
	return Spec{
		Code: ProviderWechat,
		Fields: []FieldSpec{
			{Key: "mchId", Required: true},
			{Key: "appId", Required: true},
			{Key: "serialNo", Required: true},
			{Key: "privateKey", Secret: true, Required: true, Multiline: true},
			{Key: "apiV3Key", Secret: true, Required: true},
		},
		Channels: func(Config) []string { return nil },
		Kind:     func(Config) string { return "qr" },
		New:      func(cfg Config, deps *Deps) Provider { return newWechat(cfg, deps) },
	}
}

func newWechat(cfg Config, deps *Deps) *wechatProvider {
	p := &wechatProvider{
		mchID:    strings.TrimSpace(cfg.get("mchId")),
		appID:    strings.TrimSpace(cfg.get("appId")),
		serialNo: strings.TrimSpace(cfg.get("serialNo")),
		apiV3Key: strings.TrimSpace(cfg.get("apiV3Key")),
		apiBase:  wechatAPIBase,
		deps:     deps,
	}
	p.priv, p.privErr = parseRSAPrivateKey(cfg.get("privateKey"))
	return p
}

func (p *wechatProvider) Code() string { return ProviderWechat }

// wechatAuthorization builds the v3 Authorization header value.
func (p *wechatProvider) wechatAuthorization(method, urlPath string, body []byte, ts int64, nonce string) (string, error) {
	if p.privErr != nil {
		return "", fmt.Errorf("wechat private key: %w", p.privErr)
	}
	msg := method + "\n" + urlPath + "\n" + strconv.FormatInt(ts, 10) + "\n" + nonce + "\n" + string(body) + "\n"
	h := sha256.Sum256([]byte(msg))
	sig, err := rsa.SignPKCS1v15(rand.Reader, p.priv, crypto.SHA256, h[:])
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`WECHATPAY2-SHA256-RSA2048 mchid="%s",nonce_str="%s",signature="%s",timestamp="%d",serial_no="%s"`,
		p.mchID, nonce, base64.StdEncoding.EncodeToString(sig), ts, p.serialNo), nil
}

func (p *wechatProvider) CreatePayment(ctx context.Context, o *data.PaymentOrder, env CreateEnv) (*PayResult, error) {
	fen := int64(math.Round(o.AmountCNY * 100))
	if fen < 1 {
		return nil, errors.New("amount too small")
	}
	payload := map[string]interface{}{
		"appid":        p.appID,
		"mchid":        p.mchID,
		"description":  env.Subject,
		"out_trade_no": o.OrderNo,
		"time_expire":  o.ExpiresAt.In(beijing).Format("2006-01-02T15:04:05-07:00"),
		"notify_url":   env.NotifyURL,
		"amount":       map[string]interface{}{"total": fen, "currency": "CNY"},
	}
	body, _ := json.Marshal(payload)
	const path = "/v3/pay/transactions/native"
	auth, err := p.wechatAuthorization(http.MethodPost, path, body, p.deps.now().Unix(), randHex(16))
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.apiBase+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := p.deps.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("wechat request failed: %w", err)
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		CodeURL string `json:"code_url"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(rb, &out)
	if resp.StatusCode/100 != 2 || out.CodeURL == "" {
		return nil, fmt.Errorf("wechat error (%d): %s %s", resp.StatusCode, out.Code, out.Message)
	}
	return &PayResult{QRCode: out.CodeURL, PayAmount: round2(o.AmountCNY), Currency: "CNY"}, nil
}

// wechatDecrypt decrypts a notify resource (AEAD_AES_256_GCM). Fails if the tag does not verify.
func wechatDecrypt(apiV3Key, nonce, associatedData, ciphertextB64 string) ([]byte, error) {
	if len(apiV3Key) != 32 {
		return nil, errors.New("wechat apiV3Key must be 32 bytes")
	}
	ct, err := base64.StdEncoding.DecodeString(ciphertextB64)
	if err != nil {
		return nil, ErrBadSignature
	}
	block, err := aes.NewCipher([]byte(apiV3Key))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, ErrBadSignature
	}
	plain, err := gcm.Open(nil, []byte(nonce), ct, []byte(associatedData))
	if err != nil {
		return nil, ErrBadSignature
	}
	return plain, nil
}

func (p *wechatProvider) VerifyNotify(r *http.Request) (*NotifyResult, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if err := p.verifyNotifySignature(r.Context(), r.Header, body); err != nil {
		return nil, err
	}
	var env struct {
		EventType string `json:"event_type"`
		Resource  struct {
			Algorithm      string `json:"algorithm"`
			Ciphertext     string `json:"ciphertext"`
			AssociatedData string `json:"associated_data"`
			Nonce          string `json:"nonce"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, errors.New("wechat: bad notify json")
	}
	if env.Resource.Algorithm != "AEAD_AES_256_GCM" {
		return nil, errors.New("wechat: unsupported algorithm")
	}
	plain, err := wechatDecrypt(p.apiV3Key, env.Resource.Nonce, env.Resource.AssociatedData, env.Resource.Ciphertext)
	if err != nil {
		return nil, err
	}
	var tx struct {
		MchID         string `json:"mchid"`
		AppID         string `json:"appid"`
		OutTradeNo    string `json:"out_trade_no"`
		TransactionID string `json:"transaction_id"`
		TradeState    string `json:"trade_state"`
		Amount        struct {
			Total    int64  `json:"total"`
			Currency string `json:"currency"`
		} `json:"amount"`
	}
	if err := json.Unmarshal(plain, &tx); err != nil {
		return nil, errors.New("wechat: bad resource json")
	}
	if tx.MchID != p.mchID {
		return nil, errors.New("wechat: mchid mismatch")
	}
	return &NotifyResult{
		OrderNo: tx.OutTradeNo, TradeNo: tx.TransactionID,
		Amount: float64(tx.Amount.Total) / 100, Currency: "CNY",
		Paid: env.EventType == "TRANSACTION.SUCCESS" && tx.TradeState == "SUCCESS",
		Raw:  string(plain),
	}, nil
}

func (p *wechatProvider) AckSuccess(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"code":"SUCCESS","message":"成功"}`))
}

func (p *wechatProvider) AckFailure(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte(`{"code":"FAIL","message":"verify failed"}`))
}
