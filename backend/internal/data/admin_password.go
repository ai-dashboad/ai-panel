package data

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/demo"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const defaultSeedPassword = "password123"

// AdminSeedPassword returns the password used for the first-run `admin` account.
// AI_PANEL_ADMIN_PASSWORD wins when set; otherwise the legacy default is used and
// a loud warning is logged (the seeded default is publicly known).
func AdminSeedPassword() (password string, custom bool) {
	if v := strings.TrimSpace(os.Getenv("AI_PANEL_ADMIN_PASSWORD")); v != "" {
		return v, true
	}
	log.Printf("WARNING: AI_PANEL_ADMIN_PASSWORD is not set — seeding admin with the PUBLIC default password %q. "+
		"Change it immediately (or set AI_PANEL_ADMIN_PASSWORD before first start).", defaultSeedPassword)
	return defaultSeedPassword, false
}

// demoSeedEnabled reports demo mode (AI_PANEL_MODE=demo). The legacy
// AI_PANEL_DEMO_SEED switch no longer seeds anything.
func demoSeedEnabled() bool { return demo.Enabled() }

// ClearAccountLockout is the "let this person in again" part of every password reset done by someone other
// than the owner: it lifts the failed-login lock of the account (keys by username and e-mail), voids any pending
// e-mail reset link, and with resetMFA also removes two-factor enrolment (authenticator + recovery codes).
// Tables that do not exist yet (database not migrated to that version) are skipped.
func ClearAccountLockout(tx *gorm.DB, u User, resetMFA bool) error {
	m := tx.Migrator()
	if m.HasTable(&PasswordResetToken{}) {
		if err := tx.Model(&PasswordResetToken{}).Where("user_id = ? AND used_at IS NULL", u.ID).
			Update("used_at", time.Now().UTC()).Error; err != nil {
			return err
		}
	}
	if m.HasTable(&LoginThrottle{}) {
		keys := []string{AcctThrottleKey(u.Username)}
		if strings.TrimSpace(u.Email) != "" {
			keys = append(keys, AcctThrottleKey(u.Email))
		}
		if err := tx.Where("throttle_key IN ?", keys).Delete(&LoginThrottle{}).Error; err != nil {
			return err
		}
	}
	if resetMFA {
		if m.HasTable(&UserTOTP{}) {
			if err := tx.Where("user_id = ?", u.ID).Delete(&UserTOTP{}).Error; err != nil {
				return err
			}
		}
		if m.HasTable(&RecoveryCode{}) {
			if err := tx.Where("user_id = ?", u.ID).Delete(&RecoveryCode{}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// ResetAdminPassword sets a new bcrypt password for the given user (default "admin") from the server CLI.
// It never creates users; it fails if the user does not exist. The account is also unlocked (see
// ClearAccountLockout); resetMFA additionally turns two-factor authentication off.
func ResetAdminPassword(db *gorm.DB, username, newPassword string, resetMFA bool) error {
	if username == "" {
		username = "admin"
	}
	if len(newPassword) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var u User
		if err := tx.Where("username = ?", username).First(&u).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("user %q not found", username)
			}
			return err
		}
		upd := map[string]interface{}{"password_hash": string(hash), "updated_at": time.Now()}
		if tx.Migrator().HasColumn(&User{}, "must_change_password") {
			upd["must_change_password"] = false // the operator chose this password on purpose
		}
		if err := tx.Model(&User{}).Where("id = ?", u.ID).Updates(upd).Error; err != nil {
			return err
		}
		return ClearAccountLockout(tx, u, resetMFA)
	})
}
