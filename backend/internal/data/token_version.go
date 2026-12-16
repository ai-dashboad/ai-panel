package data

import (
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// BumpTokenVersion increments t_user.token_version so previously issued session JWTs fail checks.
func BumpTokenVersion(tx *gorm.DB, userID int64) error {
	if userID <= 0 {
		return nil
	}
	return tx.Model(&User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"token_version": gorm.Expr("token_version + 1"),
		"updated_at":    time.Now().UTC(),
	}).Error
}

// TokenVersionOf returns the current token_version for a user (0 if missing).
func TokenVersionOf(db *gorm.DB, userID int64) int {
	if db == nil || userID <= 0 {
		return 0
	}
	var ver int
	_ = db.Model(&User{}).Select("token_version").Where("id = ?", userID).Scan(&ver).Error
	return ver
}

// ConsumeInvite increments used_count when the invite is still valid. Returns false if unusable.
func ConsumeInvite(tx *gorm.DB, code string) (*InviteCode, bool, error) {
	code = trimInvite(code)
	if code == "" {
		return nil, false, nil
	}
	var row InviteCode
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("code = ?", code).First(&row).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, false, nil
		}
		return nil, false, err
	}
	now := time.Now().UTC()
	if row.ExpiresAt != nil && !row.ExpiresAt.After(now) {
		return &row, false, nil
	}
	if row.MaxUses > 0 && row.UsedCount >= row.MaxUses {
		return &row, false, nil
	}
	row.UsedCount++
	row.UpdatedAt = now
	if err := tx.Save(&row).Error; err != nil {
		return &row, false, err
	}
	return &row, true, nil
}

func trimInvite(s string) string { return strings.TrimSpace(s) }
