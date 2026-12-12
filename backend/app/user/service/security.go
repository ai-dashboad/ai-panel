package service

import (
	"net/http"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

const securityEventLimit = 20

// mySecurity: GET /api/v1/users/me/security — what protects this account.
func (s *UserService) mySecurity(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	var u data.User
	if err := s.DB.Take(&u, uid).Error; err != nil || u.ID == 0 {
		response.WriteFail(w, 200, bizerr.NotFound, "User not found")
		return
	}
	var remaining int64
	_ = s.DB.Model(&data.RecoveryCode{}).Where("user_id = ? AND used_at IS NULL", uid).Count(&remaining).Error
	totp := s.totpEnabled(uid)
	if !totp {
		remaining = 0
	}
	response.WriteOK(w, map[string]interface{}{
		"hasPassword":            hasUsablePassword(u.PasswordHash),
		"totpEnabled":            totp,
		"recoveryCodesRemaining": remaining,
		"passkeys":               s.listPasskeys(uid),
		"oauth":                  s.listOAuthLinks(uid),
	})
}

// mySecurityEvents: GET /api/v1/users/me/security/events — the last 20 sign-ins (and failed
// attempts against this account), newest first.
func (s *UserService) mySecurityEvents(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	var rows []data.LoginEvent
	if err := s.DB.Where("user_id = ?", uid).Order("created_at DESC, id DESC").Limit(securityEventLimit).Find(&rows).Error; err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "Could not load events")
		return
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for _, e := range rows {
		out = append(out, map[string]interface{}{
			"at": e.CreatedAt.UTC().Format(time.RFC3339), "method": e.Method, "ip": e.IP,
			"userAgent": e.UserAgent, "newDevice": e.NewDevice, "success": e.Success,
		})
	}
	response.WriteOK(w, out)
}
