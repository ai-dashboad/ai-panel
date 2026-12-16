package service

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/keypool"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

// ProviderService backs the UI Providers page (formerly channel-web).
type ProviderService struct{ DB *gorm.DB }

func (s *ProviderService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/providers", mw.AdminOnly(s.DB, s.list))
	mux.HandleFunc("GET /api/v1/providers/presets", mw.AdminOnly(s.DB, s.listPresets))
	mux.HandleFunc("GET /api/v1/providers/status", mw.AdminOnly(s.DB, s.status))
	mux.HandleFunc("GET /api/v1/providers/keys", s.listKeys)
	mux.HandleFunc("POST /api/v1/providers/keys", s.createKey)
	mux.HandleFunc("PUT /api/v1/providers/keys/{id}", s.updateKey)
	mux.HandleFunc("DELETE /api/v1/providers/keys/{id}", s.deleteKey)
	mux.HandleFunc("POST /api/v1/providers/keys/{id}/reset", s.resetKey)
	mux.HandleFunc("POST /api/v1/providers/reload", mw.AdminOnly(s.DB, func(w http.ResponseWriter, r *http.Request) {
		response.WriteOKMsg(w, true, "Key pool reloaded")
	}))
	mux.HandleFunc("POST /api/v1/providers/{code}/discover-models", s.discoverModels)
	mux.HandleFunc("GET /api/v1/providers/{id}", mw.AdminOnly(s.DB, s.get))
	mux.HandleFunc("POST /api/v1/providers", s.create)
	mux.HandleFunc("PUT /api/v1/providers/{id}", s.update)
	mux.HandleFunc("DELETE /api/v1/providers/{id}", s.delete)
	mux.HandleFunc("POST /api/v1/admin/providers/{id}/keys/{keyId}/test", s.testKey)
	s.registerMappingRoutes(mux)
}

// pool is the key pool shared with the dispatch path and the health loop (same *gorm.DB).
func (s *ProviderService) pool() *keypool.Pool { return keypool.For(s.DB) }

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
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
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
	if v, ok := body["healthProbe"].(bool); ok {
		p.ConfigJSON = keypool.SetProbeEnabled(p.ConfigJSON, v)
	}
	plainKey := p.APIKey
	sealed, err := data.SealUpstreamKey(plainKey)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "cannot encrypt API key")
		return
	}
	p.APIKey = sealed
	if err := s.DB.Create(&p).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, err.Error())
		return
	}
	if plainKey != "" {
		// RateLimitPerMinute 0 = unlimited (the pool now enforces limits, so no surprise 60 rpm cap).
		k := data.ProviderAPIKey{
			ProviderID: p.ID, KeyName: "primary", KeyPrefix: data.MaskUpstreamKey(plainKey), KeyCipher: sealed,
			Enabled: true, Weight: 100, Status: "active", CreatedAt: now, UpdatedAt: now,
		}
		_ = data.CreateProviderAPIKey(s.DB, &k)
	}
	response.WriteOK(w, s.providerDTO(p))
}

func (s *ProviderService) update(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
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
	if v, ok := body["healthProbe"].(bool); ok {
		p.ConfigJSON = keypool.SetProbeEnabled(p.ConfigJSON, v)
	}
	newKey := ""
	if v, ok := body["apiKey"].(string); ok && v != "" {
		sealed, err := data.SealUpstreamKey(v)
		if err != nil {
			response.WriteFail(w, 200, bizerr.InternalError, "cannot encrypt API key")
			return
		}
		p.APIKey, newKey = sealed, v
	}
	p.UpdatedAt = time.Now()
	s.DB.Save(&p)
	if newKey != "" {
		s.syncPrimaryKey(p, newKey)
	}
	response.WriteOK(w, s.providerDTO(p))
}

// syncPrimaryKey keeps the pool's "primary" key in step with provider.APIKey (the pool wins at
// dispatch time, so a rotated provider key must reach it).
func (s *ProviderService) syncPrimaryKey(p data.Provider, plain string) {
	now := time.Now()
	res := s.DB.Model(&data.ProviderAPIKey{}).Where("provider_id = ? AND key_name = ?", p.ID, "primary").
		Updates(map[string]interface{}{
			"key_cipher": p.APIKey, "key_prefix": data.MaskUpstreamKey(plain), "status": "active",
			"consecutive_failures": 0, "cooldown_until": nil, "updated_at": now,
		})
	if res.Error == nil && res.RowsAffected == 0 {
		var n int64
		s.DB.Model(&data.ProviderAPIKey{}).Where("provider_id = ?", p.ID).Count(&n)
		if n == 0 { // only seed a pool key when the pool is empty; otherwise the admin manages it
			k := data.ProviderAPIKey{
				ProviderID: p.ID, KeyName: "primary", KeyPrefix: data.MaskUpstreamKey(plain), KeyCipher: p.APIKey,
				Enabled: true, Weight: 100, Status: "active", CreatedAt: now, UpdatedAt: now,
			}
			_ = data.CreateProviderAPIKey(s.DB, &k)
		}
	}
}

func (s *ProviderService) delete(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	s.DB.Model(&data.Provider{}).Where("id = ?", r.PathValue("id")).
		Updates(map[string]interface{}{"deleted": true, "updated_at": time.Now()})
	response.WriteOK(w, nil)
}

// keyDTO is the admin view of a pool key. It never contains the key or its ciphertext.
func (s *ProviderService) keyDTO(k data.ProviderAPIKey, p data.Provider) map[string]interface{} {
	ks := s.pool().Inspect(k)
	var rate interface{}
	if ks.SuccessRate != nil {
		rate = *ks.SuccessRate
	}
	return map[string]interface{}{
		"id": k.ID, "providerId": k.ProviderID, "providerName": p.ProviderName, "providerType": p.ProviderCode,
		"keyName": k.KeyName, "keyPrefix": k.KeyPrefix, "baseUrl": k.BaseURL, "enabled": k.Enabled, "weight": k.Weight, "priority": k.Priority,
		"rateLimitPerMinute": k.RateLimitPerMinute, "dailyQuota": k.DailyQuota, "usedQuotaToday": ks.UsedToday,
		"totalRequests": k.TotalRequests, "totalTokens": k.TotalTokens, "status": k.Status,
		"state": ks.State, "cooldownUntil": ks.CooldownUntil, "lastErrorClass": ks.LastErrorClass, "lastErrorAt": ks.LastErrorAt,
		"successRate": rate, "recentSamples": ks.Samples, "rpmUsed": ks.RPMUsed,
		"consecutiveFailures": k.ConsecutiveFailures, "lastCheckedAt": k.LastCheckedAt,
		"lastUsedAt": k.LastUsedAt, "createdAt": k.CreatedAt, "updatedAt": k.UpdatedAt,
	}
}

func (s *ProviderService) listKeys(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	q := s.DB.Model(&data.ProviderAPIKey{})
	if pid := r.URL.Query().Get("providerId"); pid != "" {
		q = q.Where("provider_id = ?", pid)
	}
	var rows []data.ProviderAPIKey
	q.Order("provider_id asc, priority asc, id asc").Find(&rows)
	provs := map[int64]data.Provider{}
	list := make([]map[string]interface{}, 0, len(rows))
	for _, k := range rows {
		p, ok := provs[k.ProviderID]
		if !ok {
			s.DB.First(&p, k.ProviderID)
			provs[k.ProviderID] = p
		}
		list = append(list, s.keyDTO(k, p))
	}
	response.WriteOK(w, list)
}

func (s *ProviderService) createKey(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var body map[string]interface{}
	_ = json.NewDecoder(r.Body).Decode(&body)
	var p data.Provider
	if err := s.DB.First(&p, intVal(body["providerId"], 0)).Error; err != nil || p.Deleted {
		response.WriteFail(w, 200, bizerr.NotFound, "Provider not found")
		return
	}
	plain := str(body["apiKey"])
	if plain == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "apiKey required")
		return
	}
	sealed, err := data.SealUpstreamKey(plain)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "cannot encrypt API key")
		return
	}
	now := time.Now()
	name := str(body["keyName"])
	if name == "" {
		name = "key-" + strconv.FormatInt(now.Unix(), 10)
	}
	k := data.ProviderAPIKey{
		ProviderID: p.ID, KeyName: name, KeyPrefix: data.MaskUpstreamKey(plain), KeyCipher: sealed,
		BaseURL: strings.TrimSpace(str(body["baseUrl"])),
		Enabled: true, Weight: intVal(body["weight"], 100), Priority: intVal(body["priority"], 0),
		RateLimitPerMinute: intVal(body["rateLimitPerMinute"], 0), DailyQuota: int64(intVal(body["dailyQuota"], 0)),
		Status: "active", CreatedAt: now, UpdatedAt: now,
	}
	if v, ok := body["enabled"].(bool); ok {
		k.Enabled = v
	}
	if err := validateKeyLimits(k); err != "" {
		response.WriteFail(w, 200, bizerr.ParamError, err)
		return
	}
	if err := data.CreateProviderAPIKey(s.DB, &k); err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "cannot create key")
		return
	}
	response.WriteOK(w, s.keyDTO(k, p))
}

func validateKeyLimits(k data.ProviderAPIKey) string {
	switch {
	case k.Weight < 0 || k.Weight > 10000:
		return "weight must be between 0 and 10000"
	case k.Priority < 0 || k.Priority > 1000:
		return "priority must be between 0 and 1000"
	case k.RateLimitPerMinute < 0:
		return "rateLimitPerMinute must be >= 0 (0 = unlimited)"
	case k.DailyQuota < 0:
		return "dailyQuota must be >= 0 (0 = unlimited)"
	}
	return ""
}

func (s *ProviderService) updateKey(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var k data.ProviderAPIKey
	if err := s.DB.First(&k, r.PathValue("id")).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Key not found")
		return
	}
	var body map[string]interface{}
	_ = json.NewDecoder(r.Body).Decode(&body)
	revive := false
	if v := str(body["keyName"]); v != "" {
		k.KeyName = v
	}
	if v := str(body["apiKey"]); v != "" {
		sealed, err := data.SealUpstreamKey(v)
		if err != nil {
			response.WriteFail(w, 200, bizerr.InternalError, "cannot encrypt API key")
			return
		}
		k.KeyCipher, k.KeyPrefix, revive = sealed, data.MaskUpstreamKey(v), true // a new credential gets a clean slate
	}
	if v, ok := body["enabled"].(bool); ok {
		if v && !k.Enabled {
			revive = true
		}
		k.Enabled = v
	}
	if str(body["status"]) == "active" {
		revive = true
	}
	if v, ok := body["weight"].(float64); ok {
		k.Weight = int(v)
	}
	if v, ok := body["priority"].(float64); ok {
		k.Priority = int(v)
	}
	if v, ok := body["rateLimitPerMinute"].(float64); ok {
		k.RateLimitPerMinute = int(v)
	}
	if v, ok := body["dailyQuota"].(float64); ok {
		k.DailyQuota = int64(v)
	}
	if v, ok := body["baseUrl"].(string); ok {
		k.BaseURL = strings.TrimSpace(v)
	}
	if msg := validateKeyLimits(k); msg != "" {
		response.WriteFail(w, 200, bizerr.ParamError, msg)
		return
	}
	if revive {
		k.Status, k.ConsecutiveFailures, k.CooldownUntil = "active", 0, nil
		s.pool().Reset(k.ID)
	}
	k.UpdatedAt = time.Now()
	s.DB.Save(&k)
	var p data.Provider
	s.DB.First(&p, k.ProviderID)
	response.WriteOK(w, s.keyDTO(k, p))
}

// resetKey clears an invalid/cooling key (status active, no cooldown, failure counters zeroed).
func (s *ProviderService) resetKey(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var k data.ProviderAPIKey
	if err := s.DB.First(&k, r.PathValue("id")).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Key not found")
		return
	}
	s.DB.Model(&k).UpdateColumns(map[string]interface{}{
		"status": "active", "consecutive_failures": 0, "cooldown_until": nil, "updated_at": time.Now(),
	})
	s.pool().Reset(k.ID)
	s.DB.First(&k, k.ID)
	var p data.Provider
	s.DB.First(&p, k.ProviderID)
	response.WriteOK(w, s.keyDTO(k, p))
}

func (s *ProviderService) deleteKey(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	s.DB.Delete(&data.ProviderAPIKey{}, r.PathValue("id"))
	response.WriteOK(w, nil)
}

// testKey runs one cheap, non-billing probe (GET /models) with the stored key and applies the
// result to the pool state. The response carries status/class/latency only, never the key.
func (s *ProviderService) testKey(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var p data.Provider
	if err := s.DB.First(&p, r.PathValue("id")).Error; err != nil || p.Deleted {
		response.WriteFail(w, 200, bizerr.NotFound, "Provider not found")
		return
	}
	var k data.ProviderAPIKey
	if err := s.DB.Where("id = ? AND provider_id = ?", r.PathValue("keyId"), p.ID).First(&k).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Key not found")
		return
	}
	res := s.pool().TestKey(r.Context(), nil, p, &k)
	var cur data.ProviderAPIKey
	s.DB.First(&cur, k.ID)
	response.WriteOK(w, map[string]interface{}{
		"ok": res.OK, "inconclusive": res.Inconclusive, "httpStatus": res.Status, "errorClass": string(res.Class),
		"latencyMs": res.LatencyMs, "key": s.keyDTO(cur, p),
	})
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
		Order("id asc").Pluck("model_id", &models)
	proto := p.Protocol
	if proto == "" {
		proto = "openai"
	}
	var circuit interface{}
	if until, open := s.pool().ProviderCooldown(p.ID); open {
		circuit = until
	}
	return map[string]interface{}{
		"id": p.ID, "name": p.ProviderName, "type": p.ProviderCode, "baseUrl": p.BaseURL,
		"protocol": proto, "enabled": p.Enabled, "priority": p.Priority, "timeoutSeconds": 60, "retryCount": 3,
		"description": "", "createdAt": p.CreatedAt, "updatedAt": p.UpdatedAt,
		"keyCount": keyCount, "activeKeyCount": active, "models": models,
		"healthStatus": healthName(p.HealthStatus), "healthCheckedAt": p.HealthCheckedAt, "healthError": p.HealthError,
		"healthProbe": keypool.ProbeEnabled(p), "circuitOpenUntil": circuit,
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

func healthName(v int) string {
	switch v {
	case 1:
		return "up"
	case 2:
		return "down"
	}
	return "unknown"
}
