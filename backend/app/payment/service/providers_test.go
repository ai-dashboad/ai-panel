package service

import (
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

func testOrder() *data.PaymentOrder {
	return &data.PaymentOrder{
		OrderNo: "P20260101000000ABCD1234", AmountCNY: 72, AmountUSD: 10, Channel: "alipay",
		ExpiresAt: time.Now().Add(30 * time.Minute), CreatedAt: time.Now(),
	}
}

func rsaKeyPair(t *testing.T) (privPKCS8B64, pubPKIXPEM string, priv *rsa.PrivateKey) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	pubDER, _ := x509.MarshalPKIXPublicKey(&k.PublicKey)
	return base64.StdEncoding.EncodeToString(der),
		string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})), k
}

// ---------- Stripe ----------

func TestStripeSignatureVerify(t *testing.T) {
	secret := "whsec_test"
	body := []byte(`{"type":"x"}`)
	now := time.Unix(1_700_000_000, 0)
	good := "t=1700000000,v1=" + stripeSign(secret, 1_700_000_000, body)

	if err := verifyStripeSignature(secret, good, body, now, stripeSigTolerance); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	if err := verifyStripeSignature(secret, good, []byte(`{"type":"y"}`), now, stripeSigTolerance); err == nil {
		t.Fatal("tampered body accepted")
	}
	if err := verifyStripeSignature("other", good, body, now, stripeSigTolerance); err == nil {
		t.Fatal("wrong secret accepted")
	}
	if err := verifyStripeSignature(secret, good, body, now.Add(6*time.Minute), stripeSigTolerance); err == nil {
		t.Fatal("stale timestamp accepted")
	}
	if err := verifyStripeSignature(secret, good, body, now.Add(4*time.Minute), stripeSigTolerance); err != nil {
		t.Fatalf("within tolerance rejected: %v", err)
	}
	// multiple v1 (secret rotation): any matching one passes
	multi := "t=1700000000,v1=deadbeef,v1=" + stripeSign(secret, 1_700_000_000, body)
	if err := verifyStripeSignature(secret, multi, body, now, stripeSigTolerance); err != nil {
		t.Fatalf("rotated signature rejected: %v", err)
	}
	if err := verifyStripeSignature(secret, "", body, now, stripeSigTolerance); err == nil {
		t.Fatal("empty header accepted")
	}
}

func stripeEvent(typ, orderNo, status string, amount int64) []byte {
	b, _ := json.Marshal(map[string]interface{}{
		"type": typ,
		"data": map[string]interface{}{"object": map[string]interface{}{
			"id": "cs_test_1", "client_reference_id": orderNo, "payment_status": status,
			"payment_intent": "pi_123", "amount_total": amount, "currency": "usd",
		}},
	})
	return b
}

func TestStripeVerifyNotify(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	p := newStripe(Config{"secretKey": "sk", "webhookSecret": "whsec"}, &Deps{Now: func() time.Time { return now }})
	body := stripeEvent("checkout.session.completed", "ORD1", "paid", 1000)
	req := httptest.NewRequest("POST", "/", bytes.NewReader(body))
	req.Header.Set("Stripe-Signature", "t=1700000000,v1="+stripeSign("whsec", 1_700_000_000, body))
	res, err := p.VerifyNotify(req)
	if err != nil || !res.Paid || res.OrderNo != "ORD1" || res.TradeNo != "pi_123" || res.Amount != 10 || res.Currency != "USD" {
		t.Fatalf("unexpected: %+v err=%v", res, err)
	}

	// unrelated event: authentic but not paid
	body2 := stripeEvent("customer.created", "", "", 0)
	req2 := httptest.NewRequest("POST", "/", bytes.NewReader(body2))
	req2.Header.Set("Stripe-Signature", "t=1700000000,v1="+stripeSign("whsec", 1_700_000_000, body2))
	res2, err := p.VerifyNotify(req2)
	if err != nil || res2.Paid {
		t.Fatalf("ignored event: %+v %v", res2, err)
	}

	// async unpaid session is not a payment yet
	body3 := stripeEvent("checkout.session.completed", "ORD1", "unpaid", 1000)
	req3 := httptest.NewRequest("POST", "/", bytes.NewReader(body3))
	req3.Header.Set("Stripe-Signature", "t=1700000000,v1="+stripeSign("whsec", 1_700_000_000, body3))
	if r3, err := p.VerifyNotify(req3); err != nil || r3.Paid {
		t.Fatalf("unpaid session counted: %+v %v", r3, err)
	}

	// bad signature
	req4 := httptest.NewRequest("POST", "/", bytes.NewReader(body))
	req4.Header.Set("Stripe-Signature", "t=1700000000,v1=00")
	if _, err := p.VerifyNotify(req4); err == nil {
		t.Fatal("bad signature accepted")
	}
}

func TestStripeCreatePaymentFormEncoding(t *testing.T) {
	var gotAuth, gotBody, gotIdem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotIdem = r.Header.Get("Idempotency-Key")
		b := new(bytes.Buffer)
		_, _ = b.ReadFrom(r.Body)
		gotBody = b.String()
		_, _ = w.Write([]byte(`{"id":"cs_1","url":"https://checkout.stripe.com/c/pay/cs_1"}`))
	}))
	defer srv.Close()
	p := newStripe(Config{"secretKey": "sk_test_x", "webhookSecret": "w", "currency": "usd"}, &Deps{})
	p.apiBase = srv.URL
	o := testOrder()
	res, err := p.CreatePayment(context.Background(), o, CreateEnv{NotifyURL: "n", ReturnURL: "https://x/r", Subject: "Top up"})
	if err != nil {
		t.Fatal(err)
	}
	if res.PayURL == "" || res.PayAmount != 10 || res.Currency != "USD" || res.TradeNo != "cs_1" {
		t.Fatalf("bad result %+v", res)
	}
	if gotAuth != "Bearer sk_test_x" || gotIdem != o.OrderNo {
		t.Fatalf("headers %q %q", gotAuth, gotIdem)
	}
	form, _ := url.ParseQuery(gotBody)
	if form.Get("line_items[0][price_data][unit_amount]") != "1000" || form.Get("client_reference_id") != o.OrderNo ||
		form.Get("mode") != "payment" {
		t.Fatalf("bad form %v", form)
	}
}

// ---------- Epay ----------

func TestEpaySignKnownVector(t *testing.T) {
	// md5("money=1.00&out_trade_no=A1&pid=1001" + "secret")
	sum := md5.Sum([]byte("money=1.00&out_trade_no=A1&pid=1001secret"))
	want := hex.EncodeToString(sum[:])
	got := epaySign(map[string]string{"pid": "1001", "out_trade_no": "A1", "money": "1.00", "sign": "x", "sign_type": "MD5", "empty": ""}, "secret")
	if got != want {
		t.Fatalf("unexpected %s want %s", got, want)
	}
	// determinism + ignoring sign/sign_type/empty
	a := epaySign(map[string]string{"pid": "1001", "money": "1.00", "out_trade_no": "A1"}, "secret")
	if a != got {
		t.Fatalf("sign must ignore sign/sign_type/empty: %s vs %s", a, got)
	}
	if epaySign(map[string]string{"pid": "1001", "money": "1.01", "out_trade_no": "A1"}, "secret") == a {
		t.Fatal("different params produced same sign")
	}
}

func TestEpayCreateAndNotify(t *testing.T) {
	cfg := Config{"apiUrl": "https://pay.example.com/", "pid": "1001", "merchantKey": "k3y", "types": "alipay,wxpay"}
	p := newEpay(cfg, &Deps{})
	o := testOrder()
	res, err := p.CreatePayment(context.Background(), o, CreateEnv{NotifyURL: "https://me/notify", ReturnURL: "https://me/r", Subject: "Top up"})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(res.PayURL)
	if u.Host != "pay.example.com" || u.Path != "/submit.php" {
		t.Fatalf("bad url %s", res.PayURL)
	}
	q := u.Query()
	params := map[string]string{}
	for k := range q {
		params[k] = q.Get(k)
	}
	if params["money"] != "72.00" || params["type"] != "alipay" || params["sign"] != epaySign(params, "k3y") {
		t.Fatalf("bad params %v", params)
	}
	o.Channel = "qqpay"
	if _, err := p.CreatePayment(context.Background(), o, CreateEnv{}); err == nil {
		t.Fatal("disabled channel accepted")
	}

	// notify via GET
	n := map[string]string{"pid": "1001", "trade_no": "T1", "out_trade_no": o.OrderNo, "type": "alipay", "name": "x", "money": "72.00", "trade_status": "TRADE_SUCCESS", "sign_type": "MD5"}
	n["sign"] = epaySign(n, "k3y")
	nv := url.Values{}
	for k, v := range n {
		nv.Set(k, v)
	}
	r := httptest.NewRequest("GET", "/notify?"+nv.Encode(), nil)
	nr, err := p.VerifyNotify(r)
	if err != nil || !nr.Paid || nr.Amount != 72 || nr.TradeNo != "T1" || nr.OrderNo != o.OrderNo {
		t.Fatalf("notify: %+v %v", nr, err)
	}
	// POST form with tampered money
	n["money"] = "0.01"
	nv.Set("money", "0.01")
	r2 := httptest.NewRequest("POST", "/notify", strings.NewReader(nv.Encode()))
	r2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := p.VerifyNotify(r2); err == nil {
		t.Fatal("tampered notify accepted")
	}
	// wrong pid
	n2 := map[string]string{"pid": "999", "out_trade_no": "x", "money": "1", "trade_status": "TRADE_SUCCESS"}
	n2["sign"] = epaySign(n2, "k3y")
	nv2 := url.Values{}
	for k, v := range n2 {
		nv2.Set(k, v)
	}
	if _, err := p.VerifyNotify(httptest.NewRequest("GET", "/n?"+nv2.Encode(), nil)); err == nil {
		t.Fatal("wrong pid accepted")
	}
	// ack
	rec := httptest.NewRecorder()
	p.AckSuccess(rec)
	if rec.Body.String() != "success" {
		t.Fatalf("ack %q", rec.Body.String())
	}
}

// ---------- Alipay ----------

func TestAlipayPagePayAndNotify(t *testing.T) {
	merchPriv, _, _ := rsaKeyPair(t)
	// "Alipay" platform key pair used to sign notifications.
	_, alipayPub, alipayPriv := rsaKeyPair(t)
	cfg := Config{"appId": "2021000", "privateKey": merchPriv, "alipayPublicKey": alipayPub, "gateway": alipayGatewaySandbox}
	p := newAlipay(cfg, &Deps{Now: func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }})
	if p.privErr != nil || p.pubErr != nil {
		t.Fatalf("key parse: %v %v", p.privErr, p.pubErr)
	}
	o := testOrder()
	res, err := p.CreatePayment(context.Background(), o, CreateEnv{NotifyURL: "https://me/n", ReturnURL: "https://me/r", Subject: "Top up"})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(res.PayURL)
	if !strings.HasPrefix(res.PayURL, alipayGatewaySandbox+"?") {
		t.Fatalf("bad gateway: %s", res.PayURL)
	}
	q := u.Query()
	params := map[string]string{}
	for k := range q {
		params[k] = q.Get(k)
	}
	if params["method"] != "alipay.trade.page.pay" || params["timestamp"] != "2026-01-02 11:04:05" {
		t.Fatalf("bad params %v", params)
	}
	// merchant signature must verify against merchant public key
	merchKey, _ := parseRSAPrivateKey(merchPriv)
	if err := rsa2Verify(&merchKey.PublicKey, alipaySignString(params), params["sign"]); err != nil {
		t.Fatalf("merchant sign invalid: %v", err)
	}
	var biz map[string]interface{}
	_ = json.Unmarshal([]byte(params["biz_content"]), &biz)
	if biz["total_amount"] != "72.00" || biz["out_trade_no"] != o.OrderNo {
		t.Fatalf("biz %v", biz)
	}

	// build a notify signed by alipay
	n := map[string]string{
		"app_id": "2021000", "out_trade_no": o.OrderNo, "trade_no": "2026ALI1", "total_amount": "72.00",
		"trade_status": "TRADE_SUCCESS", "sign_type": "RSA2", "charset": "utf-8",
	}
	content := joinSorted(n, func(k, v string) bool { return k != "sign_type" && k != "sign" && v != "" })
	sig, _ := rsa2Sign(alipayPriv, content)
	n["sign"] = sig
	nv := url.Values{}
	for k, v := range n {
		nv.Set(k, v)
	}
	mk := func(vals url.Values) *http.Request {
		r := httptest.NewRequest("POST", "/n", strings.NewReader(vals.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return r
	}
	nr, err := p.VerifyNotify(mk(nv))
	if err != nil || !nr.Paid || nr.Amount != 72 || nr.TradeNo != "2026ALI1" {
		t.Fatalf("notify: %+v %v", nr, err)
	}
	// tamper amount
	nv.Set("total_amount", "0.01")
	if _, err := p.VerifyNotify(mk(nv)); err == nil {
		t.Fatal("tampered notify accepted")
	}
	// forged with a different key
	_, _, evil := rsaKeyPair(t)
	nv.Set("total_amount", "72.00")
	esig, _ := rsa2Sign(evil, content)
	nv.Set("sign", esig)
	if _, err := p.VerifyNotify(mk(nv)); err == nil {
		t.Fatal("forged signature accepted")
	}
	// WAIT_BUYER_PAY is authentic but not paid
	n["trade_status"] = "WAIT_BUYER_PAY"
	content2 := joinSorted(n, func(k, v string) bool { return k != "sign_type" && k != "sign" && v != "" })
	n["sign"], _ = rsa2Sign(alipayPriv, content2)
	nv3 := url.Values{}
	for k, v := range n {
		nv3.Set(k, v)
	}
	if r3, err := p.VerifyNotify(mk(nv3)); err != nil || r3.Paid {
		t.Fatalf("wait_buyer_pay: %+v %v", r3, err)
	}
}

func TestAlipayPrecreateQR(t *testing.T) {
	merchPriv, _, _ := rsaKeyPair(t)
	_, alipayPub, _ := rsaKeyPair(t)
	var gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotMethod = r.Form.Get("method")
		_, _ = w.Write([]byte(`{"alipay_trade_precreate_response":{"code":"10000","msg":"Success","qr_code":"https://qr.alipay.com/abc"}}`))
	}))
	defer srv.Close()
	p := newAlipay(Config{"appId": "1", "privateKey": merchPriv, "alipayPublicKey": alipayPub, "gateway": srv.URL, "mode": "qr"}, &Deps{})
	res, err := p.CreatePayment(context.Background(), testOrder(), CreateEnv{NotifyURL: "n", Subject: "s"})
	if err != nil || res.QRCode != "https://qr.alipay.com/abc" || gotMethod != "alipay.trade.precreate" {
		t.Fatalf("%+v %v %s", res, err, gotMethod)
	}
}

func TestParseRSAKeyFormats(t *testing.T) {
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	pkcs1 := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
	if _, err := parseRSAPrivateKey(string(pkcs1)); err != nil {
		t.Fatalf("pkcs1 pem: %v", err)
	}
	if _, err := parseRSAPrivateKey(base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(k))); err != nil {
		t.Fatalf("pkcs1 b64: %v", err)
	}
	if _, err := parseRSAPrivateKey("not a key"); err == nil {
		t.Fatal("garbage accepted")
	}
}

// ---------- WeChat ----------

func wechatEncrypt(t *testing.T, key, nonce, aad string, plain []byte) string {
	t.Helper()
	block, _ := aes.NewCipher([]byte(key))
	gcm, _ := cipher.NewGCM(block)
	return base64.StdEncoding.EncodeToString(gcm.Seal(nil, []byte(nonce), plain, []byte(aad)))
}

func TestWechatNotifyDecryptAndVerify(t *testing.T) {
	priv, _, _ := rsaKeyPair(t)
	key := "0123456789abcdef0123456789abcdef"
	cfg := Config{"mchId": "1900000", "appId": "wx1", "serialNo": "SERIAL", "privateKey": priv, "apiV3Key": key}
	p := newWechat(cfg, &Deps{})
	plain, _ := json.Marshal(map[string]interface{}{
		"mchid": "1900000", "appid": "wx1", "out_trade_no": "ORD9", "transaction_id": "4200X",
		"trade_state": "SUCCESS", "amount": map[string]interface{}{"total": 7200, "currency": "CNY"},
	})
	nonce := "abcdef123456"
	mk := func(ct, k string) *http.Request {
		_ = k
		b, _ := json.Marshal(map[string]interface{}{
			"id": "n1", "event_type": "TRANSACTION.SUCCESS",
			"resource": map[string]interface{}{"algorithm": "AEAD_AES_256_GCM", "ciphertext": ct, "associated_data": "transaction", "nonce": nonce},
		})
		return httptest.NewRequest("POST", "/n", bytes.NewReader(b))
	}
	ct := wechatEncrypt(t, key, nonce, "transaction", plain)
	res, err := p.VerifyNotify(mk(ct, key))
	if err != nil || !res.Paid || res.OrderNo != "ORD9" || res.TradeNo != "4200X" || res.Amount != 72 {
		t.Fatalf("%+v %v", res, err)
	}
	// ciphertext tampering -> GCM auth failure
	raw, _ := base64.StdEncoding.DecodeString(ct)
	raw[0] ^= 0xff
	if _, err := p.VerifyNotify(mk(base64.StdEncoding.EncodeToString(raw), key)); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
	// encrypted with a different key (forgery)
	forged := wechatEncrypt(t, "ffffffffffffffffffffffffffffffff", nonce, "transaction", plain)
	if _, err := p.VerifyNotify(mk(forged, key)); err == nil {
		t.Fatal("forged notify accepted")
	}
	// mchid mismatch
	other, _ := json.Marshal(map[string]interface{}{"mchid": "666", "out_trade_no": "O", "trade_state": "SUCCESS", "amount": map[string]interface{}{"total": 1}})
	if _, err := p.VerifyNotify(mk(wechatEncrypt(t, key, nonce, "transaction", other), key)); err == nil {
		t.Fatal("mchid mismatch accepted")
	}
	rec := httptest.NewRecorder()
	p.AckSuccess(rec)
	if !strings.Contains(rec.Body.String(), `"SUCCESS"`) {
		t.Fatalf("ack %s", rec.Body.String())
	}
}

func TestWechatRequestSigningAndNative(t *testing.T) {
	privB64, _, priv := rsaKeyPair(t)
	var gotAuth string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write([]byte(`{"code_url":"weixin://wxpay/bizpayurl?pr=abc"}`))
	}))
	defer srv.Close()
	p := newWechat(Config{"mchId": "1900000", "appId": "wx1", "serialNo": "SER", "privateKey": privB64, "apiV3Key": "0123456789abcdef0123456789abcdef"}, &Deps{})
	p.apiBase = srv.URL
	res, err := p.CreatePayment(context.Background(), testOrder(), CreateEnv{NotifyURL: "https://me/n", Subject: "Top up"})
	if err != nil || res.QRCode == "" {
		t.Fatalf("%+v %v", res, err)
	}
	if !strings.HasPrefix(gotAuth, "WECHATPAY2-SHA256-RSA2048 ") || !strings.Contains(gotAuth, `serial_no="SER"`) || !strings.Contains(gotAuth, `mchid="1900000"`) {
		t.Fatalf("auth header %q", gotAuth)
	}
	var body map[string]interface{}
	_ = json.Unmarshal(gotBody, &body)
	if body["amount"].(map[string]interface{})["total"].(float64) != 7200 {
		t.Fatalf("body %v", body)
	}
	// verify the signature in the header over the canonical message
	get := func(k string) string {
		i := strings.Index(gotAuth, k+`="`)
		rest := gotAuth[i+len(k)+2:]
		return rest[:strings.Index(rest, `"`)]
	}
	msg := "POST\n/v3/pay/transactions/native\n" + get("timestamp") + "\n" + get("nonce_str") + "\n" + string(gotBody) + "\n"
	sig, _ := base64.StdEncoding.DecodeString(get("signature"))
	if err := func() error {
		h := sha256.Sum256([]byte(msg))
		return rsa.VerifyPKCS1v15(&priv.PublicKey, crypto.SHA256, h[:], sig)
	}(); err != nil {
		t.Fatalf("request signature invalid: %v", err)
	}
}

// ---------- USDT ----------

func TestMatchTronTransfer(t *testing.T) {
	body := []byte(`{"data":[
	 {"transaction_id":"tx_other","block_timestamp":2000,"to":"TADDR","type":"Transfer","value":"5000000","token_info":{"decimals":6}},
	 {"transaction_id":"tx_wrongto","block_timestamp":2000,"to":"TELSE","type":"Transfer","value":"10023000","token_info":{"decimals":6}},
	 {"transaction_id":"tx_old","block_timestamp":10,"to":"TADDR","type":"Transfer","value":"10023000","token_info":{"decimals":6}},
	 {"transaction_id":"tx_ok","block_timestamp":2000,"to":"TADDR","type":"Transfer","value":"10023000","token_info":{"decimals":6}}
	]}`)
	if id, ok := matchTronTransfer(body, "TADDR", 10_023_000, 1000); !ok || id != "tx_ok" {
		t.Fatalf("got %q %v", id, ok)
	}
	if _, ok := matchTronTransfer(body, "TADDR", 10_024_000, 1000); ok {
		t.Fatal("different amount matched")
	}
	if _, ok := matchTronTransfer([]byte("garbage"), "TADDR", 1, 0); ok {
		t.Fatal("garbage matched")
	}
}

func TestUSDTUniqueAmount(t *testing.T) {
	taken := map[int64]bool{}
	p := newUSDT(Config{"address": "TADDR"}, &Deps{AmountTaken: func(m int64) bool { return taken[m] }})
	o := &data.PaymentOrder{OrderNo: "O", AmountUSD: 10}
	seen := map[int64]bool{}
	for i := 0; i < usdtUniqueSlots; i++ {
		res, err := p.CreatePayment(context.Background(), o, CreateEnv{})
		if err != nil {
			t.Fatalf("iteration %d: %v", i, err)
		}
		m := usdtMicro(res.PayAmount)
		if m <= 10_000_000 || m > 10_099_000 || m%1000 != 0 {
			t.Fatalf("bad amount %d", m)
		}
		if seen[m] {
			t.Fatalf("duplicate amount %d", m)
		}
		seen[m] = true
		taken[m] = true
		if res.PayAddress != "TADDR" {
			t.Fatal("address")
		}
	}
	if _, err := p.CreatePayment(context.Background(), o, CreateEnv{}); err == nil {
		t.Fatal("expected exhaustion error")
	}
}

func TestEpusdtSignAndNotify(t *testing.T) {
	p := newUSDT(Config{"mode": "epusdt", "epusdtApiUrl": "https://ep.example.com", "epusdtToken": "tok"}, &Deps{})
	fields := map[string]string{"trade_id": "T1", "order_id": "ORD5", "amount": "72", "actual_amount": "9.99", "token": "TADDR", "block_transaction_id": "0xabc", "status": "2"}
	fields["signature"] = epusdtSign(fields, "tok")
	body := `{"trade_id":"T1","order_id":"ORD5","amount":72,"actual_amount":9.99,"token":"TADDR","block_transaction_id":"0xabc","status":2,"signature":"` + fields["signature"] + `"}`
	res, err := p.VerifyNotify(httptest.NewRequest("POST", "/n", strings.NewReader(body)))
	if err != nil || !res.Paid || res.OrderNo != "ORD5" || res.TradeNo != "0xabc" || res.Amount != 72 {
		t.Fatalf("%+v %v", res, err)
	}
	bad := strings.Replace(body, `"amount":72`, `"amount":1`, 1)
	if _, err := p.VerifyNotify(httptest.NewRequest("POST", "/n", strings.NewReader(bad))); err == nil {
		t.Fatal("tampered accepted")
	}
	// trongrid mode does not accept webhooks
	tg := newUSDT(Config{"address": "T"}, &Deps{})
	if _, err := tg.VerifyNotify(httptest.NewRequest("POST", "/n", strings.NewReader(body))); err == nil {
		t.Fatal("trongrid mode accepted webhook")
	}
}

func TestEpusdtCreate(t *testing.T) {
	var got map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"status_code":200,"message":"success","data":{"trade_id":"T9","actual_amount":9.9,"token":"TADDR","payment_url":"https://ep/pay/T9"}}`))
	}))
	defer srv.Close()
	p := newUSDT(Config{"mode": "epusdt", "epusdtApiUrl": srv.URL, "epusdtToken": "tok"}, &Deps{})
	res, err := p.CreatePayment(context.Background(), testOrder(), CreateEnv{NotifyURL: "https://me/n", ReturnURL: "https://me/r"})
	if err != nil || res.PayURL != "https://ep/pay/T9" || res.TradeNo != "T9" {
		t.Fatalf("%+v %v", res, err)
	}
	sig, _ := got["signature"].(string)
	params := map[string]string{"order_id": got["order_id"].(string), "amount": "72", "notify_url": "https://me/n", "redirect_url": "https://me/r"}
	if sig != epusdtSign(params, "tok") {
		t.Fatalf("signature mismatch %v", got)
	}
}
