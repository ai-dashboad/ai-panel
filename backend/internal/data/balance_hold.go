package data

import "time"

// Hold statuses.
const (
	HoldOpen     = "open"     // funds reserved, request in flight
	HoldSettled  = "settled"  // converted into a charge
	HoldReleased = "released" // request ended without usage; funds returned
	HoldExpired  = "expired"  // janitor released an orphan; may still be settled late
)

// BalanceHold is a prepaid reservation ("预扣") placed before an upstream call.
// Available balance = BillingAccount.Balance - SUM(amount) of the user's open holds.
// RequestID is unique, which makes hold/settle/release idempotent.
type BalanceHold struct {
	ID        int64     `gorm:"primaryKey"`
	RequestID string    `gorm:"uniqueIndex;size:64;not null"`
	UserID    int64     `gorm:"not null;index:idx_hold_user_status,priority:1"`
	APIKeyID  string    `gorm:"size:32"`
	ModelID   string    `gorm:"size:128"`
	Amount    float64   `gorm:"not null"` // reserved, in account units (cost x group multiplier x billing rate)
	Status    string    `gorm:"size:16;not null;index:idx_hold_user_status,priority:2"`
	Charged   float64   // actually deducted at settlement
	Overage   float64   // part of the final cost that could not be collected (balance exhausted)
	CreatedAt time.Time `gorm:"index"`
	SettledAt *time.Time
}

func (BalanceHold) TableName() string { return "t_balance_hold" }
