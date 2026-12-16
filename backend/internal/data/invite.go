package data

import "time"

// InviteCode lets an administrator admit users when registration is invite-only or closed to open signup.
type InviteCode struct {
	ID        int64      `gorm:"primaryKey"`
	Code      string     `gorm:"uniqueIndex;size:64;not null"`
	Note      string     `gorm:"size:255"`
	MaxUses   int        `gorm:"not null;default:1"` // 0 = unlimited
	UsedCount int        `gorm:"not null;default:0"`
	ExpiresAt *time.Time `gorm:"index"`
	CreatedBy int64      `gorm:"index"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (InviteCode) TableName() string { return "t_invite_code" }
