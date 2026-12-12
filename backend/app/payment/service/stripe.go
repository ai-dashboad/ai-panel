package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

const (
	stripeAPIBase        = "https://api.stripe.com"
	stripeSigTolerance   = 5 * time.Minute
	stripeMaxWebhookBody = 1 << 20
)

type stripeProvider struct {
	secretKey     string
	webhookSecret string
	currency      string
	apiBase       string
	deps          *Deps
}

func stripeSpec() Spec {
	return Spec{
		Code: ProviderStripe,
		Fields: []FieldSpec{
			{Key: "secretKey", Secret: true, Required: true},
			{Key: "webhookSecret", Secret: true, Required: true},
			{Key: "currency", Default: "usd", Options: []string{"usd", "cny"}},
		},
		Channels: func(Config) []string { return nil },
		Kind:     func(Config) string { return "redirect" },
		New: func(cfg Config, deps *Deps) Provider {
			return newStripe(cfg, deps)
		},
	}
}

func newStripe(cfg Config, deps *Deps) *stripeProvider {
	cur := strings.ToLower(strings.TrimSpace(cfg.get("currency")))
	if cur != "cny" {
		cur = "usd"
	}
	return &stripeProvider{
		secretKey:     strings.TrimSpace(cfg.get("secretKey")),
		webhookSecret: strings.TrimSpace(cfg.get("webhookSecret")),
		currency:      cur,
		apiBase:       stripeAPIBase,
		deps:          deps,
	}
}

func (p *stripeProvider) Code() string { return ProviderStripe }

// stripeAmount returns the provider-side amount (major units) and currency for an order.
func (p *stripeProvider) chargeFor(o *data.PaymentOrder) (float64, string) {
	if p.currency == "cny" {
		return round2(o.AmountCNY), "cny"
	}
	return round2(o.AmountUSD), "usd"
}

func (p *stripeProvider) CreatePayment(ctx context.Context, o *data.PaymentOrder, env CreateEnv) (*PayResult, error) {
	amount, cur := p.chargeFor(o)
	minor := int64(math.Round(amount * 100))
	if minor < 50 {
		return nil, errors.New("amount too small for Stripe (minimum 0.50)")
	}
	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("success_url", env.ReturnURL)
	form.Set("cancel_url", env.ReturnURL)
	form.Set("client_reference_id", o.OrderNo)
	form.Set("metadata[orderNo]", o.OrderNo)
	form.Set("payment_intent_data[metadata][orderNo]", o.OrderNo)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", cur)
	form.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(minor, 10))
	form.Set("line_items[0][price_data][product_data][name]", env.Subject)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.apiBase+"/v1/checkout/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.secretKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Idempotency-Key", o.OrderNo)
	resp, err := p.deps.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("stripe request failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		ID    string `json:"id"`
		URL   string `json:"url"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &out)
	if resp.StatusCode/100 != 2 || out.URL == "" {
		msg := "unexpected response"
		if out.Error != nil && out.Error.Message != "" {
			msg = out.Error.Message
		}
		return nil, fmt.Errorf("stripe error (%d): %s", resp.StatusCode, msg)
	}
	return &PayResult{PayURL: out.URL, TradeNo: out.ID, PayAmount: amount, Currency: strings.ToUpper(cur)}, nil
}

// stripeSign computes the v1 signature for a webhook payload.
func stripeSign(secret string, ts int64, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(ts, 10)))
	mac.Write([]byte("."))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// verifyStripeSignature checks the Stripe-Signature header against payload with a time tolerance.
func verifyStripeSignature(secret, header string, payload []byte, now time.Time, tolerance time.Duration) error {
	if secret == "" || header == "" {
		return ErrBadSignature
	}
	var ts int64
	var sigs []string
	for _, part := range strings.Split(header, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			ts, _ = strconv.ParseInt(kv[1], 10, 64)
		case "v1":
			sigs = append(sigs, kv[1])
		}
	}
	if ts == 0 || len(sigs) == 0 {
		return ErrBadSignature
	}
	if d := now.Sub(time.Unix(ts, 0)); d > tolerance || d < -tolerance {
		return errors.New("stripe signature timestamp outside tolerance")
	}
	expected := stripeSign(secret, ts, payload)
	for _, s := range sigs {
		if hmac.Equal([]byte(s), []byte(expected)) {
			return nil
		}
	}
	return ErrBadSignature
}

func (p *stripeProvider) VerifyNotify(r *http.Request) (*NotifyResult, error) {
	payload, err := io.ReadAll(io.LimitReader(r.Body, stripeMaxWebhookBody))
	if err != nil {
		return nil, err
	}
	if err := verifyStripeSignature(p.webhookSecret, r.Header.Get("Stripe-Signature"), payload, p.deps.now(), stripeSigTolerance); err != nil {
		return nil, err
	}
	var ev struct {
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID                string            `json:"id"`
				ClientReferenceID string            `json:"client_reference_id"`
				PaymentStatus     string            `json:"payment_status"`
				PaymentIntent     string            `json:"payment_intent"`
				AmountTotal       int64             `json:"amount_total"`
				Currency          string            `json:"currency"`
				Metadata          map[string]string `json:"metadata"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil {
		return nil, fmt.Errorf("stripe: bad event json: %w", err)
	}
	obj := ev.Data.Object
	res := &NotifyResult{Raw: string(payload)}
	switch ev.Type {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded":
	default:
		return res, nil // authentic, ignored
	}
	res.OrderNo = obj.ClientReferenceID
	if res.OrderNo == "" {
		res.OrderNo = obj.Metadata["orderNo"]
	}
	res.TradeNo = obj.PaymentIntent
	if res.TradeNo == "" {
		res.TradeNo = obj.ID
	}
	res.Amount = float64(obj.AmountTotal) / 100
	res.Currency = strings.ToUpper(obj.Currency)
	res.Paid = obj.PaymentStatus == "paid"
	return res, nil
}

func (p *stripeProvider) AckSuccess(w http.ResponseWriter) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"received":true}`))
}

func (p *stripeProvider) AckFailure(w http.ResponseWriter, err error) {
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte(`{"received":false}`))
}
