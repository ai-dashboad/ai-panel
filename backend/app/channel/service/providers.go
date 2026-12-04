package service

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

// ProviderService backs the UI Providers page (formerly channel-web).
type ProviderService struct{ DB *gorm.DB }

func (s *ProviderService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/providers", s.list)
	mux.HandleFunc("GET /api/v1/providers/presets", s.listPresets)
	mux.HandleFunc("GET /api/v1/providers/status", s.status)
	mux.HandleFunc("GET /api/v1/providers/keys", s.listKeys)
	mux.HandleFunc("POST /api/v1/providers/keys", s.createKey)
	mux.HandleFunc("PUT /api/v1/providers/keys/{id}", s.updateKey)
	mux.HandleFunc("DELETE /api/v1/providers/keys/{id}", s.deleteKey)
	mux.HandleFunc("POST /api/v1/providers/reload", func(w http.ResponseWriter, r *http.Request) {
		response.WriteOKMsg(w, true, "Key pool reloaded")
	})
	mux.HandleFunc("POST /api/v1/providers/{code}/discover-models", s.discoverModels)
	mux.HandleFunc("GET /api/v1/providers/{id}", s.get)
	mux.HandleFunc("POST /api/v1/providers", s.create)
	mux.HandleFunc("PUT /api/v1/providers/{id}", s.update)
	mux.HandleFunc("DELETE /api/v1/providers/{id}", s.delete)
}

func (s *ProviderService) list(w http.ResponseWriter, r *http.Request) {
	var rows []data.Provider
	s.DB.Where("deleted = ?", false).Order("priority asc").Find(&rows)
	list := make([]map[string]interface{}, 0, len(rows))
	for _, p := range rows {
		list = append(list, s.providerDTO(p))
	}
	response.WriteOK(w, list)
}

func (s *ProviderService) get(w http.ResponseWriter, r *http.Request) {
	var p data.Provider
	if err := s.DB.First(&p, r.PathValue("id")).Error; err != nil || p.Deleted {
		response.WriteFail(w, 200, bizerr.NotFound, "Provider not found")
		return
	}
	response.WriteOK(w, s.providerDTO(p))
}

func (s *ProviderService) create(w http.ResponseWriter, r *http.Request) {
	var body map[string]interface{}
	_ = json.NewDecoder(r.Body).Decode(&body)
	now := time.Now()
	code := str(body["type"])
	if code == "" {
		code = str(body["code"])
	}
	preset := findPreset(code)
	base := str(body["baseUrl"])
	if base == "" {
		base = preset.BaseURL
	}
	name := str(body["name"])
	if name == "" {
		name = preset.Name
	}
	if name == "" {
		name = code
	}
	proto := str(body["protocol"])
	if proto == "" {
		proto = preset.Protocol
	}
	if proto == "" {
		proto = "openai"
	}
	p := data.Provider{
		ProviderCode: code, ProviderName: name, BaseURL: base, Protocol: proto,
		APIKey: str(body["apiKey"]), Enabled: true, Priority: intVal(body["priority"], 100),
		CreatedAt: now, UpdatedAt: now,
	}
	if p.ProviderCode == "" {
		p.ProviderCode = p.ProviderName
	}
	if err := s.DB.Create(&p).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, err.Error())
		return
	}
	if p.APIKey != "" {
		_ = s.DB.Create(&data.ProviderAPIKey{
			ProviderID: p.ID, KeyName: "primary", KeyPrefix: "sk-****", KeyCipher: p.APIKey,
			Enabled: true, Weight: 100, RateLimitPerMinute: 60, Status: "active",
			CreatedAt: now, UpdatedAt: now,
		}).Error
	}
	response.WriteOK(w, s.providerDTO(p))
}

func (s *ProviderService) update(w http.ResponseWriter, r *http.Request) {
	var p data.Provider
	if err := s.DB.First(&p, r.PathValue("id")).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Provider not found")
		return
	}
	var body map[string]interface{}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if v, ok := body["name"].(string); ok {
		p.ProviderName = v
	}
	if v, ok := body["baseUrl"].(string); ok {
		p.BaseURL = v
	}
	if v, ok := body["enabled"].(bool); ok {
		p.Enabled = v
	}
	if v, ok := body["priority"].(float64); ok {
		p.Priority = int(v)
	}
	if v, ok := body["protocol"].(string); ok && v != "" {
		p.Protocol = v
	}
	if v, ok := body["apiKey"].(string); ok && v != "" {
		p.APIKey = v
	}
	p.UpdatedAt = time.Now()
	s.DB.Save(&p)
	response.WriteOK(w, s.providerDTO(p))
}

func (s *ProviderService) delete(w http.ResponseWriter, r *http.Request) {
	s.DB.Model(&data.Provider{}).Where("id = ?", r.PathValue("id")).
		Updates(map[string]interface{}{"deleted": true, "updated_at": time.Now()})
	response.WriteOK(w, nil)
}

func (s *ProviderService) listKeys(w http.ResponseWriter, r *http.Request) {
	q := s.DB.Model(&data.ProviderAPIKey{})
	if pid := r.URL.Query().Get("providerId"); pid != "" {
		q = q.Where("provider_id = ?", pid)
	}
	var rows []data.ProviderAPIKey
	q.Find(&rows)
	list := make([]map[string]interface{}, 0, len(rows))
	for _, k := range rows {
		var p data.Provider
		s.DB.First(&p, k.ProviderID)
		list = append(list, map[string]interface{}{
			"id": k.ID, "providerId": k.ProviderID, "providerName": p.ProviderName, "providerType": p.ProviderCode,
			"keyName": k.KeyName, "keyPrefix": k.KeyPrefix, "enabled": k.Enabled, "weight": k.Weight,
			"rateLimitPerMinute": k.RateLimitPerMinute, "dailyQuota": k.DailyQuota, "usedQuotaToday": k.UsedQuotaToday,
			"totalRequests": k.TotalRequests, "totalTokens": k.TotalTokens, "status": k.Status,
			"lastUsedAt": k.LastUsedAt, "createdAt": k.CreatedAt, "updatedAt": k.UpdatedAt,
		})
	}
	response.WriteOK(w, list)
}

func (s *ProviderService) createKey(w http.ResponseWriter, r *http.Request) {
	var body map[string]interface{}
	_ = json.NewDecoder(r.Body).Decode(&body)
	now := time.Now()
	k := data.ProviderAPIKey{
		ProviderID: int64(intVal(body["providerId"], 0)), KeyName: str(body["keyName"]),
		KeyPrefix: "sk-****", KeyCipher: str(body["apiKey"]), Enabled: true, Weight: 100,
		RateLimitPerMinute: 60, Status: "active", CreatedAt: now, UpdatedAt: now,
	}
	s.DB.Create(&k)
	response.WriteOK(w, k)
}

func (s *ProviderService) updateKey(w http.ResponseWriter, r *http.Request) {
	var k data.ProviderAPIKey
	if err := s.DB.First(&k, r.PathValue("id")).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Key not found")
		return
	}
	var body map[string]interface{}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if v := str(body["keyName"]); v != "" {
		k.KeyName = v
	}
	if v := str(body["apiKey"]); v != "" {
		k.KeyCipher = v
	}
	if v, ok := body["enabled"].(bool); ok {
		k.Enabled = v
	}
	if v, ok := body["weight"].(float64); ok {
		k.Weight = int(v)
	}
	k.UpdatedAt = time.Now()
	s.DB.Save(&k)
	response.WriteOK(w, k)
}

func (s *ProviderService) deleteKey(w http.ResponseWriter, r *http.Request) {
	s.DB.Delete(&data.ProviderAPIKey{}, r.PathValue("id"))
	response.WriteOK(w, nil)
}

func (s *ProviderService) status(w http.ResponseWriter, r *http.Request) {
	var rows []data.Provider
	s.DB.Where("deleted = ?", false).Find(&rows)
	healthy := 0
	items := make([]map[string]interface{}, 0, len(rows))
	for _, p := range rows {
		var active int64
		s.DB.Model(&data.ProviderAPIKey{}).Where("provider_id = ? AND enabled = ?", p.ID, true).Count(&active)
		if p.Enabled {
			healthy++
		}
		items = append(items, map[string]interface{}{
			"id": p.ID, "name": p.ProviderName, "type": p.ProviderCode, "enabled": p.Enabled, "activeKeyCount": active,
		})
	}
	response.WriteOK(w, map[string]interface{}{"healthy": healthy, "total": len(rows), "providers": items})
}

func (s *ProviderService) providerDTO(p data.Provider) map[string]interface{} {
	var keyCount, active int64
	s.DB.Model(&data.ProviderAPIKey{}).Where("provider_id = ?", p.ID).Count(&keyCount)
	s.DB.Model(&data.ProviderAPIKey{}).Where("provider_id = ? AND enabled = ?", p.ID, true).Count(&active)
	var models []string
	s.DB.Model(&data.Model{}).Where("provider_code = ? AND deleted = ?", p.ProviderCode, false).
		Pluck("model_id", &models)
	proto := p.Protocol
	if proto == "" {
		proto = "openai"
	}
	return map[string]interface{}{
		"id": p.ID, "name": p.ProviderName, "type": p.ProviderCode, "baseUrl": p.BaseURL,
		"protocol": proto, "enabled": p.Enabled, "priority": p.Priority, "timeoutSeconds": 60, "retryCount": 3,
		"description": "", "createdAt": p.CreatedAt, "updatedAt": p.UpdatedAt,
		"keyCount": keyCount, "activeKeyCount": active, "models": models,
	}
}

func str(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func intVal(v interface{}, def int) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case string:
		n, _ := strconv.Atoi(t)
		return n
	default:
		return def
	}
}
