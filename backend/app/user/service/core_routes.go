package service

import (
	"net/http"

	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
)

// registerCoreRoutes registers /auth/config, MFA, password reset and security-settings routes.
// Owner: auth-core. Every authenticated route uses mw.UserOnly; anonymous ones are listed in
// internal/routeaudit publicRoutes.
func (s *UserService) registerCoreRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/auth/config", s.authConfig)
	mux.HandleFunc("POST /api/v1/auth/mfa/verify", s.mfaVerify)
	mux.HandleFunc("POST /api/v1/auth/password/forgot", s.forgotPassword)
	mux.HandleFunc("POST /api/v1/auth/password/reset", s.resetPassword)

	mux.HandleFunc("GET /api/v1/users/me/security", mw.UserOnly(s.mySecurity))
	mux.HandleFunc("GET /api/v1/users/me/security/events", mw.UserOnly(s.mySecurityEvents))
	mux.HandleFunc("POST /api/v1/users/me/2fa/totp/setup", mw.UserOnly(s.totpSetup))
	mux.HandleFunc("POST /api/v1/users/me/2fa/totp/enable", mw.UserOnly(s.totpEnable))
	mux.HandleFunc("POST /api/v1/users/me/2fa/totp/disable", mw.UserOnly(s.totpDisable))
	mux.HandleFunc("POST /api/v1/users/me/2fa/recovery-codes/regenerate", mw.UserOnly(s.recoveryRegenerate))
}
