package service

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/auth"
	"github.com/ai-dashboad/ai-panel/backend/pkg/captcha"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mailer"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type UserService struct {
	DB  *gorm.DB
	JWT *auth.Manager

	// Optional overrides (nil = resolved from the environment on first use; see core_state.go).
	Mailer  mailer.Sender     // SMTP from AI_PANEL_SMTP_*; nil and unconfigured = mail features off
	Captcha captcha.Verifier  // Turnstile from AI_PANEL_TURNSTILE_*; nil and unconfigured = no captcha
	Limiter ratelimit.Limiter // attempt-rate limiter; nil = ratelimit.Active() (Redis when configured)
	Now     func() time.Time  // clock (tests)

	async func(func()) // runs background work (tests run it inline)
	rtv   coreRT
}

func (s *UserService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/register", s.register)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("POST /api/v1/auth/logout", s.logout)
	mux.HandleFunc("GET /api/v1/users/me", s.me)
	mux.HandleFunc("PUT /api/v1/users/me", s.updateMe)
	mux.HandleFunc("POST /api/v1/users/me/password", s.changePassword)
	mux.HandleFunc("GET /api/v1/users/me/plan", s.myPlan)
	mux.HandleFunc("GET /api/v1/users/{id}", s.getByID)
	s.registerCoreRoutes(mux)
	s.registerAltRoutes(mux)
}

type registerReq struct {
	Username    string `json:"username"`
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
	InviteCode  string `json:"inviteCode"`
}

type loginReq struct {
	UsernameOrEmail string `json:"usernameOrEmail"`
	Password        string `json:"password"`
	CaptchaToken    string `json:"captchaToken"`
}

func (s *UserService) register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "Invalid body")
		return
	}
	mode := system.RegistrationMode(s.DB)
	if mode == system.RegistrationClosed {
		response.WriteFail(w, 200, bizerr.Forbidden, "Registration is closed")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.TrimSpace(req.Email)
	req.InviteCode = strings.TrimSpace(req.InviteCode)
	if req.Username == "" || req.Email == "" || len(req.Password) < 6 {
		response.WriteFail(w, 200, bizerr.ParamError, "username/email/password required")
		return
	}
	if mode == system.RegistrationInvite && req.InviteCode == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "inviteCode required")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	u := data.User{
		Username: req.Username, Email: req.Email, PasswordHash: string(hash),
		DisplayName: req.DisplayName, Role: "employee", Status: 1,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if u.DisplayName == "" {
		u.DisplayName = u.Username
	}
	err = data.RetryTx(s.DB, func(tx *gorm.DB) error {
		if mode == system.RegistrationInvite || req.InviteCode != "" {
			_, ok, cerr := data.ConsumeInvite(tx, req.InviteCode)
			if cerr != nil {
				return cerr
			}
			if !ok {
				return errInviteInvalid
			}
		}
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		return tx.Create(&data.BillingAccount{
			UserID: u.ID, Balance: 0, Currency: "USD", UpdatedAt: time.Now(),
		}).Error
	})
	if err == errInviteInvalid {
		response.WriteFail(w, 200, bizerr.ParamError, "Invalid or exhausted invite code")
		return
	}
	if err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, "Username or email already exists")
		return
	}
	response.WriteOK(w, userDTO(u))
}

var errInviteInvalid = errors.New("invalid invite")

// login: password sign-in with throttling, optional captcha and TOTP second factor.
// Contract: docs/AUTH_API.md ("Password login, throttling, captcha, MFA").
func (s *UserService) login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if !readJSON(w, r, &req) {
		return
	}
	ident := strings.TrimSpace(req.UsernameOrEmail)
	if ident == "" || req.Password == "" || len(ident) > 254 {
		response.WriteFail(w, 200, bizerr.ParamError, "usernameOrEmail and password required")
		return
	}
	ak := acctKey(ident)
	g, ok := s.loginGate(w, r, "login", true, req.CaptchaToken, ak)
	if !ok {
		return
	}

	u, found := s.findUserByIdent(ident)
	// Always run exactly one bcrypt comparison, also for unknown accounts, so response time does
	// not reveal whether the account exists.
	hash := dummyBcryptHash()
	if found {
		hash = u.PasswordHash
	}
	pwOK := bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) == nil
	if !found || !pwOK {
		if found {
			s.recordLogin(r, u, "password", false)
		}
		s.loginFailed(w, r, g, ak)
		return
	}
	if u.Status != 1 {
		response.WriteFail(w, 200, bizerr.Forbidden, "Account is disabled")
		return
	}
	if s.totpEnabled(u.ID) {
		// Second factor still pending: no session yet, counters are NOT cleared (otherwise a
		// password holder could reset the code-guessing counter by logging in again).
		tok, _, err := s.JWT.IssueScoped(u.ID, u.Username, mfaPurpose, mfaTokenTTL)
		if err != nil {
			response.WriteFail(w, 200, bizerr.InternalError, "Token error")
			return
		}
		response.WriteOK(w, map[string]interface{}{
			"mfaRequired": true, "mfaToken": tok, "methods": []string{"totp", "recovery"},
		})
		return
	}
	s.throttleClear(r.Context(), ak, acctKey(u.Username), acctKey(u.Email))
	s.finishLogin(w, r, u, "password")
}

func (s *UserService) logout(w http.ResponseWriter, r *http.Request) {
	// Stateless JWT — client clears token. Always OK for console UX.
	response.WriteOK(w, map[string]bool{"ok": true})
}

func (s *UserService) myPlan(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Unauthorized")
		return
	}
	var acc data.BillingAccount
	_ = s.DB.Where("user_id = ?", uid).First(&acc).Error
	response.WriteOK(w, map[string]interface{}{
		"planType": "quota",
		"quota":    acc.TotalGranted,
		"used":     acc.TotalSpent,
		"balance":  acc.Balance,
	})
}

func (s *UserService) me(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Unauthorized")
		return
	}
	var u data.User
	if err := s.DB.First(&u, uid).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "User not found")
		return
	}
	dto := userDTO(u)
	var acc data.BillingAccount
	if s.DB.Where("user_id = ?", u.ID).First(&acc).Error == nil {
		dto["balance"] = acc.Balance
		dto["totalGranted"] = acc.TotalGranted
		dto["totalSpent"] = acc.TotalSpent
	}
	response.WriteOK(w, dto)
}

type updateMeReq struct {
	DisplayName *string `json:"displayName"`
	Email       *string `json:"email"`
	Language    *string `json:"language"`
	Timezone    *string `json:"timezone"`
}

func (s *UserService) updateMe(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Unauthorized")
		return
	}
	var req updateMeReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "Invalid body")
		return
	}
	var u data.User
	if err := s.DB.First(&u, uid).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "User not found")
		return
	}
	if req.DisplayName != nil {
		u.DisplayName = strings.TrimSpace(*req.DisplayName)
	}
	if req.Email != nil {
		email := strings.TrimSpace(*req.Email)
		if email != "" {
			u.Email = email
		}
	}
	if req.Language != nil {
		u.Language = normalizeUILanguage(*req.Language)
	}
	if req.Timezone != nil {
		u.Timezone = strings.TrimSpace(*req.Timezone)
	}
	u.UpdatedAt = time.Now()
	if err := s.DB.Save(&u).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, "Update failed")
		return
	}
	response.WriteOK(w, userDTO(u))
}

type changePasswordReq struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

func (s *UserService) changePassword(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Unauthorized")
		return
	}
	var req changePasswordReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "Invalid body")
		return
	}
	if len(req.NewPassword) < 8 {
		response.WriteFail(w, 200, bizerr.ParamError, "password too short")
		return
	}
	var u data.User
	if err := s.DB.First(&u, uid).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "User not found")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.OldPassword)) != nil {
		response.WriteFail(w, 200, bizerr.Unauthorized, "Invalid current password")
		return
	}
	if u.MustChangePassword && req.NewPassword == req.OldPassword {
		// the temporary password an administrator handed out must not be kept
		response.WriteFail(w, 200, bizerr.ParamError, "New password must differ from the temporary one")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	u.PasswordHash = string(hash)
	u.MustChangePassword = false
	u.TokenVersion++
	u.UpdatedAt = time.Now()
	if err := s.DB.Save(&u).Error; err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	// Re-issue so this browser stays signed in; other sessions die on the bumped version.
	res, err := s.loginResult(u)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	res["ok"] = true
	response.WriteOK(w, res)
}

func normalizeUILanguage(raw string) string {
	v := strings.TrimSpace(raw)
	v = strings.ReplaceAll(v, "_", "-")
	lower := strings.ToLower(v)
	switch {
	case lower == "zh" || lower == "zh-cn" || strings.HasPrefix(lower, "zh"):
		return "zh-CN"
	case lower == "ja" || lower == "ja-jp" || strings.HasPrefix(lower, "ja"):
		return "ja"
	case lower == "en" || strings.HasPrefix(lower, "en"):
		return "en"
	default:
		if v == "" {
			return ""
		}
		return v
	}
}

func (s *UserService) getByID(w http.ResponseWriter, r *http.Request) {
	// Only the user themself or an admin may read a user record.
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	if strconv.FormatInt(uid, 10) != r.PathValue("id") {
		if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
			return
		}
	}
	var u data.User
	if err := s.DB.First(&u, r.PathValue("id")).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "User not found")
		return
	}
	response.WriteOK(w, userDTO(u))
}

func userDTO(u data.User) map[string]interface{} {
	role := u.Role
	if role == "" {
		role = "employee"
	}
	return map[string]interface{}{
		"id": u.ID, "username": u.Username, "email": u.Email,
		"displayName": u.DisplayName, "role": role, "status": u.Status,
		"language": u.Language, "timezone": u.Timezone,
		"mustChangePassword": u.MustChangePassword,
		"createdAt":          u.CreatedAt, "updatedAt": u.UpdatedAt,
	}
}
