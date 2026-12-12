package service

import (
	"net/http"

	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

// authConfig: GET /api/v1/auth/config — what the login page may offer. Public, no secrets
// (the Turnstile site key is public by design).
func (s *UserService) authConfig(w http.ResponseWriter, r *http.Request) {
	passkey, qr, oauth := s.altCapabilities()
	if oauth == nil {
		oauth = []map[string]string{}
	}
	var cp interface{}
	if c := s.rt().cap; c != nil {
		cp = map[string]string{"provider": c.Provider(), "siteKey": c.SiteKey()}
	}
	response.WriteOK(w, map[string]interface{}{
		"registration":  true,
		"passwordReset": s.passwordResetAvailable(),
		"passkey":       passkey,
		"qr":            qr,
		"totp":          true,
		"oauth":         oauth,
		"captcha":       cp,
	})
}
