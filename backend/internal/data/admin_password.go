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

// ResetAdminPassword sets a new bcrypt password for the given user (default "admin").
// It never creates users; it fails if the user does not exist.
func ResetAdminPassword(db *gorm.DB, username, newPassword string) error {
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
	res := db.Model(&User{}).Where("username = ?", username).
		Updates(map[string]interface{}{"password_hash": string(hash), "updated_at": time.Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("user %q not found", username)
	}
	return nil
}
