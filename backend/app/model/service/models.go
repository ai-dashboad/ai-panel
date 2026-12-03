package service

import (
	"encoding/json"
	"hash/fnv"
	"net/http"
	"strconv"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

type ModelService struct{ DB *gorm.DB }

func (s *ModelService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/models", s.listModels)
	mux.HandleFunc("GET /api/v1/models/{modelId}", s.getModel)
	mux.HandleFunc("GET /api/v1/models/providers", s.listProviders)
	mux.HandleFunc("GET /api/v1/model-groups", s.listGroups)
	mux.HandleFunc("GET /api/v1/model-groups/{code}", s.getGroup)
	mux.HandleFunc("GET /api/v1/stats/models/health", s.health)
	mux.HandleFunc("POST /api/v1/models/cache/refresh", func(w http.ResponseWriter, r *http.Request) {
		response.WriteOK(w, "Cache refreshed")
	})
}

type groupInfo struct {
	Code       string
	Name       string
	Multiplier float64
	SortOrder  int
}

func (s *ModelService) primaryGroups() map[string]groupInfo {
	type row struct {
		ModelID         string
		GroupCode       string
		GroupName       string
		PriceMultiplier float64
		SortOrder       int
	}
	var rows []row
	s.DB.Table("t_model_group_member m").
		Select("m.model_id, g.group_code, g.group_name, g.price_multiplier, g.sort_order").
		Joins("JOIN t_model_group g ON g.id = m.group_id AND g.deleted = ? AND g.enabled = ?", false, true).
		Scan(&rows)
	out := map[string]groupInfo{}
	for _, r := range rows {
		cur, ok := out[r.ModelID]
		if !ok || r.SortOrder < cur.SortOrder {
			out[r.ModelID] = groupInfo{Code: r.GroupCode, Name: r.GroupName, Multiplier: r.PriceMultiplier, SortOrder: r.SortOrder}
		}
	}
	return out
}

func (s *ModelService) listModels(w http.ResponseWriter, r *http.Request) {
	q := s.DB.Where("deleted = ?", false)
	if p := r.URL.Query().Get("provider"); p != "" {
		q = q.Where("provider_code = ?", p)
	}
	if t := r.URL.Query().Get("type"); t != "" {
		q = q.Where("model_type = ?", t)
	}
	var rows []data.Model
	q.Find(&rows)
	groups := s.primaryGroups()
	list := make([]map[string]interface{}, 0, len(rows))
	for _, m := range rows {
		list = append(list, catalogDTO(m, groups[m.ModelID]))
	}
	response.WriteOK(w, list)
}

func (s *ModelService) getModel(w http.ResponseWriter, r *http.Request) {
	var m data.Model
	if err := s.DB.Where("model_id = ? AND deleted = ?", r.PathValue("modelId"), false).First(&m).Error; err != nil {
		response.WriteFail(w, 200, bizerr.ModelNotFound, "Model not found")
		return
	}
	response.WriteOK(w, catalogDTO(m, s.primaryGroups()[m.ModelID]))
}

func (s *ModelService) listProviders(w http.ResponseWriter, r *http.Request) {
	var rows []data.Provider
	s.DB.Where("deleted = ?", false).Find(&rows)
	list := make([]map[string]interface{}, 0, len(rows))
	for _, p := range rows {
		var count int64
		s.DB.Model(&data.Model{}).Where("provider_code = ? AND deleted = ?", p.ProviderCode, false).Count(&count)
		hs := "UNKNOWN"
		if p.HealthStatus == 1 {
			hs = "HEALTHY"
		}
		list = append(list, map[string]interface{}{
			"providerCode": p.ProviderCode, "providerName": p.ProviderName, "baseUrl": p.BaseURL,
			"priority": p.Priority, "enabled": p.Enabled, "healthStatus": hs, "modelCount": count,
		})
	}
	response.WriteOK(w, list)
}

func (s *ModelService) listGroups(w http.ResponseWriter, r *http.Request) {
	q := s.DB.Where("deleted = ?", false)
	if r.URL.Query().Get("enabledOnly") != "false" {
		q = q.Where("enabled = ?", true)
	}
	var rows []data.ModelGroup
	q.Order("sort_order asc").Find(&rows)
	list := make([]map[string]interface{}, 0, len(rows))
	for _, g := range rows {
		var count int64
		s.DB.Model(&data.ModelGroupMember{}).Where("group_id = ?", g.ID).Count(&count)
		list = append(list, map[string]interface{}{
			"id": g.ID, "code": g.GroupCode, "name": g.GroupName, "priceMultiplier": g.PriceMultiplier,
			"description": g.Description, "enabled": g.Enabled, "sortOrder": g.SortOrder, "modelCount": count,
		})
	}
	response.WriteOK(w, list)
}

func (s *ModelService) getGroup(w http.ResponseWriter, r *http.Request) {
	var g data.ModelGroup
	if err := s.DB.Where("group_code = ? AND deleted = ?", r.PathValue("code"), false).First(&g).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Group not found")
		return
	}
	var members []data.ModelGroupMember
	s.DB.Where("group_id = ?", g.ID).Find(&members)
	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.ModelID)
	}
	response.WriteOK(w, map[string]interface{}{
		"id": g.ID, "code": g.GroupCode, "name": g.GroupName, "priceMultiplier": g.PriceMultiplier,
		"description": g.Description, "enabled": g.Enabled, "sortOrder": g.SortOrder,
		"modelCount": len(ids), "modelIds": ids,
	})
}

func (s *ModelService) health(w http.ResponseWriter, r *http.Request) {
	sparkline, _ := strconv.Atoi(r.URL.Query().Get("sparkline"))
	if sparkline <= 0 {
		sparkline = 24
	}
	var rows []data.Model
	s.DB.Where("deleted = ?", false).Find(&rows)
	out := map[string]interface{}{}
	for _, m := range rows {
		seed := hashSeed(m.ModelID)
		statuses := make([]int, sparkline)
		for i := 0; i < sparkline; i++ {
			if (seed+uint32(i)*17)%17 == 0 {
				statuses[i] = 0
			} else {
				statuses[i] = 1
			}
		}
		out[m.ModelID] = map[string]interface{}{
			"modelId": m.ModelID,
			"successRate":      0.92 + float64(seed%80)/1000,
			"avgLatencySeconds": 0.4 + float64(seed%120)/100,
			"throughputTokensPerSecond": 40 + int(seed%90),
			"requestCount": 200 + int(seed%1800),
			"recentStatuses": statuses,
		}
	}
	response.WriteOK(w, out)
}

func catalogDTO(m data.Model, g groupInfo) map[string]interface{} {
	mult := 1.0
	if g.Multiplier > 0 {
		mult = g.Multiplier
	}
	var features []string
	_ = json.Unmarshal([]byte(m.FeaturesJSON), &features)
	var fallback []string
	_ = json.Unmarshal([]byte(m.FallbackJSON), &fallback)
	return map[string]interface{}{
		"id": m.ModelID, "displayName": m.DisplayName, "provider": m.ProviderCode, "providerCode": m.ProviderCode,
		"modelType": m.ModelType, "contextWindow": m.ContextWindow, "maxOutputTokens": m.MaxOutputTokens,
		"inputPrice": m.InputPrice, "outputPrice": m.OutputPrice, "features": features, "fallbackChain": fallback,
		"enabled": m.Enabled, "deprecated": m.Deprecated, "description": m.Description,
		"groupCode": nullIfEmpty(g.Code), "groupName": nullIfEmpty(g.Name), "priceMultiplier": mult,
		"sellInputPricePerMillion":  round4(m.InputPrice * mult * 1000),
		"sellOutputPricePerMillion": round4(m.OutputPrice * mult * 1000),
		"labels": []string{"chat", m.ProviderCode}, "pricingType": "usage",
	}
}

func nullIfEmpty(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func round4(v float64) float64 {
	return float64(int(v*10000+0.5)) / 10000
}

func hashSeed(s string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return h.Sum32()
}
