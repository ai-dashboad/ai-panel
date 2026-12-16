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

// SysDictService is admin CRUD for system dictionaries and upstream caps.
type SysDictService struct {
	DB *gorm.DB
}

func (s *SysDictService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/dict/types", s.listTypes)
	mux.HandleFunc("POST /api/v1/admin/dict/types", s.createType)
	mux.HandleFunc("PUT /api/v1/admin/dict/types/{id}", s.updateType)
	mux.HandleFunc("DELETE /api/v1/admin/dict/types/{id}", s.deleteType)

	mux.HandleFunc("GET /api/v1/admin/dict/items", s.listItems)
	mux.HandleFunc("POST /api/v1/admin/dict/items", s.createItem)
	mux.HandleFunc("PUT /api/v1/admin/dict/items/{id}", s.updateItem)
	mux.HandleFunc("DELETE /api/v1/admin/dict/items/{id}", s.deleteItem)

	mux.HandleFunc("GET /api/v1/admin/upstream-caps", s.listCaps)
	mux.HandleFunc("GET /api/v1/admin/upstream-caps/lookup", s.lookupCap)
	mux.HandleFunc("PUT /api/v1/admin/upstream-caps/{id}", s.updateCap)
	mux.HandleFunc("DELETE /api/v1/admin/upstream-caps/{id}", s.deleteCap)
	mux.HandleFunc("POST /api/v1/admin/upstream-caps/resync", s.resyncCaps)
}

func (s *SysDictService) listTypes(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var rows []data.SysDictType
	s.DB.Order("type_code asc").Find(&rows)
	out := make([]map[string]any, 0, len(rows))
	for _, t := range rows {
		out = append(out, map[string]any{
			"id": t.ID, "typeCode": t.TypeCode, "name": t.Name, "remark": t.Remark,
			"enabled": t.Enabled, "createdAt": t.CreatedAt, "updatedAt": t.UpdatedAt,
		})
	}
	response.WriteOK(w, out)
}

func (s *SysDictService) createType(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	code := strings.TrimSpace(str(body["typeCode"]))
	name := strings.TrimSpace(str(body["name"]))
	if code == "" || name == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "typeCode and name required")
		return
	}
	now := time.Now()
	t := data.SysDictType{
		TypeCode: code, Name: name, Remark: str(body["remark"]),
		Enabled: boolOr(body["enabled"], true), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.DB.Create(&t).Error; err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "cannot create type (duplicate?)")
		return
	}
	response.WriteOK(w, map[string]any{"id": t.ID, "typeCode": t.TypeCode})
}

func (s *SysDictService) updateType(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var t data.SysDictType
	if err := s.DB.First(&t, r.PathValue("id")).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "type not found")
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	if v := str(body["name"]); v != "" {
		t.Name = v
	}
	if v, ok := body["remark"].(string); ok {
		t.Remark = v
	}
	if v, ok := body["enabled"].(bool); ok {
		t.Enabled = v
	}
	t.UpdatedAt = time.Now()
	s.DB.Save(&t)
	response.WriteOK(w, nil)
}

func (s *SysDictService) deleteType(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var t data.SysDictType
	if err := s.DB.First(&t, r.PathValue("id")).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "type not found")
		return
	}
	_ = s.DB.Where("type_code = ?", t.TypeCode).Delete(&data.SysDictItem{}).Error
	s.DB.Delete(&t)
	response.WriteOK(w, nil)
}

func (s *SysDictService) listItems(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	q := s.DB.Model(&data.SysDictItem{})
	if tc := r.URL.Query().Get("typeCode"); tc != "" {
		q = q.Where("type_code = ?", tc)
	}
	var rows []data.SysDictItem
	q.Order("type_code asc, sort asc, id asc").Find(&rows)
	out := make([]map[string]any, 0, len(rows))
	for _, it := range rows {
		out = append(out, map[string]any{
			"id": it.ID, "typeCode": it.TypeCode, "itemCode": it.ItemCode, "label": it.Label,
			"value": it.Value, "sort": it.Sort, "enabled": it.Enabled, "remark": it.Remark,
			"createdAt": it.CreatedAt, "updatedAt": it.UpdatedAt,
		})
	}
	response.WriteOK(w, out)
}

func (s *SysDictService) createItem(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	tc := strings.TrimSpace(str(body["typeCode"]))
	ic := strings.TrimSpace(str(body["itemCode"]))
	label := strings.TrimSpace(str(body["label"]))
	if tc == "" || ic == "" || label == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "typeCode, itemCode and label required")
		return
	}
	now := time.Now()
	it := data.SysDictItem{
		TypeCode: tc, ItemCode: ic, Label: label, Value: str(body["value"]),
		Sort: intVal(body["sort"], 0), Enabled: boolOr(body["enabled"], true),
		Remark: str(body["remark"]), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.DB.Create(&it).Error; err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "cannot create item (duplicate?)")
		return
	}
	response.WriteOK(w, map[string]any{"id": it.ID})
}

func (s *SysDictService) updateItem(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var it data.SysDictItem
	if err := s.DB.First(&it, r.PathValue("id")).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "item not found")
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	if v := str(body["label"]); v != "" {
		it.Label = v
	}
	if v, ok := body["value"].(string); ok {
		it.Value = v
	}
	if v, ok := body["remark"].(string); ok {
		it.Remark = v
	}
	if v, ok := body["sort"].(float64); ok {
		it.Sort = int(v)
	}
	if v, ok := body["enabled"].(bool); ok {
		it.Enabled = v
	}
	it.UpdatedAt = time.Now()
	s.DB.Save(&it)
	response.WriteOK(w, nil)
}

func (s *SysDictService) deleteItem(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	s.DB.Delete(&data.SysDictItem{}, r.PathValue("id"))
	response.WriteOK(w, nil)
}

func (s *SysDictService) lookupCap(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	provider := strings.TrimSpace(r.URL.Query().Get("provider"))
	model := strings.TrimSpace(r.URL.Query().Get("model"))
	if model == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "model required")
		return
	}
	cap, ok := modelcaps.Lookup(provider, model)
	if !ok {
		response.WriteOK(w, map[string]any{
			"found": false, "providerCode": provider, "modelId": model,
			"maxInputTokens": 0, "maxOutputTokens": 0, "features": []string{}, "allowedParams": []string{},
			"recommendedClientMaxOut": 0,
		})
		return
	}
	rec := cap.MaxOut
	if rec <= 0 {
		rec = modelcaps.ProviderFallback(provider)
	}
	response.WriteOK(w, map[string]any{
		"found": true, "providerCode": provider, "modelId": model,
		"maxInputTokens": cap.MaxIn, "maxOutputTokens": cap.MaxOut,
		"features": cap.Features, "allowedParams": cap.AllowedParams,
		"recommendedClientMaxOut": rec,
	})
}

func (s *SysDictService) listCaps(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	q := s.DB.Model(&data.UpstreamModelCap{})
	if p := r.URL.Query().Get("provider"); p != "" {
		q = q.Where("provider_code LIKE ?", "%"+p+"%")
	}
	if m := r.URL.Query().Get("model"); m != "" {
		q = q.Where("model_id LIKE ?", "%"+m+"%")
	}
	if src := r.URL.Query().Get("source"); src != "" {
		q = q.Where("source = ?", src)
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 50
	}
	var total int64
	q.Count(&total)
	var rows []data.UpstreamModelCap
	q.Order("provider_code asc, model_id asc").Offset((page - 1) * size).Limit(size).Find(&rows)
	list := make([]map[string]any, 0, len(rows))
	for _, c := range rows {
		list = append(list, capDTO(c))
	}
	response.WriteOK(w, map[string]any{"total": total, "page": page, "pageSize": size, "items": list})
}

func (s *SysDictService) updateCap(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var c data.UpstreamModelCap
	if err := s.DB.First(&c, r.PathValue("id")).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "cap not found")
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	if v, ok := body["maxInputTokens"].(float64); ok {
		c.MaxInputTokens = int(v)
	}
	if v, ok := body["maxOutputTokens"].(float64); ok {
		c.MaxOutputTokens = int(v)
	}
	if v, ok := body["mode"].(string); ok {
		c.Mode = v
	}
	if v, ok := body["features"].([]any); ok {
		ss := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				ss = append(ss, s)
			}
		}
		b, _ := json.Marshal(ss)
		c.FeaturesJSON = string(b)
	}
	if v, ok := body["allowedParams"].([]any); ok {
		ss := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				ss = append(ss, s)
			}
		}
		b, _ := json.Marshal(ss)
		c.AllowedParamsJSON = string(b)
	}
	if v, ok := body["enabled"].(bool); ok {
		c.Enabled = v
	}
	if v, ok := body["source"].(string); ok && (v == data.CapSourceSeed || v == data.CapSourceCustom) {
		c.Source = v
	} else {
		c.Source = data.CapSourceCustom // admin edit marks custom
	}
	c.UpdatedAt = time.Now()
	s.DB.Save(&c)
	data.InstallModelcapsStore(s.DB) // refresh process cache
	response.WriteOK(w, capDTO(c))
}

func (s *SysDictService) deleteCap(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	s.DB.Delete(&data.UpstreamModelCap{}, r.PathValue("id"))
	response.WriteOK(w, nil)
}

func (s *SysDictService) resyncCaps(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	if err := data.EnsureUpstreamCaps(s.DB, true); err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	data.InstallModelcapsStore(s.DB)
	var n int64
	s.DB.Model(&data.UpstreamModelCap{}).Count(&n)
	response.WriteOK(w, map[string]any{"count": n, "sourceRef": modelcaps.SourceRef()})
}

func capDTO(c data.UpstreamModelCap) map[string]any {
	var feats, params []string
	_ = json.Unmarshal([]byte(c.FeaturesJSON), &feats)
	_ = json.Unmarshal([]byte(c.AllowedParamsJSON), &params)
	return map[string]any{
		"id": c.ID, "providerCode": c.ProviderCode, "modelId": c.ModelID,
		"maxInputTokens": c.MaxInputTokens, "maxOutputTokens": c.MaxOutputTokens,
		"mode": c.Mode, "features": feats, "allowedParams": params,
		"source": c.Source, "enabled": c.Enabled,
		"createdAt": c.CreatedAt, "updatedAt": c.UpdatedAt,
	}
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func boolOr(v any, def bool) bool {
	b, ok := v.(bool)
	if !ok {
		return def
	}
	return b
}

func intVal(v any, def int) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	default:
		return def
	}
}
