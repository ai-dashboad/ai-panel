package service

import (
	"net/http"

	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/pkg/demo"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

// authConfig: GET /api/v1/auth/config — what the login page may offer. Public, no secrets
// (the Turnstile site key is public by design).
func (s *UserService) authConfig(w http.ResponseWriter, r *http.Request) {
	passkey, qr, oauth := s.altCapabilities()
	if oauth == nil {
		oauth = []map[string]string{}
	}
	mode := system.RegistrationMode(s.DB)
	if demo.Enabled() {
		mode = system.RegistrationClosed // demo is read-only; never advertise signup
	}
	regOpen := mode == system.RegistrationOpen || mode == system.RegistrationInvite
	var cp interface{}
	if c := s.rt().cap; c != nil {
		cp = map[string]string{"provider": c.Provider(), "siteKey": c.SiteKey()}
	}
	response.WriteOK(w, map[string]interface{}{
		"registration":     regOpen,
		"registrationMode": mode,
		"inviteRequired":   mode == system.RegistrationInvite,
		"passwordReset":    s.passwordResetAvailable(),
		"passkey":          passkey,
		"qr":               qr,
		"totp":             true,
		"oauth":            oauth,
		"captcha":          cp,
	})
}
