package service

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

// =====================================================================
// WeChat Pay v3: platform-certificate notify verification
// =====================================================================

const wxTestKey = "0123456789abcdef0123456789abcdef"

var wxTestNow = time.Unix(1_800_000_000, 0)

type wxPlatform struct {
	serial string
	priv   *rsa.PrivateKey
	certPE string // PEM certificate
}

func newWxPlatform(t *testing.T, serial string) *wxPlatform {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(42), Subject: pkix.Name{CommonName: "wechatpay-platform-test"},
		NotBefore: wxTestNow.Add(-24 * time.Hour), NotAfter: wxTestNow.Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	return &wxPlatform{serial: serial, priv: k,
		certPE: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
}

// certificatesJSON builds a /v3/certificates response for the platform.
func (pl *wxPlatform) certificatesJSON(t *testing.T, apiV3Key string) []byte {
	t.Helper()
	nonce := "certnonce123"
	b, _ := json.Marshal(map[string]interface{}{"data": []interface{}{map[string]interface{}{
		"serial_no": pl.serial, "effective_time": "x", "expire_time": "y",
		"encrypt_certificate": map[string]interface{}{
			"algorithm": "AEAD_AES_256_GCM", "nonce": nonce, "associated_data": "certificate",
			"ciphertext": wechatEncrypt(t, apiV3Key, nonce, "certificate", []byte(pl.certPE)),
		},
	}}})
	return b
}

func (pl *wxPlatform) sign(ts, nonce string, body []byte) string {
	h := sha256.Sum256([]byte(ts + "\n" + nonce + "\n" + string(body) + "\n"))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, pl.priv, crypto.SHA256, h[:])
	return base64.StdEncoding.EncodeToString(sig)
}

func wxNotifyBody(t *testing.T, orderNo string) []byte {
	t.Helper()
	plain, _ := json.Marshal(map[string]interface{}{
		"mchid": "1900000", "appid": "wx1", "out_trade_no": orderNo, "transaction_id": "4200X",
		"trade_state": "SUCCESS", "amount": map[string]interface{}{"total": 7200, "currency": "CNY"},
	})
	nonce := "abcdef123456"
	b, _ := json.Marshal(map[string]interface{}{
		"id": "n1", "event_type": "TRANSACTION.SUCCESS",
		"resource": map[string]interface{}{"algorithm": "AEAD_AES_256_GCM", "associated_data": "transaction",
			"nonce": nonce, "ciphertext": wechatEncrypt(t, wxTestKey, nonce, "transaction", plain)},
	})
	return b
}

func (pl *wxPlatform) request(body []byte, ts int64) *http.Request {
	tss := strconv.FormatInt(ts, 10)
	r := httptest.NewRequest("POST", "/n", bytes.NewReader(body))
	r.Header.Set("Wechatpay-Timestamp", tss)
	r.Header.Set("Wechatpay-Nonce", "nonce-xyz")
	r.Header.Set("Wechatpay-Serial", pl.serial)
	r.Header.Set("Wechatpay-Signature", pl.sign(tss, "nonce-xyz", body))
	return r
}

func newWxProvider(t *testing.T, fetch wechatCertFetcher) *wechatProvider {
	t.Helper()
	priv, _, _ := rsaKeyPair(t)
	p := newWechat(Config{"mchId": "1900000", "appId": "wx1", "serialNo": "SER", "privateKey": priv, "apiV3Key": wxTestKey},
		&Deps{Now: func() time.Time { return wxTestNow }})
	p.certCache = newWechatCertCache()
	p.fetchCerts = fetch
	return p
}

func staticFetcher(pl *wxPlatform) wechatCertFetcher {
	return func(context.Context) (map[string]*rsa.PublicKey, error) {
		return map[string]*rsa.PublicKey{pl.serial: &pl.priv.PublicKey}, nil
	}
}

func TestWechatNotifySignatureVerified(t *testing.T) {
	pl := newWxPlatform(t, "PLATSERIAL01")
	p := newWxProvider(t, staticFetcher(pl))
	body := wxNotifyBody(t, "ORD9")

	res, err := p.VerifyNotify(pl.request(body, wxTestNow.Unix()))
	if err != nil || !res.Paid || res.OrderNo != "ORD9" || res.TradeNo != "4200X" || res.Amount != 72 {
		t.Fatalf("%+v %v", res, err)
	}

	// Valid ciphertext but forged envelope signature (attacker knows nothing of the platform key).
	evil := newWxPlatform(t, "PLATSERIAL01")
	if _, err := p.VerifyNotify(evil.request(body, wxTestNow.Unix())); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("forged signature accepted: %v", err)
	}
	// Tampered body (signature no longer matches).
	r := pl.request(body, wxTestNow.Unix())
	tampered := bytes.Replace(body, []byte(`"n1"`), []byte(`"n2"`), 1)
	r.Body = httptest.NewRequest("POST", "/", bytes.NewReader(tampered)).Body
	if _, err := p.VerifyNotify(r); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("tampered body accepted: %v", err)
	}
	// Missing each header.
	for _, h := range []string{"Wechatpay-Timestamp", "Wechatpay-Nonce", "Wechatpay-Signature", "Wechatpay-Serial"} {
		r := pl.request(body, wxTestNow.Unix())
		r.Header.Del(h)
		if _, err := p.VerifyNotify(r); err == nil {
			t.Fatalf("accepted without %s", h)
		}
	}
	// Garbage signature / unsupported signature type.
	r = pl.request(body, wxTestNow.Unix())
	r.Header.Set("Wechatpay-Signature", "!!!notbase64")
	if _, err := p.VerifyNotify(r); err == nil {
		t.Fatal("garbage signature accepted")
	}
	r = pl.request(body, wxTestNow.Unix())
	r.Header.Set("Wechatpay-Signature-Type", "WECHATPAY2-SM2-WITH-SM3")
	if _, err := p.VerifyNotify(r); err == nil {
		t.Fatal("unsupported signature type accepted")
	}
}

func TestWechatNotifyTimestampWindow(t *testing.T) {
	pl := newWxPlatform(t, "PLATSERIAL01")
	p := newWxProvider(t, staticFetcher(pl))
	body := wxNotifyBody(t, "ORD9")
	for name, ts := range map[string]int64{
		"4m ago ok": wxTestNow.Unix() - 240, "4m ahead ok": wxTestNow.Unix() + 240,
	} {
		if _, err := p.VerifyNotify(pl.request(body, ts)); err != nil {
			t.Fatalf("%s rejected: %v", name, err)
		}
	}
	for name, ts := range map[string]int64{
		"6m ago": wxTestNow.Unix() - 360, "6m ahead": wxTestNow.Unix() + 360, "replay 1d": wxTestNow.Unix() - 86400,
	} {
		if _, err := p.VerifyNotify(pl.request(body, ts)); !errors.Is(err, ErrBadSignature) {
			t.Fatalf("%s accepted: %v", name, err)
		}
	}
}

func TestWechatNotifyFailsClosed(t *testing.T) {
	pl := newWxPlatform(t, "PLATSERIAL01")
	body := wxNotifyBody(t, "ORD9")

	// Certificate source errors -> reject.
	p := newWxProvider(t, func(context.Context) (map[string]*rsa.PublicKey, error) { return nil, errors.New("boom") })
	if _, err := p.VerifyNotify(pl.request(body, wxTestNow.Unix())); err == nil {
		t.Fatal("accepted although certificates unavailable")
	}
	// Certificate source returns nothing -> reject.
	p = newWxProvider(t, func(context.Context) (map[string]*rsa.PublicKey, error) { return nil, nil })
	if _, err := p.VerifyNotify(pl.request(body, wxTestNow.Unix())); err == nil {
		t.Fatal("accepted with empty certificate set")
	}
	// Unknown serial -> reject.
	p = newWxProvider(t, staticFetcher(pl))
	r := pl.request(body, wxTestNow.Unix())
	r.Header.Set("Wechatpay-Serial", "UNKNOWN")
	if _, err := p.VerifyNotify(r); err == nil {
		t.Fatal("accepted unknown serial")
	}
	// No fetcher and unusable merchant key (cannot sign the cert request) -> reject, no panic.
	bad := newWechat(Config{"mchId": "1900000", "appId": "wx1", "serialNo": "S", "privateKey": "garbage", "apiV3Key": wxTestKey},
		&Deps{Now: func() time.Time { return wxTestNow }})
	bad.certCache = newWechatCertCache()
	if _, err := bad.VerifyNotify(pl.request(body, wxTestNow.Unix())); err == nil {
		t.Fatal("accepted without any certificate source")
	}
}

func TestWechatCertCacheAndRotation(t *testing.T) {
	old := newWxPlatform(t, "OLD")
	next := newWxPlatform(t, "NEW")
	var calls atomic.Int32
	var cur = old
	now := wxTestNow
	p := newWxProvider(t, func(context.Context) (map[string]*rsa.PublicKey, error) {
		calls.Add(1)
		return map[string]*rsa.PublicKey{cur.serial: &cur.priv.PublicKey}, nil
	})
	p.deps = &Deps{Now: func() time.Time { return now }}
	body := wxNotifyBody(t, "ORD9")
	req := func(pl *wxPlatform) *http.Request { return pl.request(body, now.Unix()) }

	if _, err := p.VerifyNotify(req(old)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.VerifyNotify(req(old)); err != nil || calls.Load() != 1 {
		t.Fatalf("cache not used: calls=%d err=%v", calls.Load(), err)
	}
	// Unknown serial right after a fetch must NOT trigger another download (rate limit).
	cur = next
	if _, err := p.VerifyNotify(req(next)); err == nil || calls.Load() != 1 {
		t.Fatalf("refetch not rate limited: calls=%d err=%v", calls.Load(), err)
	}
	// After the min interval the rotated certificate is picked up.
	now = now.Add(time.Minute)
	if _, err := p.VerifyNotify(req(next)); err != nil || calls.Load() != 2 {
		t.Fatalf("rotation not handled: calls=%d err=%v", calls.Load(), err)
	}
	// Cache expires after the TTL and is refreshed.
	now = now.Add(wechatCertTTL + time.Minute)
	if _, err := p.VerifyNotify(req(next)); err != nil || calls.Load() != 3 {
		t.Fatalf("ttl refresh missing: calls=%d err=%v", calls.Load(), err)
	}
}

func TestWechatDownloadCertsHTTP(t *testing.T) {
	pl := newWxPlatform(t, "PLATSERIAL01")
	var gotAuth, gotPath, gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath, gotMethod = r.Header.Get("Authorization"), r.URL.Path, r.Method
		_, _ = w.Write(pl.certificatesJSON(t, wxTestKey))
	}))
	defer srv.Close()

	p := newWxProvider(t, nil) // no injected fetcher: use the real downloader against httptest
	p.apiBase = srv.URL
	body := wxNotifyBody(t, "ORD9")
	res, err := p.VerifyNotify(pl.request(body, wxTestNow.Unix()))
	if err != nil || !res.Paid {
		t.Fatalf("%+v %v", res, err)
	}
	if gotMethod != "GET" || gotPath != "/v3/certificates" || !strings.HasPrefix(gotAuth, "WECHATPAY2-SHA256-RSA2048 ") {
		t.Fatalf("bad cert request: %s %s %q", gotMethod, gotPath, gotAuth)
	}
	// The cert request signature covers "GET\n/v3/certificates\nts\nnonce\n\n".
	get := func(k string) string {
		i := strings.Index(gotAuth, k+`="`)
		rest := gotAuth[i+len(k)+2:]
		return rest[:strings.Index(rest, `"`)]
	}
	merchPub := &p.priv.PublicKey
	msg := "GET\n/v3/certificates\n" + get("timestamp") + "\n" + get("nonce_str") + "\n\n"
	sig, _ := base64.StdEncoding.DecodeString(get("signature"))
	h := sha256.Sum256([]byte(msg))
	if err := rsa.VerifyPKCS1v15(merchPub, crypto.SHA256, h[:], sig); err != nil {
		t.Fatalf("certificate request signature invalid: %v", err)
	}
}

func TestParseWechatCertificatesRejects(t *testing.T) {
	pl := newWxPlatform(t, "S1")
	good := pl.certificatesJSON(t, wxTestKey)
	if keys, err := parseWechatCertificates(good, wxTestKey, wxTestNow); err != nil || keys["S1"] == nil {
		t.Fatalf("good: %v %v", keys, err)
	}
	// wrong APIv3 key -> GCM failure
	if _, err := parseWechatCertificates(good, "ffffffffffffffffffffffffffffffff", wxTestNow); err == nil {
		t.Fatal("decrypted with wrong key")
	}
	// expired certificate is not usable
	if _, err := parseWechatCertificates(good, wxTestKey, wxTestNow.Add(10*24*time.Hour)); err == nil {
		t.Fatal("expired certificate accepted")
	}
	if _, err := parseWechatCertificates([]byte("garbage"), wxTestKey, wxTestNow); err == nil {
		t.Fatal("garbage accepted")
	}
	// non-2xx from the endpoint
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer srv.Close()
	p := newWxProvider(t, nil)
	p.apiBase = srv.URL
	if _, err := p.downloadCerts(context.Background()); err == nil {
		t.Fatal("401 accepted")
	}
}

// =====================================================================
// Alipay: precreate response signature + notify field checks
// =====================================================================

func alipayPrecreateServer(t *testing.T, signer *rsa.PrivateKey, respJSON string, mutate func(sig string) string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sig := ""
		if signer != nil {
			sig, _ = rsa2Sign(signer, respJSON)
			if mutate != nil {
				sig = mutate(sig)
			}
		}
		out := `{"alipay_trade_precreate_response":` + respJSON + `,"sign":"` + sig + `"}`
		_, _ = w.Write([]byte(out))
	}))
}

func TestAlipayPrecreateResponseSignature(t *testing.T) {
	merchPriv, _, _ := rsaKeyPair(t)
	_, alipayPub, alipayPriv := rsaKeyPair(t)
	_, _, evil := rsaKeyPair(t)
	o := testOrder()
	// Note the deliberate raw whitespace/key order: the signature must cover the exact bytes.
	resp := `{"code":"10000", "msg":"Success","out_trade_no":"` + o.OrderNo + `","qr_code":"https://qr.alipay.com/abc"}`

	var gotMethod string
	run := func(signer *rsa.PrivateKey, body string, mutate func(string) string) (*PayResult, error) {
		srv := alipayPrecreateServer(t, signer, body, mutate)
		defer srv.Close()
		p := newAlipay(Config{"appId": "1", "privateKey": merchPriv, "alipayPublicKey": alipayPub, "gateway": srv.URL, "mode": "qr"}, &Deps{})
		gotMethod = "alipay.trade.precreate"
		return p.CreatePayment(context.Background(), o, CreateEnv{NotifyURL: "n", Subject: "s"})
	}

	res, err := run(alipayPriv, resp, nil)
	if err != nil || res.QRCode != "https://qr.alipay.com/abc" || gotMethod != "alipay.trade.precreate" {
		t.Fatalf("valid response rejected: %+v %v", res, err)
	}
	if _, err := run(evil, resp, nil); err == nil || !errors.Is(err, ErrBadSignature) {
		t.Fatalf("forged signature accepted: %v", err)
	}
	if _, err := run(nil, resp, nil); err == nil {
		t.Fatal("unsigned success response accepted")
	}
	if _, err := run(alipayPriv, resp, func(string) string { return "AAAA" }); err == nil {
		t.Fatal("garbage signature accepted")
	}
	// Signed with the real key but the body (qr_code) was swapped afterwards.
	swapped := strings.Replace(resp, "abc", "evil", 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sig, _ := rsa2Sign(alipayPriv, resp)
		_, _ = w.Write([]byte(`{"alipay_trade_precreate_response":` + swapped + `,"sign":"` + sig + `"}`))
	}))
	defer srv.Close()
	p := newAlipay(Config{"appId": "1", "privateKey": merchPriv, "alipayPublicKey": alipayPub, "gateway": srv.URL, "mode": "qr"}, &Deps{})
	if _, err := p.CreatePayment(context.Background(), o, CreateEnv{}); err == nil {
		t.Fatal("tampered qr_code accepted")
	}
	// Valid signature but for a different order (replay of another order's response).
	other := `{"code":"10000","msg":"Success","out_trade_no":"OTHER","qr_code":"https://qr.alipay.com/abc"}`
	if _, err := run(alipayPriv, other, nil); err == nil {
		t.Fatal("out_trade_no mismatch accepted")
	}
	// Business error is reported (not trusted, not a QR).
	if _, err := run(alipayPriv, `{"code":"40004","msg":"Business Failed","sub_msg":"bad"}`, nil); err == nil || !strings.Contains(err.Error(), "40004") {
		t.Fatalf("business error: %v", err)
	}
}

func alipaySignedNotify(t *testing.T, priv *rsa.PrivateKey, n map[string]string) *http.Request {
	t.Helper()
	content := joinSorted(n, func(k, v string) bool { return k != "sign_type" && k != "sign" && v != "" })
	sig, _ := rsa2Sign(priv, content)
	v := url.Values{}
	for k, val := range n {
		v.Set(k, val)
	}
	v.Set("sign", sig)
	r := httptest.NewRequest("POST", "/n", strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func TestAlipayNotifyFieldChecks(t *testing.T) {
	merchPriv, _, _ := rsaKeyPair(t)
	_, alipayPub, alipayPriv := rsaKeyPair(t)
	p := newAlipay(Config{"appId": "2021000", "privateKey": merchPriv, "alipayPublicKey": alipayPub}, &Deps{})
	base := func() map[string]string {
		return map[string]string{"app_id": "2021000", "out_trade_no": "ORD1", "trade_no": "T1", "total_amount": "72.00",
			"trade_status": "TRADE_SUCCESS", "sign_type": "RSA2"}
	}
	if res, err := p.VerifyNotify(alipaySignedNotify(t, alipayPriv, base())); err != nil || !res.Paid || res.OrderNo != "ORD1" || res.Amount != 72 {
		t.Fatalf("%+v %v", res, err)
	}
	n := base()
	n["app_id"] = "999"
	if _, err := p.VerifyNotify(alipaySignedNotify(t, alipayPriv, n)); err == nil {
		t.Fatal("foreign app_id accepted")
	}
	n = base()
	delete(n, "app_id")
	if _, err := p.VerifyNotify(alipaySignedNotify(t, alipayPriv, n)); err == nil {
		t.Fatal("missing app_id accepted")
	}
	n = base()
	n["total_amount"] = "abc"
	if _, err := p.VerifyNotify(alipaySignedNotify(t, alipayPriv, n)); err == nil {
		t.Fatal("unparseable total_amount accepted on paid notify")
	}
	n = base()
	delete(n, "out_trade_no")
	if _, err := p.VerifyNotify(alipaySignedNotify(t, alipayPriv, n)); err == nil {
		t.Fatal("missing out_trade_no accepted on paid notify")
	}
	// Unsigned
	r := httptest.NewRequest("POST", "/n", strings.NewReader("app_id=2021000&out_trade_no=ORD1&total_amount=72.00&trade_status=TRADE_SUCCESS"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := p.VerifyNotify(r); err == nil {
		t.Fatal("unsigned notify accepted")
	}
}

// End to end through the HTTP route: a validly signed Alipay notify with the wrong amount must not credit.
func TestAlipayNotifyAmountMismatchNotCredited(t *testing.T) {
	s, mux := newTestService(t)
	merchPriv, _, _ := rsaKeyPair(t)
	_, alipayPub, alipayPriv := rsaKeyPair(t)
	if err := applySettingsUpdate(s.DB, settingsUpdate{
		Global: &GlobalSettings{CnyPerUsd: 7.2, MinAmountCny: 1, MaxAmountCny: 1000, OrderTTLMinutes: 30},
		Providers: map[string]ProviderSettings{ProviderAlipay: {Enabled: true, Fields: map[string]string{
			"appId": "2021000", "privateKey": merchPriv, "alipayPublicKey": alipayPub, "mode": "page",
		}}},
	}); err != nil {
		t.Fatal(err)
	}
	o := createOrder(t, mux, 1, map[string]interface{}{"provider": "alipay", "purpose": "balance_topup", "amount": 72})
	send := func(app, amount string) int {
		r := alipaySignedNotify(t, alipayPriv, map[string]string{"app_id": app, "out_trade_no": o.OrderNo, "trade_no": "T9",
			"total_amount": amount, "trade_status": "TRADE_SUCCESS", "sign_type": "RSA2"})
		r.URL.Path = "/api/v1/payment/notify/alipay"
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		return rec.Code
	}
	if code := send("2021000", "0.01"); code == 200 {
		t.Fatal("amount mismatch acked")
	}
	if code := send("other-app", "72.00"); code == 200 {
		t.Fatal("foreign app_id acked")
	}
	if bal, n := balanceOf(s, 1); bal != 0 || n != 0 {
		t.Fatalf("credited on rejected notify: %v %d", bal, n)
	}
	if code := send("2021000", "72.00"); code != 200 {
		t.Fatalf("valid notify rejected: %d", code)
	}
	if bal, n := balanceOf(s, 1); n != 1 || bal <= 0 {
		t.Fatalf("not credited: %v %d", bal, n)
	}
}

// =====================================================================
// Secrets at rest
// =====================================================================

func setSecretEnv(t *testing.T, secretKey, jwt string) {
	t.Helper()
	t.Setenv(envSecretKey, secretKey)
	t.Setenv(envJWTSecret, jwt)
}

func rawProviderRow(t *testing.T, s *PaymentService, code string) ProviderSettings {
	t.Helper()
	var row data.PaymentSetting
	if err := s.DB.Where("setting_key = ?", code).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	var ps ProviderSettings
	if err := json.Unmarshal([]byte(row.Value), &ps); err != nil {
		t.Fatal(err)
	}
	return ps
}

func TestSecretCryptoRoundTrip(t *testing.T) {
	c1, err := encryptSecretWith("material", "sk_live_abc")
	if err != nil || !strings.HasPrefix(c1, secretPrefix) || strings.Contains(c1, "sk_live_abc") {
		t.Fatalf("bad ciphertext %q %v", c1, err)
	}
	c2, _ := encryptSecretWith("material", "sk_live_abc")
	if c1 == c2 {
		t.Fatal("nonce reuse: identical ciphertexts")
	}
	if pt, err := decryptSecretWith("material", c1); err != nil || pt != "sk_live_abc" {
		t.Fatalf("round trip: %q %v", pt, err)
	}
	if _, err := decryptSecretWith("other", c1); err == nil {
		t.Fatal("decrypted with wrong key")
	}
	if _, err := decryptSecretWith("", c1); err == nil {
		t.Fatal("decrypted without key")
	}
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(c1, secretPrefix))
	raw[len(raw)-1] ^= 1
	if _, err := decryptSecretWith("material", secretPrefix+base64.StdEncoding.EncodeToString(raw)); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
	if pt, err := decryptSecretWith("material", "plain"); err != nil || pt != "plain" {
		t.Fatalf("plaintext passthrough: %q %v", pt, err)
	}
	if e, _ := encryptSecretWith("material", ""); e != "" {
		t.Fatal("empty must stay empty")
	}
}

func TestSecretKeyPrecedence(t *testing.T) {
	setSecretEnv(t, "", "")
	if m, _ := secretKeyMaterial(); m != "" {
		t.Fatal("expected no key")
	}
	setSecretEnv(t, "", "jwt")
	if m, src := secretKeyMaterial(); m != "jwt" || src != envJWTSecret {
		t.Fatalf("jwt fallback: %q %q", m, src)
	}
	setSecretEnv(t, "dedicated", "jwt")
	if m, src := secretKeyMaterial(); m != "dedicated" || src != envSecretKey {
		t.Fatalf("dedicated key: %q %q", m, src)
	}
}

func TestSettingsEncryptedAtRest(t *testing.T) {
	setSecretEnv(t, "unit-test-secret", "")
	s, mux := newTestService(t)
	enableEpay(t, s)

	ps := rawProviderRow(t, s, ProviderEpay)
	if !strings.HasPrefix(ps.Fields["merchantKey"], secretPrefix) || strings.Contains(ps.Fields["merchantKey"], "k3y") {
		t.Fatalf("merchantKey not encrypted at rest: %q", ps.Fields["merchantKey"])
	}
	if ps.Fields["pid"] != "1001" { // non-secret fields stay readable
		t.Fatalf("non-secret field altered: %q", ps.Fields["pid"])
	}
	// Transparent decrypt on read: provider works and the notify HMAC uses the plaintext key.
	if got := loadProvider(s.DB, ProviderEpay).Fields["merchantKey"]; got != "k3y" {
		t.Fatalf("decrypt on read: %q", got)
	}
	o := createOrder(t, mux, 1, map[string]interface{}{"provider": "epay", "channel": "alipay", "purpose": "balance_topup", "amount": 72})
	if rec := epayNotify(mux, o.OrderNo, "72.00", "k3y"); rec.Body.String() != "success" {
		t.Fatalf("notify with decrypted key failed: %s", rec.Body.String())
	}

	// Admin GET never leaks plaintext or ciphertext.
	env, rec := call(t, mux, "GET", "/api/v1/admin/payment/settings", nil, 9, "admin")
	if env.Code != 200 {
		t.Fatalf("admin get: %d %s", env.Code, env.Msg)
	}
	body := rec.Body.String()
	if strings.Contains(body, "k3y") || strings.Contains(body, secretPrefix) || !strings.Contains(body, MaskedSecret) {
		t.Fatalf("admin settings leak or lack mask: %s", body)
	}

	// Saving the masked value keeps the old secret (re-encrypted with a fresh nonce).
	if err := applySettingsUpdate(s.DB, settingsUpdate{Providers: map[string]ProviderSettings{
		ProviderEpay: {Enabled: true, Fields: map[string]string{"apiUrl": "https://pay.example.com", "pid": "1001", "merchantKey": MaskedSecret, "types": "alipay"}},
	}}); err != nil {
		t.Fatal(err)
	}
	if got := loadProvider(s.DB, ProviderEpay).Fields["merchantKey"]; got != "k3y" {
		t.Fatalf("masked update lost secret: %q", got)
	}
	if after := rawProviderRow(t, s, ProviderEpay).Fields["merchantKey"]; !strings.HasPrefix(after, secretPrefix) {
		t.Fatalf("not encrypted after masked update: %q", after)
	}
	// A client cannot inject ciphertext-looking values.
	if err := applySettingsUpdate(s.DB, settingsUpdate{Providers: map[string]ProviderSettings{
		ProviderEpay: {Enabled: true, Fields: map[string]string{"merchantKey": secretPrefix + "AAAA"}},
	}}); err == nil {
		t.Fatal("ciphertext-prefixed secret accepted")
	}
}

func TestSecretsMigrationOfPlaintextRowsIsIdempotent(t *testing.T) {
	setSecretEnv(t, "", "")
	s, _ := newTestService(t)
	enableEpay(t, s) // no key -> stored plaintext
	if got := rawProviderRow(t, s, ProviderEpay).Fields["merchantKey"]; got != "k3y" {
		t.Fatalf("expected plaintext without key, got %q", got)
	}
	// Also a Stripe row with two secrets, written as legacy plaintext.
	if err := saveSetting(s.DB, ProviderStripe, ProviderSettings{Enabled: true, Fields: map[string]string{
		"secretKey": "sk_live_1", "webhookSecret": "whsec_1", "currency": "usd"}}); err != nil {
		t.Fatal(err)
	}

	t.Setenv(envSecretKey, "migration-key")
	InitSecrets(s.DB)
	first := rawProviderRow(t, s, ProviderEpay)
	st := rawProviderRow(t, s, ProviderStripe)
	for _, v := range []string{first.Fields["merchantKey"], st.Fields["secretKey"], st.Fields["webhookSecret"]} {
		if !strings.HasPrefix(v, secretPrefix) {
			t.Fatalf("not migrated: %q", v)
		}
	}
	if st.Fields["currency"] != "usd" || first.Fields["pid"] != "1001" || !first.Enabled {
		t.Fatalf("non-secret data changed: %+v %+v", first, st)
	}
	if loadProvider(s.DB, ProviderStripe).Fields["secretKey"] != "sk_live_1" || loadProvider(s.DB, ProviderEpay).Fields["merchantKey"] != "k3y" {
		t.Fatal("decrypt after migration failed")
	}

	// Second run must not touch anything (no re-encryption => same ciphertext).
	InitSecrets(s.DB)
	second := rawProviderRow(t, s, ProviderEpay)
	if second.Fields["merchantKey"] != first.Fields["merchantKey"] {
		t.Fatal("migration not idempotent: ciphertext changed")
	}
	if n, err := migrateSecretsAtRest(s.DB, "migration-key"); err != nil || n != 0 {
		t.Fatalf("expected 0 migrated, got %d %v", n, err)
	}
}

func TestSecretsWrongKeyFailsClosed(t *testing.T) {
	setSecretEnv(t, "key-A", "")
	s, mux := newTestService(t)
	enableEpay(t, s)
	t.Setenv(envSecretKey, "key-B")
	if got := loadProvider(s.DB, ProviderEpay).Fields["merchantKey"]; got != "" {
		t.Fatalf("undecryptable secret must read as empty, got %q", got)
	}
	// Provider reads as unconfigured: notify route 404s, nothing can be forged with a blank key.
	rec := epayNotify(mux, "X", "1.00", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unconfigured provider, got %d", rec.Code)
	}
	// Admin view still masks (or shows empty) and never leaks ciphertext.
	b, _ := json.Marshal(adminSettingsView(s.DB))
	if strings.Contains(string(b), secretPrefix) {
		t.Fatal("ciphertext leaked in admin view")
	}
}

func TestSecretsPlaintextFallbackWithoutKey(t *testing.T) {
	setSecretEnv(t, "", "")
	s, _ := newTestService(t) // RegisterRoutes -> InitSecrets logs the WARN, must not panic/modify
	enableEpay(t, s)
	if got := rawProviderRow(t, s, ProviderEpay).Fields["merchantKey"]; got != "k3y" {
		t.Fatalf("without key values stay plaintext, got %q", got)
	}
	if got := loadProvider(s.DB, ProviderEpay).Fields["merchantKey"]; got != "k3y" {
		t.Fatalf("read plaintext: %q", got)
	}
}
