package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

const maxKeysPerUser = 10

type KeyService struct{ DB *gorm.DB }

func (s *KeyService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/keys", s.create)
	mux.HandleFunc("GET /api/v1/keys", s.list)
	mux.HandleFunc("GET /api/v1/keys/{keyId}", s.get)
	mux.HandleFunc("PUT /api/v1/keys/{keyId}", s.update)
	mux.HandleFunc("DELETE /api/v1/keys/{keyId}", s.delete)
	mux.HandleFunc("POST /api/v1/keys/{keyId}/regenerate", s.regenerate)
	mux.HandleFunc("POST /api/v1/keys/internal/validate", mw.AdminOnly(s.DB, s.validate))
	mux.HandleFunc("GET /api/v1/keys/validate", mw.AdminOnly(s.DB, s.validateQuery))
	mux.HandleFunc("POST /api/v1/keys/ensure-default", s.ensureDefault)
}

type createKeyReq struct {
	Name                string   `json:"name"`
	Description         string   `json:"description"`
	AllowedModels       []string `json:"allowedModels"`
	RateLimitPerMinute  *int     `json:"rateLimitPerMinute"`
	TokenLimitPerMinute *int     `json:"tokenLimitPerMinute"` // TPM override; nil/0 = gateway default
	MaxConcurrency      *int     `json:"maxConcurrency"`      // in-flight cap override; nil/0 = gateway default
	ExpiresAt           *string  `json:"expiresAt"`
}

func (s *KeyService) create(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Not authenticated")
		return
	}
	var req createKeyReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "name required")
		return
	}
	if msg := validateLimits(req); msg != "" {
		response.WriteFail(w, 200, bizerr.ParamError, msg)
		return
	}
	var count int64
	s.DB.Model(&data.APIKey{}).Where("user_id = ? AND deleted = ?", uid, false).Count(&count)
	if count >= maxKeysPerUser {
		response.WriteFail(w, 200, bizerr.APIKeyLimitReached, fmt.Sprintf("Maximum %d API Keys allowed per user", maxKeysPerUser))
		return
	}
	row, full, err := s.issue(uid, req)
	if err != nil {
		code := bizerr.InternalError
		if strings.Contains(err.Error(), "expiresAt") {
			code = bizerr.ParamError
		}
		response.WriteFail(w, 200, code, err.Error())
		return
	}
	response.WriteOK(w, keyDTO(s.DB, row, full))
}

func (s *KeyService) list(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Not authenticated")
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("pageNum"))
	size, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	var total int64
	q := s.DB.Model(&data.APIKey{}).Where("user_id = ? AND deleted = ?", uid, false)
	q.Count(&total)
	var rows []data.APIKey
	q.Order("created_at desc").Limit(size).Offset((page - 1) * size).Find(&rows)
	list := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		list = append(list, keyDTO(s.DB, row, ""))
	}
	totalPages := int((total + int64(size) - 1) / int64(size))
	response.WriteOK(w, map[string]interface{}{
		"pageNum": page, "pageSize": size, "total": total, "totalPages": totalPages,
		"list": list, "hasNext": page < totalPages, "hasPrevious": page > 1,
	})
}

func (s *KeyService) get(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Not authenticated")
		return
	}
	var row data.APIKey
	if err := s.DB.Where("key_id = ? AND user_id = ? AND deleted = ?", r.PathValue("keyId"), uid, false).First(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "API key not found")
		return
	}
	response.WriteOK(w, keyDTO(s.DB, row, ""))
}

func (s *KeyService) update(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Not authenticated")
		return
	}
	var row data.APIKey
	if err := s.DB.Where("key_id = ? AND user_id = ? AND deleted = ?", r.PathValue("keyId"), uid, false).First(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "API key not found")
		return
	}
	var req createKeyReq
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Name != "" {
		row.Name = req.Name
	}
	if req.Description != "" {
		row.Description = req.Description
	}
	if req.AllowedModels != nil {
		b, _ := json.Marshal(req.AllowedModels)
		row.AllowedModelsJSON = string(b)
	}
	if msg := validateLimits(req); msg != "" {
		response.WriteFail(w, 200, bizerr.ParamError, msg)
		return
	}
	if req.ExpiresAt != nil {
		exp, err := parseExpiresAt(*req.ExpiresAt)
		if err != nil {
			response.WriteFail(w, 200, bizerr.ParamError, err.Error())
			return
		}
		row.ExpiresAt = exp // nil clears expiry when "" sent
	}
	row.RateLimitOverride = req.RateLimitPerMinute
	row.TPMLimitOverride = req.TokenLimitPerMinute
	row.ConcurrencyOverride = req.MaxConcurrency
	row.UpdatedAt = time.Now()
	s.DB.Save(&row)
	response.WriteOK(w, keyDTO(s.DB, row, ""))
}

func (s *KeyService) delete(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Not authenticated")
		return
	}
	s.DB.Model(&data.APIKey{}).Where("key_id = ? AND user_id = ?", r.PathValue("keyId"), uid).
		Updates(map[string]interface{}{"deleted": true, "updated_at": time.Now()})
	response.WriteOK(w, nil)
}

func (s *KeyService) regenerate(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Not authenticated")
		return
	}
	var old data.APIKey
	if err := s.DB.Where("key_id = ? AND user_id = ? AND deleted = ?", r.PathValue("keyId"), uid, false).First(&old).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "API key not found")
		return
	}
	old.Deleted = true
	old.UpdatedAt = time.Now()
	s.DB.Save(&old)
	var models []string
	if old.AllowedModelsJSON != "" {
		_ = json.Unmarshal([]byte(old.AllowedModelsJSON), &models)
	}
	var expStr *string
	if old.ExpiresAt != nil {
		s := old.ExpiresAt.UTC().Format(time.RFC3339)
		expStr = &s
	}
	row, full, err := s.issue(uid, createKeyReq{
		Name: old.Name, Description: old.Description, AllowedModels: models, ExpiresAt: expStr,
		RateLimitPerMinute: old.RateLimitOverride, TokenLimitPerMinute: old.TPMLimitOverride, MaxConcurrency: old.ConcurrencyOverride,
	})
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	response.WriteOK(w, keyDTO(s.DB, row, full))
}

func (s *KeyService) ensureDefault(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Not authenticated")
		return
	}
	var existing data.APIKey
	err := s.DB.Where("user_id = ? AND deleted = ?", uid, false).Order("created_at asc").First(&existing).Error
	if err == nil {
		response.WriteOK(w, keyDTO(s.DB, existing, ""))
		return
	}
	row, full, err := s.issue(uid, createKeyReq{Name: "Default", Description: "Auto-created default key"})
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	response.WriteOK(w, keyDTO(s.DB, row, full))
}

func (s *KeyService) validate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		APIKey string `json:"apiKey"`
		Model  string `json:"model"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	response.WriteOK(w, s.doValidate(body.APIKey, body.Model))
}

func (s *KeyService) validateQuery(w http.ResponseWriter, r *http.Request) {
	response.WriteOK(w, s.doValidate(r.URL.Query().Get("key"), r.URL.Query().Get("model")))
}

func (s *KeyService) doValidate(apiKey, model string) map[string]interface{} {
	if apiKey == "" || !strings.HasPrefix(apiKey, "sk-") {
		return map[string]interface{}{"valid": false, "reason": "invalid format"}
	}
	hash := hashKey(apiKey)
	var row data.APIKey
	if err := s.DB.Where("key_hash = ? AND deleted = ?", hash, false).First(&row).Error; err != nil {
		return map[string]interface{}{"valid": false, "reason": "not found"}
	}
	if row.Status != 1 {
		return map[string]interface{}{"valid": false, "reason": "disabled"}
	}
	if row.ExpiresAt != nil && row.ExpiresAt.Before(time.Now()) {
		return map[string]interface{}{"valid": false, "reason": "expired"}
	}
	if model != "" && !keyAllowsModelJSON(row.AllowedModelsJSON, model) {
		return map[string]interface{}{"valid": false, "reason": "model not allowed"}
	}
	now := time.Now()
	row.LastUsedAt = &now
	s.DB.Save(&row)
	return map[string]interface{}{
		"valid": true, "userId": row.UserID, "keyId": row.KeyID, "model": model,
	}
}

func (s *KeyService) issue(userID int64, req createKeyReq) (data.APIKey, string, error) {
	full, keyID, prefix := generateKey()
	var allowed string
	if len(req.AllowedModels) > 0 {
		b, _ := json.Marshal(req.AllowedModels)
		allowed = string(b)
	}
	exp, err := parseExpiresAtPtr(req.ExpiresAt)
	if err != nil {
		return data.APIKey{}, "", err
	}
	now := time.Now()
	row := data.APIKey{
		UserID: userID, KeyID: keyID, KeyHash: hashKey(full), KeyPrefix: prefix,
		Name: req.Name, Description: req.Description, Status: 1,
		AllowedModelsJSON: allowed, RateLimitOverride: req.RateLimitPerMinute,
		TPMLimitOverride: req.TokenLimitPerMinute, ConcurrencyOverride: req.MaxConcurrency,
		ExpiresAt: exp, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.DB.Create(&row).Error; err != nil {
		return row, "", err
	}
	return row, full, nil
}

// parseExpiresAtPtr accepts RFC3339 / date-only; empty string clears; nil means omit.
func parseExpiresAtPtr(raw *string) (*time.Time, error) {
	if raw == nil {
		return nil, nil
	}
	return parseExpiresAt(*raw)
}

func parseExpiresAt(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z07:00", "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return &t, nil
		}
	}
	return nil, fmt.Errorf("expiresAt must be RFC3339 or YYYY-MM-DD")
}

func keyAllowsModelJSON(allowedJSON, modelID string) bool {
	allowedJSON = strings.TrimSpace(allowedJSON)
	if allowedJSON == "" || allowedJSON == "null" || allowedJSON == "[]" {
		return true
	}
	var allowed []string
	if err := json.Unmarshal([]byte(allowedJSON), &allowed); err != nil {
		return false
	}
	if len(allowed) == 0 {
		return true
	}
	m := strings.ToLower(strings.TrimSpace(modelID))
	for _, a := range allowed {
		a = strings.ToLower(strings.TrimSpace(a))
		switch {
		case a == "":
		case a == "*" || a == m:
			return true
		case strings.HasSuffix(a, "*") && strings.HasPrefix(m, strings.TrimSuffix(a, "*")):
			return true
		}
	}
	return false
}

func keyDTO(db *gorm.DB, row data.APIKey, full string) map[string]interface{} {
	var models []string
	if row.AllowedModelsJSON != "" {
		_ = json.Unmarshal([]byte(row.AllowedModelsJSON), &models)
	}
	out := map[string]interface{}{
		"id": row.KeyID, "keyPrefix": row.KeyPrefix, "fullKey": nil,
		"name": row.Name, "description": row.Description, "status": row.Status,
		"allowedModels": models, "rateLimitPerMinute": row.RateLimitOverride,
		"expiresAt": row.ExpiresAt, "lastUsedAt": row.LastUsedAt, "createdAt": row.CreatedAt,
		"tokenLimitPerMinute": row.TPMLimitOverride, "maxConcurrency": row.ConcurrencyOverride,
	}
	addLimitInfo(db, out, row)
	if full != "" {
		out["fullKey"] = full
	}
	return out
}

func generateKey() (full, keyID, prefix string) {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b[:6])
	secret := hex.EncodeToString(b[6:])
	full = "sk-" + id + secret
	return full, id, "sk-" + id[:4] + "..." + secret[len(secret)-4:]
}

func hashKey(full string) string {
	sum := sha256.Sum256([]byte(full))
	return hex.EncodeToString(sum[:])
}

const maxLimitValue = 100_000_000

// validateLimits rejects negative / absurd limit overrides.
func validateLimits(req createKeyReq) string {
	for name, v := range map[string]*int{"rateLimitPerMinute": req.RateLimitPerMinute, "tokenLimitPerMinute": req.TokenLimitPerMinute, "maxConcurrency": req.MaxConcurrency} {
		if v != nil && (*v < 0 || *v > maxLimitValue) {
			return name + " must be between 0 and 100000000 (0 = gateway default)"
		}
	}
	return ""
}
