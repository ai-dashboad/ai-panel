package service

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/internal/modelcaps"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

type ModelService struct{ DB *gorm.DB }

func (s *ModelService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/models", s.listModels)
	mux.HandleFunc("POST /api/v1/models", s.createModel)
	mux.HandleFunc("GET /api/v1/models/providers", mw.AdminOnly(s.DB, s.listProviders))
	mux.HandleFunc("PUT /api/v1/models/{modelId}", s.updateModel)
	mux.HandleFunc("POST /api/v1/models/{modelId}/apply-upstream-cap", mw.AdminOnly(s.DB, s.applyUpstreamCap))
	mux.HandleFunc("DELETE /api/v1/models/{modelId}", s.deleteModel)
	mux.HandleFunc("GET /api/v1/models/{modelId}", s.getModel)
	mux.HandleFunc("GET /api/v1/model-groups", s.listGroups)
	mux.HandleFunc("POST /api/v1/model-groups", s.createGroup)
	mux.HandleFunc("PUT /api/v1/model-groups/{code}", s.updateGroup)
	mux.HandleFunc("DELETE /api/v1/model-groups/{code}", s.deleteGroup)
	mux.HandleFunc("GET /api/v1/model-groups/{code}", s.getGroup)
	mux.HandleFunc("GET /api/v1/stats/models/health", s.health)
	mux.HandleFunc("POST /api/v1/models/cache/refresh", mw.AdminOnly(s.DB, func(w http.ResponseWriter, r *http.Request) {
		_ = data.EnsureCatalog(s.DB)
		response.WriteOK(w, "Cache refreshed")
	}))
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
	s.DB.Table(data.ModelGroupMember{}.TableName()+" AS m").
		Select("m.model_id, g.group_code, g.group_name, g.price_multiplier, g.sort_order").
		Joins("JOIN "+data.ModelGroup{}.TableName()+" g ON g.id = m.group_id AND g.deleted = ? AND g.enabled = ?", false, true).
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

func (s *ModelService) modelLabels(modelID string) []string {
	var rows []data.ModelLabel
	s.DB.Where("model_id = ?", modelID).Order("id asc").Find(&rows)
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Label)
	}
	if len(out) == 0 {
		return []string{"chat"}
	}
	return out
}

func (s *ModelService) viewerBillingRate(r *http.Request) float64 {
	uid, ok := mw.UserID(r.Context())
	if !ok || uid <= 0 {
		return 1
	}
	var acc data.BillingAccount
	if err := s.DB.Where("user_id = ?", uid).First(&acc).Error; err != nil || acc.BillingRate <= 0 {
		return 1
	}
	return acc.BillingRate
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
	q.Order("id asc").Find(&rows)
	groups := s.primaryGroups()
	userRate := s.viewerBillingRate(r)
	list := make([]map[string]interface{}, 0, len(rows))
	for _, m := range rows {
		dto := catalogDTO(m, groups[m.ModelID], userRate)
		dto["labels"] = s.modelLabels(m.ModelID)
		list = append(list, dto)
	}
	response.WriteOK(w, list)
}

func (s *ModelService) getModel(w http.ResponseWriter, r *http.Request) {
	var m data.Model
	if err := s.DB.Where("model_id = ? AND deleted = ?", r.PathValue("modelId"), false).First(&m).Error; err != nil {
		response.WriteFail(w, 200, bizerr.ModelNotFound, "Model not found")
		return
	}
	dto := catalogDTO(m, s.primaryGroups()[m.ModelID], s.viewerBillingRate(r))
	dto["labels"] = s.modelLabels(m.ModelID)
	response.WriteOK(w, dto)
}

type modelWriteReq struct {
	ModelID         string   `json:"id"`
	DisplayName     string   `json:"displayName"`
	ProviderCode    string   `json:"provider"`
	ModelType       string   `json:"modelType"`
	ContextWindow   *int     `json:"contextWindow"`
	MaxOutputTokens *int     `json:"maxOutputTokens"`
	InputPrice      *float64 `json:"inputPrice"`
	OutputPrice     *float64 `json:"outputPrice"`
	Features        []string `json:"features"`
	FallbackChain   []string `json:"fallbackChain"`
	Enabled         *bool    `json:"enabled"`
	Deprecated      *bool    `json:"deprecated"`
	Description     string   `json:"description"`
	GroupCode       string   `json:"groupCode"`
	Labels          []string `json:"labels"`
}

func (s *ModelService) createModel(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var req modelWriteReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ModelID == "" || req.DisplayName == "" || req.ProviderCode == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "id, displayName, provider required")
		return
	}
	now := time.Now()
	mt := req.ModelType
	if mt == "" {
		mt = "CHAT"
	}
	feat, _ := json.Marshal(req.Features)
	fb, _ := json.Marshal(req.FallbackChain)
	if req.FallbackChain == nil {
		fb = []byte("[]")
	}
	in, out := 0.0, 0.0
	if req.InputPrice != nil {
		in = *req.InputPrice
	}
	if req.OutputPrice != nil {
		out = *req.OutputPrice
	}
	m := data.Model{
		ModelID: req.ModelID, DisplayName: req.DisplayName, ProviderCode: req.ProviderCode, ModelType: mt,
		ContextWindow: req.ContextWindow, MaxOutputTokens: req.MaxOutputTokens,
		InputPrice: in, OutputPrice: out, FeaturesJSON: string(feat), FallbackJSON: string(fb),
		Enabled: true, Description: req.Description, CreatedAt: now, UpdatedAt: now,
	}
	if req.Enabled != nil {
		m.Enabled = *req.Enabled
	}
	if err := s.DB.Create(&m).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, err.Error())
		return
	}
	s.replaceLabels(m.ModelID, req.Labels, req.ProviderCode)
	if req.GroupCode != "" {
		s.assignGroup(m.ModelID, req.GroupCode)
	}
	dto := catalogDTO(m, s.primaryGroups()[m.ModelID], 1)
	dto["labels"] = s.modelLabels(m.ModelID)
	response.WriteOK(w, dto)
}

func (s *ModelService) updateModel(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var m data.Model
	if err := s.DB.Where("model_id = ? AND deleted = ?", r.PathValue("modelId"), false).First(&m).Error; err != nil {
		response.WriteFail(w, 200, bizerr.ModelNotFound, "Model not found")
		return
	}
	var req modelWriteReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	if req.DisplayName != "" {
		m.DisplayName = req.DisplayName
	}
	if req.ProviderCode != "" {
		m.ProviderCode = req.ProviderCode
	}
	if req.ModelType != "" {
		m.ModelType = req.ModelType
	}
	if req.ContextWindow != nil {
		m.ContextWindow = req.ContextWindow
	}
	if req.MaxOutputTokens != nil {
		m.MaxOutputTokens = req.MaxOutputTokens
	}
	if req.InputPrice != nil {
		m.InputPrice = *req.InputPrice
	}
	if req.OutputPrice != nil {
		m.OutputPrice = *req.OutputPrice
	}
	if req.Features != nil {
		b, _ := json.Marshal(req.Features)
		m.FeaturesJSON = string(b)
	}
	if req.FallbackChain != nil {
		b, _ := json.Marshal(req.FallbackChain)
		m.FallbackJSON = string(b)
	}
	if req.Enabled != nil {
		m.Enabled = *req.Enabled
	}
	if req.Deprecated != nil {
		m.Deprecated = *req.Deprecated
	}
	if req.Description != "" {
		m.Description = req.Description
	}
	m.UpdatedAt = time.Now()
	_ = s.DB.Save(&m).Error
	if req.Labels != nil {
		s.replaceLabels(m.ModelID, req.Labels, m.ProviderCode)
	}
	if req.GroupCode != "" {
		s.assignGroup(m.ModelID, req.GroupCode)
	}
	dto := catalogDTO(m, s.primaryGroups()[m.ModelID], 1)
	dto["labels"] = s.modelLabels(m.ModelID)
	response.WriteOK(w, dto)
}

func (s *ModelService) deleteModel(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	s.DB.Model(&data.Model{}).Where("model_id = ?", r.PathValue("modelId")).
		Updates(map[string]interface{}{"deleted": true, "enabled": false, "updated_at": time.Now()})
	response.WriteOK(w, nil)
}

// applyUpstreamCap lowers catalog max_output_tokens to the upstream capability ceiling.
func (s *ModelService) applyUpstreamCap(w http.ResponseWriter, r *http.Request) {
	var m data.Model
	if err := s.DB.Where("model_id = ? AND deleted = ?", r.PathValue("modelId"), false).First(&m).Error; err != nil {
		response.WriteFail(w, 200, bizerr.ModelNotFound, "Model not found")
		return
	}
	var body struct {
		ProviderCode  string `json:"providerCode"`
		UpstreamModel string `json:"upstreamModel"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	up := strings.TrimSpace(body.UpstreamModel)
	if up == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "upstreamModel required")
		return
	}
	provider := strings.TrimSpace(body.ProviderCode)
	if provider == "" {
		provider = m.ProviderCode
	}
	cap, ok := modelcaps.Lookup(provider, up)
	if !ok || cap.MaxOut <= 0 {
		if fb := modelcaps.ProviderFallback(provider); fb > 0 {
			cap.MaxOut = fb
			ok = true
		}
	}
	if !ok || cap.MaxOut <= 0 {
		response.WriteFail(w, 200, bizerr.ParamError, "no upstream output ceiling found")
		return
	}
	old := 0
	if m.MaxOutputTokens != nil {
		old = *m.MaxOutputTokens
	}
	newVal := cap.MaxOut
	if old > 0 && old < newVal {
		newVal = old // never raise; only tighten
	}
	m.MaxOutputTokens = &newVal
	m.UpdatedAt = time.Now()
	_ = s.DB.Save(&m).Error
	response.WriteOK(w, map[string]any{
		"modelId": m.ModelID, "previousMaxOutputTokens": old, "maxOutputTokens": newVal,
		"upstreamMaxOut": cap.MaxOut, "providerCode": provider, "upstreamModel": up,
	})
}

func (s *ModelService) replaceLabels(modelID string, labels []string, provider string) {
	_ = s.DB.Where("model_id = ?", modelID).Delete(&data.ModelLabel{}).Error
	now := time.Now()
	if len(labels) == 0 {
		labels = []string{"chat", provider}
	}
	seen := map[string]bool{}
	for _, l := range labels {
		l = strings.TrimSpace(l)
		if l == "" || seen[l] {
			continue
		}
		seen[l] = true
		_ = s.DB.Create(&data.ModelLabel{ModelID: modelID, Label: l, CreatedAt: now}).Error
	}
}

func (s *ModelService) assignGroup(modelID, groupCode string) {
	var g data.ModelGroup
	if err := s.DB.Where("group_code = ? AND deleted = ?", groupCode, false).First(&g).Error; err != nil {
		return
	}
	var n int64
	s.DB.Model(&data.ModelGroupMember{}).Where("group_id = ? AND model_id = ?", g.ID, modelID).Count(&n)
	if n == 0 {
		_ = s.DB.Create(&data.ModelGroupMember{GroupID: g.ID, ModelID: modelID, CreatedAt: time.Now()}).Error
	}
}

func (s *ModelService) listProviders(w http.ResponseWriter, r *http.Request) {
	var rows []data.Provider
	s.DB.Where("deleted = ?", false).Order("id asc").Find(&rows)
	list := make([]map[string]interface{}, 0, len(rows))
	for _, p := range rows {
		var count int64
		s.DB.Model(&data.Model{}).Where("provider_code = ? AND deleted = ?", p.ProviderCode, false).Count(&count)
		hs := "UNKNOWN"
		if p.HealthStatus == 1 {
			hs = "HEALTHY"
		}
		proto := p.Protocol
		if proto == "" {
			proto = "openai"
		}
		list = append(list, map[string]interface{}{
			"providerCode": p.ProviderCode, "providerName": p.ProviderName, "baseUrl": p.BaseURL,
			"protocol": proto, "priority": p.Priority, "enabled": p.Enabled, "healthStatus": hs, "modelCount": count,
		})
	}
	response.WriteOK(w, list)
}

type groupWriteReq struct {
	Code            string   `json:"code"`
	Name            string   `json:"name"`
	PriceMultiplier *float64 `json:"priceMultiplier"`
	Description     string   `json:"description"`
	Enabled         *bool    `json:"enabled"`
	SortOrder       *int     `json:"sortOrder"`
	ModelIDs        []string `json:"modelIds"`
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
	s.DB.Where("group_id = ?", g.ID).Order("id asc").Find(&members)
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

func (s *ModelService) createGroup(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var req groupWriteReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Code == "" || req.Name == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "code and name required")
		return
	}
	now := time.Now()
	mult := 1.0
	if req.PriceMultiplier != nil {
		mult = *req.PriceMultiplier
	}
	g := data.ModelGroup{
		GroupCode: req.Code, GroupName: req.Name, PriceMultiplier: mult,
		Description: req.Description, Enabled: true, SortOrder: 100, CreatedAt: now, UpdatedAt: now,
	}
	if req.Enabled != nil {
		g.Enabled = *req.Enabled
	}
	if req.SortOrder != nil {
		g.SortOrder = *req.SortOrder
	}
	if err := s.DB.Create(&g).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, err.Error())
		return
	}
	s.replaceMembers(g.ID, req.ModelIDs)
	response.WriteOK(w, s.groupDTO(g))
}

func (s *ModelService) updateGroup(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var g data.ModelGroup
	if err := s.DB.Where("group_code = ? AND deleted = ?", r.PathValue("code"), false).First(&g).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Group not found")
		return
	}
	var req groupWriteReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	if req.Name != "" {
		g.GroupName = req.Name
	}
	if req.PriceMultiplier != nil {
		g.PriceMultiplier = *req.PriceMultiplier
	}
	if req.Description != "" {
		g.Description = req.Description
	}
	if req.Enabled != nil {
		g.Enabled = *req.Enabled
	}
	if req.SortOrder != nil {
		g.SortOrder = *req.SortOrder
	}
	g.UpdatedAt = time.Now()
	_ = s.DB.Save(&g).Error
	if req.ModelIDs != nil {
		s.replaceMembers(g.ID, req.ModelIDs)
	}
	response.WriteOK(w, s.groupDTO(g))
}

func (s *ModelService) deleteGroup(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var g data.ModelGroup
	if err := s.DB.Where("group_code = ? AND deleted = ?", r.PathValue("code"), false).First(&g).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Group not found")
		return
	}
	_ = s.DB.Model(&g).Updates(map[string]interface{}{"deleted": true, "enabled": false, "updated_at": time.Now()}).Error
	_ = s.DB.Where("group_id = ?", g.ID).Delete(&data.ModelGroupMember{}).Error
	response.WriteOK(w, nil)
}

func (s *ModelService) replaceMembers(groupID int64, modelIDs []string) {
	_ = s.DB.Where("group_id = ?", groupID).Delete(&data.ModelGroupMember{}).Error
	now := time.Now()
	seen := map[string]bool{}
	for _, id := range modelIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		_ = s.DB.Create(&data.ModelGroupMember{GroupID: groupID, ModelID: id, CreatedAt: now}).Error
	}
}

func (s *ModelService) groupDTO(g data.ModelGroup) map[string]interface{} {
	var members []data.ModelGroupMember
	s.DB.Where("group_id = ?", g.ID).Order("id asc").Find(&members)
	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.ModelID)
	}
	return map[string]interface{}{
		"id": g.ID, "code": g.GroupCode, "name": g.GroupName, "priceMultiplier": g.PriceMultiplier,
		"description": g.Description, "enabled": g.Enabled, "sortOrder": g.SortOrder,
		"modelCount": len(ids), "modelIds": ids,
	}
}

func (s *ModelService) health(w http.ResponseWriter, r *http.Request) {
	sparkline, _ := strconv.Atoi(r.URL.Query().Get("sparkline"))
	if sparkline <= 0 {
		sparkline = 24
	}
	hours, _ := strconv.Atoi(r.URL.Query().Get("hours"))
	if hours <= 0 {
		hours = 24
	}
	since := time.Now().Add(-time.Duration(hours) * time.Hour)

	var models []data.Model
	s.DB.Where("deleted = ?", false).Find(&models)
	out := map[string]interface{}{}

	type agg struct {
		ModelID      string
		Total        int64
		Successes    int64
		AvgLatency   float64
		SumOutTokens int64
		SumLatency   int64
	}
	var aggs []agg
	s.DB.Model(&data.RequestLog{}).
		Select("model_id as model_id, COUNT(*) as total, SUM(CASE WHEN success = ? OR (success = ? AND status_code >= 200 AND status_code < 300) THEN 1 ELSE 0 END) as successes, AVG(latency_ms)/1000.0 as avg_latency, SUM(output_tokens) as sum_out_tokens, SUM(latency_ms) as sum_latency", true, false).
		Where("created_at >= ? AND model_id <> ''", since).
		Group("model_id").
		Scan(&aggs)
	aggMap := map[string]agg{}
	for _, a := range aggs {
		aggMap[a.ModelID] = a
	}

	for _, m := range models {
		a, ok := aggMap[m.ModelID]
		if !ok || a.Total == 0 {
			out[m.ModelID] = map[string]interface{}{
				"modelId": m.ModelID, "successRate": nil, "avgLatencySeconds": nil,
				"throughputTokensPerSecond": nil, "requestCount": 0, "recentStatuses": []int{},
			}
			continue
		}
		successRate := float64(a.Successes) / float64(a.Total)
		tps := 0.0
		if a.SumLatency > 0 {
			tps = float64(a.SumOutTokens) / (float64(a.SumLatency) / 1000.0)
		}
		var recent []data.RequestLog
		s.DB.Where("model_id = ? AND created_at >= ?", m.ModelID, since).
			Order("id desc").Limit(sparkline).Find(&recent)
		statuses := make([]int, 0, len(recent))
		for i := len(recent) - 1; i >= 0; i-- {
			ok := recent[i].Success || (recent[i].StatusCode >= 200 && recent[i].StatusCode < 300)
			if ok {
				statuses = append(statuses, 1)
			} else {
				statuses = append(statuses, 0)
			}
		}
		out[m.ModelID] = map[string]interface{}{
			"modelId": m.ModelID, "successRate": round4(successRate),
			"avgLatencySeconds": round4(a.AvgLatency), "throughputTokensPerSecond": round4(tps),
			"requestCount": a.Total, "recentStatuses": statuses,
		}
	}
	response.WriteOK(w, out)
}

func catalogDTO(m data.Model, g groupInfo, userRate float64) map[string]interface{} {
	mult := 1.0
	if g.Multiplier > 0 {
		mult = g.Multiplier
	}
	if userRate <= 0 {
		userRate = 1
	}
	sellMult := mult * userRate
	var features []string
	_ = json.Unmarshal([]byte(m.FeaturesJSON), &features)
	var fallback []string
	_ = json.Unmarshal([]byte(m.FallbackJSON), &fallback)
	var protocols []string
	_ = json.Unmarshal([]byte(m.ProtocolsJSON), &protocols)
	if protocols == nil {
		protocols = []string{"openai"}
	}
	endpoint := m.EndpointType
	if endpoint == "" {
		endpoint = "chat"
	}
	currency := m.Currency
	if currency == "" {
		currency = "USD"
	}
	return map[string]interface{}{
		"id": m.ModelID, "displayName": m.DisplayName, "provider": m.ProviderCode, "providerCode": m.ProviderCode,
		"modelType": m.ModelType, "endpointType": endpoint, "contextWindow": m.ContextWindow, "maxOutputTokens": m.MaxOutputTokens,
		"inputPrice": m.InputPrice, "outputPrice": m.OutputPrice,
		"cacheReadPrice": m.CacheReadPrice, "cacheWritePrice": m.CacheWritePrice,
		"offPeakInputPrice": m.OffPeakInputPrice, "offPeakOutputPrice": m.OffPeakOutputPrice,
		"peakEnabled": m.PeakEnabled, "currency": currency, "protocols": protocols,
		"features": features, "fallbackChain": fallback,
		"enabled": m.Enabled, "deprecated": m.Deprecated, "description": m.Description,
		"groupCode": nullIfEmpty(g.Code), "groupName": nullIfEmpty(g.Name),
		"priceMultiplier": mult, "billingRate": userRate,
		"sellInputPricePerMillion":         round4(m.InputPrice * sellMult * 1000),
		"sellOutputPricePerMillion":        round4(m.OutputPrice * sellMult * 1000),
		"sellCacheReadPricePerMillion":     round4(m.CacheReadPrice * sellMult * 1000),
		"sellCacheWritePricePerMillion":    round4(m.CacheWritePrice * sellMult * 1000),
		"sellOffPeakInputPricePerMillion":  round4(m.OffPeakInputPrice * sellMult * 1000),
		"sellOffPeakOutputPricePerMillion": round4(m.OffPeakOutputPrice * sellMult * 1000),
		"pricingType":                      "usage",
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
