package service

import (
	"context"
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

// Epay: 易支付 / 彩虹易支付 compatible MD5 protocol.
type epayProvider struct {
	apiURL string
	pid    string
	key    string
	types  []string
	deps   *Deps
}

func epaySpec() Spec {
	return Spec{
		Code: ProviderEpay,
		Fields: []FieldSpec{
			{Key: "apiUrl", Required: true},
			{Key: "pid", Required: true},
			{Key: "merchantKey", Secret: true, Required: true},
			{Key: "types", Default: "alipay,wxpay"},
		},
		Channels: func(cfg Config) []string { return epayTypes(cfg.get("types")) },
		Kind:     func(Config) string { return "redirect" },
		New:      func(cfg Config, deps *Deps) Provider { return newEpay(cfg, deps) },
	}
}

var epayAllowedTypes = map[string]bool{"alipay": true, "wxpay": true, "qqpay": true}

func epayTypes(raw string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range strings.Split(raw, ",") {
		t = strings.ToLower(strings.TrimSpace(t))
		if epayAllowedTypes[t] && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	if len(out) == 0 && strings.TrimSpace(raw) == "" {
		return []string{"alipay", "wxpay"}
	}
	return out
}

func newEpay(cfg Config, deps *Deps) *epayProvider {
	return &epayProvider{
		apiURL: strings.TrimRight(strings.TrimSpace(cfg.get("apiUrl")), "/"),
		pid:    strings.TrimSpace(cfg.get("pid")),
		key:    strings.TrimSpace(cfg.get("merchantKey")),
		types:  epayTypes(cfg.get("types")),
		deps:   deps,
	}
}

func (p *epayProvider) Code() string { return ProviderEpay }

// epaySign: md5(sorted "k=v&..." (without sign, sign_type, empty values) + key), lowercase hex.
func epaySign(params map[string]string, key string) string {
	str := joinSorted(params, func(k, v string) bool {
		return k != "sign" && k != "sign_type" && v != ""
	})
	sum := md5.Sum([]byte(str + key))
	return hex.EncodeToString(sum[:])
}

func (p *epayProvider) CreatePayment(_ context.Context, o *data.PaymentOrder, env CreateEnv) (*PayResult, error) {
	typ := o.Channel
	allowed := false
	for _, t := range p.types {
		if t == typ {
			allowed = true
		}
	}
	if !allowed {
		return nil, errors.New("epay channel not enabled")
	}
	money := strconv.FormatFloat(round2(o.AmountCNY), 'f', 2, 64)
	params := map[string]string{
		"pid":          p.pid,
		"type":         typ,
		"out_trade_no": o.OrderNo,
		"notify_url":   env.NotifyURL,
		"return_url":   env.ReturnURL,
		"name":         env.Subject,
		"money":        money,
	}
	params["sign"] = epaySign(params, p.key)
	params["sign_type"] = "MD5"
	v := url.Values{}
	for k, val := range params {
		v.Set(k, val)
	}
	return &PayResult{PayURL: p.apiURL + "/submit.php?" + v.Encode(), PayAmount: round2(o.AmountCNY), Currency: "CNY"}, nil
}

func (p *epayProvider) VerifyNotify(r *http.Request) (*NotifyResult, error) {
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	params := map[string]string{}
	for k := range r.Form {
		params[k] = r.Form.Get(k)
	}
	got := strings.ToLower(params["sign"])
	want := epaySign(params, p.key)
	if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return nil, ErrBadSignature
	}
	if params["pid"] != p.pid {
		return nil, errors.New("epay: pid mismatch")
	}
	money, _ := strconv.ParseFloat(params["money"], 64)
	raw := url.Values{}
	for k, v := range params {
		if k != "sign" {
			raw.Set(k, v)
		}
	}
	return &NotifyResult{
		OrderNo: params["out_trade_no"], TradeNo: params["trade_no"],
		Amount: money, Currency: "CNY",
		Paid: params["trade_status"] == "TRADE_SUCCESS",
		Raw:  raw.Encode(),
	}, nil
}

func (p *epayProvider) AckSuccess(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("success"))
}

func (p *epayProvider) AckFailure(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte("fail"))
}
