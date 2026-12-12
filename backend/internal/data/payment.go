package data

import "time"

// Payment order lifecycle.
const (
	PaymentStatusPending  = "pending"
	PaymentStatusPaid     = "paid"
	PaymentStatusFailed   = "failed"
	PaymentStatusExpired  = "expired"
	PaymentStatusRefunded = "refunded"

	PaymentPurposeBalance = "balance_topup"
	PaymentPurposeSKU     = "sku_order"
)

// PaymentOrder is one online payment attempt (balance top-up or SKU purchase).
// Credits are applied exactly once on the pending->paid transition (see payment service).
type PaymentOrder struct {
	ID      int64  `gorm:"primaryKey" json:"id"`
	OrderNo string `gorm:"uniqueIndex;size:64;not null" json:"orderNo"`
	UserID  int64  `gorm:"index;not null" json:"userId"`
	// Provider: stripe | epay | alipay | wechat | usdt
	Provider string `gorm:"size:32;not null;index" json:"provider"`
	// Channel is an optional sub-method (epay: alipay|wxpay|qqpay).
	Channel string `gorm:"size:32" json:"channel"`
	// Purpose: balance_topup | sku_order
	Purpose string `gorm:"size:32;not null;index" json:"purpose"`
	// SKU / Quantity are set for sku_order; SKUOrderID is the ExternalOrder created once paid.
	SKU          string `gorm:"size:100" json:"sku"`
	Quantity     int    `gorm:"default:1" json:"quantity"`
	SKUOrderID   *int64 `gorm:"index" json:"skuOrderId"`
	BuyerPhone   string `gorm:"size:32" json:"-"`
	BuyerMessage string `gorm:"type:text" json:"-"`

	AmountCNY float64 `gorm:"not null" json:"amountCny"`
	AmountUSD float64 `gorm:"not null;default:0" json:"amountUsd"`
	// Currency / PayAmount: what the provider actually charges (e.g. CNY 10.00, USD 1.38, USDT 1.383).
	Currency  string  `gorm:"size:8" json:"currency"`
	PayAmount float64 `gorm:"not null;default:0" json:"payAmount"`
	// CreditUSD is credited to the user's balance for balance_topup (0 for sku_order).
	CreditUSD float64 `gorm:"not null;default:0" json:"creditUsd"`

	Status          string `gorm:"size:16;not null;default:pending;index" json:"status"`
	ProviderTradeNo string `gorm:"size:128;index" json:"providerTradeNo"`
	PayURL          string `gorm:"size:2048" json:"payUrl"`
	// QRCode is the content to render as a QR code (alipay qr_code, wechat code_url, tron address).
	QRCode     string `gorm:"size:1024" json:"qrCode"`
	PayAddress string `gorm:"size:128" json:"payAddress"`
	RawNotify  string `gorm:"type:text" json:"-"`
	FailReason string `gorm:"size:512" json:"failReason"`

	PaidAt    *time.Time `json:"paidAt"`
	CreatedAt time.Time  `gorm:"index" json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
	ExpiresAt time.Time  `gorm:"index" json:"expiresAt"`
}

func (PaymentOrder) TableName() string { return "t_payment_order" }

// PaymentSetting is a key/value table. Keys: "global" and one row per provider code;
// Value is a JSON document (see payment service settings).
type PaymentSetting struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Key       string    `gorm:"column:setting_key;uniqueIndex;size:64;not null" json:"key"`
	Value     string    `gorm:"type:text" json:"value"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (PaymentSetting) TableName() string { return "t_payment_setting" }
