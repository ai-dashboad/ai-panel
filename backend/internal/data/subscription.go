package data

import "time"

// SubscriptionRequest is a console request for Claude/ChatGPT/other seats.
type SubscriptionRequest struct {
	ID         int64  `gorm:"primaryKey"`
	UserID     int64  `gorm:"index;not null"`
	Username   string `gorm:"size:64"`
	Email      string `gorm:"size:128;not null"`
	Service    string `gorm:"size:32;not null;index"` // claude | chatgpt | other
	PlanCode   string `gorm:"size:64;index"`          // optional catalog plan; credited on approve
	Note       string `gorm:"type:text"`
	Status     string `gorm:"size:32;not null;default:pending;index"` // pending | approved | rejected | cancelled
	AdminNote  string `gorm:"type:text"`
	ReviewedBy *int64 `gorm:"index"`
	ReviewedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (SubscriptionRequest) TableName() string { return "t_subscription_request" }
