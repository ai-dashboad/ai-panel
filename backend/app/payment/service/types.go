package service

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

// Provider codes.
const (
	ProviderStripe = "stripe"
	ProviderEpay   = "epay"
	ProviderAlipay = "alipay"
	ProviderWechat = "wechat"
	ProviderUSDT   = "usdt"
)

// ProviderCodes is the stable display order.
var ProviderCodes = []string{ProviderStripe, ProviderEpay, ProviderAlipay, ProviderWechat, ProviderUSDT}

// ErrBadSignature is returned by VerifyNotify when authentication fails.
var ErrBadSignature = errors.New("payment: invalid signature")

// PayResult is what CreatePayment returns to the user.
type PayResult struct {
	PayURL     string // redirect URL (stripe checkout, epay submit, alipay page)
	QRCode     string // content to render as QR (alipay precreate, wechat code_url)
	PayAddress string // crypto receiving address
	TradeNo    string // provider reference known at creation time (optional)
	PayAmount  float64
	Currency   string
}

// NotifyResult is a verified (signature-checked) provider notification.
type NotifyResult struct {
	OrderNo  string
	TradeNo  string
	Amount   float64 // amount paid, in Currency major units
	Currency string  // optional; empty means "do not check"
	Paid     bool    // false: authentic but not a success event -> ack & ignore
	Raw      string  // raw payload stored on the order (no secrets)
}

// Provider is a pluggable payment adapter. Instances are built per request from stored config.
type Provider interface {
	Code() string
	// CreatePayment contacts the provider (if needed) and returns how the user pays.
	CreatePayment(ctx context.Context, o *data.PaymentOrder, env CreateEnv) (*PayResult, error)
	// VerifyNotify authenticates an inbound webhook and extracts the payment facts.
	VerifyNotify(r *http.Request) (*NotifyResult, error)
	// AckSuccess / AckFailure write the provider-specific webhook response.
	AckSuccess(w http.ResponseWriter)
	AckFailure(w http.ResponseWriter, err error)
}

// CreateEnv carries URLs that depend on the deployment.
type CreateEnv struct {
	NotifyURL string
	ReturnURL string
	Subject   string
}

// FieldSpec describes one config field of a provider (drives the admin form).
type FieldSpec struct {
	Key       string   `json:"key"`
	Secret    bool     `json:"secret"`
	Required  bool     `json:"required"`
	Multiline bool     `json:"multiline"`
	Default   string   `json:"default,omitempty"`
	Options   []string `json:"options,omitempty"`
}

// Spec is the static description of a provider.
type Spec struct {
	Code     string
	Fields   []FieldSpec
	Channels func(cfg Config) []string
	// Kind: "redirect" or "qr" or "address" (hint for the UI)
	Kind func(cfg Config) string
	// New builds an adapter; deps supplies HTTP client and clock.
	New func(cfg Config, deps *Deps) Provider
}

// Config is a provider's string-valued configuration.
type Config map[string]string

func (c Config) get(k string) string {
	if c == nil {
		return ""
	}
	return c[k]
}

// Deps are injectable dependencies (tests replace them).
type Deps struct {
	HTTP *http.Client
	Now  func() time.Time
	// AmountTaken reports whether a USDT micro-amount is already reserved by a live pending order.
	AmountTaken func(micro int64) bool
}

func (d *Deps) now() time.Time {
	if d == nil || d.Now == nil {
		return time.Now()
	}
	return d.Now()
}

func (d *Deps) client() *http.Client {
	if d == nil || d.HTTP == nil {
		return &http.Client{Timeout: 20 * time.Second}
	}
	return d.HTTP
}
