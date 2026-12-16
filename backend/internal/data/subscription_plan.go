package data

import "time"

// SubscriptionPlan is a lightweight seat/quota catalog entry.
// Approving a SubscriptionRequest with planCode credits CreditUSD (no auto-renew).
type SubscriptionPlan struct {
	ID          int64   `gorm:"primaryKey"`
	Code        string  `gorm:"uniqueIndex;size:64;not null"`
	Name        string  `gorm:"size:128;not null"`
	Service     string  `gorm:"size:32;index"` // claude | chatgpt | other | any
	CreditUSD   float64 `gorm:"not null;default:0"`
	Description string  `gorm:"size:512"`
	Enabled     bool    `gorm:"default:true;index"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (SubscriptionPlan) TableName() string { return "t_subscription_plan" }
