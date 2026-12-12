package service

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/auth"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type UserService struct {
	DB  *gorm.DB
	JWT *auth.Manager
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
}

type registerReq struct {
	Username    string `json:"username"`
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
}

type loginReq struct {
	UsernameOrEmail string `json:"usernameOrEmail"`
	Password        string `json:"password"`
}

func (s *UserService) register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "Invalid body")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.TrimSpace(req.Email)
	if req.Username == "" || req.Email == "" || len(req.Password) < 6 {
		response.WriteFail(w, 200, bizerr.ParamError, "username/email/password required")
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
	if err := s.DB.Create(&u).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, "Username or email already exists")
		return
	}
	_ = s.DB.Create(&data.BillingAccount{
		UserID: u.ID, Balance: 0, Currency: "USD", UpdatedAt: time.Now(),
	}).Error
	response.WriteOK(w, userDTO(u))
}

func (s *UserService) login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "Invalid body")
		return
	}
	var u data.User
	q := s.DB.Where("username = ? OR email = ?", req.UsernameOrEmail, req.UsernameOrEmail).First(&u)
	if q.Error != nil {
		response.WriteFail(w, 200, bizerr.Unauthorized, "Invalid credentials")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
		response.WriteFail(w, 200, bizerr.Unauthorized, "Invalid credentials")
		return
	}
	if u.Role == "" {
		u.Role = "employee"
	}
	token, exp, err := s.JWT.Issue(u.ID, u.Username, u.Role)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	response.WriteOK(w, map[string]interface{}{
		"token":     token,
		"expiresAt": exp.UTC().Format(time.RFC3339),
		"user":      userDTO(u),
	})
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
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	u.PasswordHash = string(hash)
	u.UpdatedAt = time.Now()
	if err := s.DB.Save(&u).Error; err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	response.WriteOK(w, map[string]bool{"ok": true})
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
		"createdAt": u.CreatedAt, "updatedAt": u.UpdatedAt,
	}
}
