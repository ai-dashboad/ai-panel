package service

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

const (
	alipayGatewayProd    = "https://openapi.alipay.com/gateway.do"
	alipayGatewaySandbox = "https://openapi-sandbox.dl.alipaydev.com/gateway.do"
)

var beijing = time.FixedZone("CST", 8*3600)

// Alipay official: alipay.trade.page.pay (redirect) / alipay.trade.precreate (QR), RSA2.
type alipayProvider struct {
	appID   string
	gateway string
	mode    string // page | qr
	priv    *rsa.PrivateKey
	privErr error
	pub     *rsa.PublicKey
	pubErr  error
	deps    *Deps
}

func alipaySpec() Spec {
	return Spec{
		Code: ProviderAlipay,
		Fields: []FieldSpec{
			{Key: "appId", Required: true},
			{Key: "privateKey", Secret: true, Required: true, Multiline: true},
			{Key: "alipayPublicKey", Required: true, Multiline: true},
			{Key: "gateway", Default: alipayGatewayProd},
			{Key: "mode", Default: "page", Options: []string{"page", "qr"}},
		},
		Channels: func(Config) []string { return nil },
		Kind: func(cfg Config) string {
			if cfg.get("mode") == "qr" {
				return "qr"
			}
			return "redirect"
		},
		New: func(cfg Config, deps *Deps) Provider { return newAlipay(cfg, deps) },
	}
}

func newAlipay(cfg Config, deps *Deps) *alipayProvider {
	gw := strings.TrimSpace(cfg.get("gateway"))
	if gw == "" {
		gw = alipayGatewayProd
	}
	mode := cfg.get("mode")
	if mode != "qr" {
		mode = "page"
	}
	p := &alipayProvider{appID: strings.TrimSpace(cfg.get("appId")), gateway: gw, mode: mode, deps: deps}
	p.priv, p.privErr = parseRSAPrivateKey(cfg.get("privateKey"))
	p.pub, p.pubErr = parseRSAPublicKey(cfg.get("alipayPublicKey"))
	return p
}

func (p *alipayProvider) Code() string { return ProviderAlipay }

func alipaySignString(params map[string]string) string {
	return joinSorted(params, func(k, v string) bool { return k != "sign" && v != "" })
}

func rsa2Sign(priv *rsa.PrivateKey, content string) (string, error) {
	h := sha256.Sum256([]byte(content))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, h[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

func rsa2Verify(pub *rsa.PublicKey, content, sigB64 string) error {
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		return ErrBadSignature
	}
	h := sha256.Sum256([]byte(content))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, h[:], sig); err != nil {
		return ErrBadSignature
	}
	return nil
}

func (p *alipayProvider) buildParams(method string, env CreateEnv, biz map[string]interface{}) (map[string]string, error) {
	if p.privErr != nil {
		return nil, fmt.Errorf("alipay private key: %w", p.privErr)
	}
	bizJSON, _ := json.Marshal(biz)
	params := map[string]string{
		"app_id":      p.appID,
		"method":      method,
		"format":      "JSON",
		"charset":     "utf-8",
		"sign_type":   "RSA2",
		"timestamp":   p.deps.now().In(beijing).Format("2006-01-02 15:04:05"),
		"version":     "1.0",
		"notify_url":  env.NotifyURL,
		"biz_content": string(bizJSON),
	}
	if method == "alipay.trade.page.pay" && env.ReturnURL != "" {
		params["return_url"] = env.ReturnURL
	}
	sig, err := rsa2Sign(p.priv, alipaySignString(params))
	if err != nil {
		return nil, err
	}
	params["sign"] = sig
	return params, nil
}

func (p *alipayProvider) CreatePayment(ctx context.Context, o *data.PaymentOrder, env CreateEnv) (*PayResult, error) {
	total := strconv.FormatFloat(round2(o.AmountCNY), 'f', 2, 64)
	res := &PayResult{PayAmount: round2(o.AmountCNY), Currency: "CNY"}
	timeout := "30m"
	if mins := int(time.Until(o.ExpiresAt).Minutes()); mins >= 1 {
		timeout = strconv.Itoa(mins) + "m"
	}
	biz := map[string]interface{}{
		"out_trade_no":    o.OrderNo,
		"total_amount":    total,
		"subject":         env.Subject,
		"timeout_express": timeout,
	}
	if p.mode != "qr" {
		biz["product_code"] = "FAST_INSTANT_TRADE_PAY"
		params, err := p.buildParams("alipay.trade.page.pay", env, biz)
		if err != nil {
			return nil, err
		}
		v := url.Values{}
		for k, val := range params {
			v.Set(k, val)
		}
		res.PayURL = p.gateway + "?" + v.Encode()
		return res, nil
	}
	params, err := p.buildParams("alipay.trade.precreate", env, biz)
	if err != nil {
		return nil, err
	}
	v := url.Values{}
	for k, val := range params {
		v.Set(k, val)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.gateway, strings.NewReader(v.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	resp, err := p.deps.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("alipay request failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	qr, err := p.parsePrecreateResponse(body, o.OrderNo)
	if err != nil {
		return nil, err
	}
	res.QRCode = qr
	return res, nil
}

// parsePrecreateResponse authenticates the synchronous alipay.trade.precreate response and returns qr_code.
// Alipay signs the exact raw JSON text of the "alipay_trade_precreate_response" member (RSA2), so the
// signature is checked over those bytes (json.RawMessage preserves them) before any field is trusted.
func (p *alipayProvider) parsePrecreateResponse(body []byte, orderNo string) (string, error) {
	var env struct {
		Resp json.RawMessage `json:"alipay_trade_precreate_response"`
		Sign string          `json:"sign"`
	}
	if err := json.Unmarshal(body, &env); err != nil || len(env.Resp) == 0 {
		return "", errors.New("alipay: bad response")
	}
	var resp struct {
		Code       string `json:"code"`
		Msg        string `json:"msg"`
		SubMsg     string `json:"sub_msg"`
		QRCode     string `json:"qr_code"`
		OutTradeNo string `json:"out_trade_no"`
	}
	if err := json.Unmarshal(env.Resp, &resp); err != nil {
		return "", errors.New("alipay: bad response")
	}
	if resp.Code != "10000" {
		// Failure responses carry no payment facts; the (unauthenticated) message is informational only.
		msg := resp.SubMsg
		if msg == "" {
			msg = resp.Msg
		}
		return "", fmt.Errorf("alipay error %s: %s", resp.Code, msg)
	}
	if p.pubErr != nil {
		return "", fmt.Errorf("alipay public key: %w", p.pubErr)
	}
	if env.Sign == "" {
		return "", fmt.Errorf("alipay: precreate response is unsigned: %w", ErrBadSignature)
	}
	if err := rsa2Verify(p.pub, string(env.Resp), env.Sign); err != nil {
		return "", fmt.Errorf("alipay: precreate response signature invalid: %w", err)
	}
	if resp.OutTradeNo != orderNo {
		return "", errors.New("alipay: precreate out_trade_no mismatch")
	}
	if resp.QRCode == "" {
		return "", errors.New("alipay: precreate response has no qr_code")
	}
	return resp.QRCode, nil
}

func (p *alipayProvider) VerifyNotify(r *http.Request) (*NotifyResult, error) {
	if p.pubErr != nil {
		return nil, fmt.Errorf("alipay public key: %w", p.pubErr)
	}
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	params := map[string]string{}
	for k := range r.Form {
		params[k] = r.Form.Get(k)
	}
	sig := params["sign"]
	if sig == "" {
		return nil, ErrBadSignature
	}
	content := joinSorted(params, func(k, v string) bool { return k != "sign" && k != "sign_type" && v != "" })
	if err := rsa2Verify(p.pub, content, sig); err != nil {
		return nil, err
	}
	if p.appID == "" || params["app_id"] != p.appID {
		return nil, errors.New("alipay: app_id mismatch")
	}
	st := params["trade_status"]
	paid := st == "TRADE_SUCCESS" || st == "TRADE_FINISHED"
	amt, amtErr := strconv.ParseFloat(params["total_amount"], 64)
	if paid && (params["out_trade_no"] == "" || amtErr != nil || amt <= 0) {
		// The caller additionally matches out_trade_no / total_amount against the stored order.
		return nil, errors.New("alipay: notify missing out_trade_no or total_amount")
	}
	raw := url.Values{}
	for k, v := range params {
		if k != "sign" {
			raw.Set(k, v)
		}
	}
	return &NotifyResult{
		OrderNo: params["out_trade_no"], TradeNo: params["trade_no"],
		Amount: amt, Currency: "CNY",
		Paid: paid,
		Raw:  raw.Encode(),
	}, nil
}

func (p *alipayProvider) AckSuccess(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("success"))
}

func (p *alipayProvider) AckFailure(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte("failure"))
}
