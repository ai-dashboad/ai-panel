package service

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/modelmap"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

// registerMappingRoutes exposes the model-mapping admin CRUD (see docs/CHANNELS.md).
func (s *ProviderService) registerMappingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/model-mappings", s.listMappings)
	mux.HandleFunc("POST /api/v1/admin/model-mappings", s.createMapping)
	mux.HandleFunc("PUT /api/v1/admin/model-mappings/{id}", s.updateMapping)
	mux.HandleFunc("DELETE /api/v1/admin/model-mappings/{id}", s.deleteMapping)
}

func mappingDTO(m data.ModelMapping) map[string]interface{} {
	groups := []string{}
	for _, g := range strings.Split(m.GroupCodes, ",") {
		if g = strings.TrimSpace(g); g != "" {
			groups = append(groups, g)
		}
	}
	return map[string]interface{}{
		"id": m.ID, "publicModel": m.PublicModel, "upstreamModel": m.UpstreamModel, "providerCode": m.ProviderCode,
		"groupCodes": groups, "enabled": m.Enabled, "description": m.Description,
		"wildcard": strings.HasSuffix(m.PublicModel, "*"), "createdAt": m.CreatedAt, "updatedAt": m.UpdatedAt,
	}
}

func (s *ProviderService) listMappings(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var rows []data.ModelMapping
	s.DB.Order("public_model asc, provider_code asc").Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, m := range rows {
		out = append(out, mappingDTO(m))
	}
	response.WriteOK(w, out)
}

type mappingBody struct {
	PublicModel   *string          `json:"publicModel"`
	UpstreamModel *string          `json:"upstreamModel"`
	ProviderCode  *string          `json:"providerCode"`
	GroupCodes    *json.RawMessage `json:"groupCodes"`
	Enabled       *bool            `json:"enabled"`
	Description   *string          `json:"description"`
}

// groupString accepts "a,b" or ["a","b"].
func groupString(raw *json.RawMessage) (string, bool) {
	if raw == nil {
		return "", false
	}
	var list []string
	if json.Unmarshal(*raw, &list) == nil {
		return modelmap.NormalizeGroups(strings.Join(list, ",")), true
	}
	var one string
	if json.Unmarshal(*raw, &one) == nil {
		return modelmap.NormalizeGroups(one), true
	}
	return "", false
}

// apply copies the supplied fields onto m and validates the result.
func (s *ProviderService) applyMapping(m *data.ModelMapping, b mappingBody, isNew bool) string {
	if b.PublicModel != nil {
		m.PublicModel = strings.TrimSpace(*b.PublicModel)
	}
	if b.UpstreamModel != nil {
		m.UpstreamModel = strings.TrimSpace(*b.UpstreamModel)
	}
	if b.ProviderCode != nil {
		m.ProviderCode = strings.TrimSpace(*b.ProviderCode)
	}
	if g, ok := groupString(b.GroupCodes); ok {
		m.GroupCodes = g
	}
	if b.Enabled != nil {
		m.Enabled = *b.Enabled
	}
	if b.Description != nil {
		m.Description = strings.TrimSpace(*b.Description)
		if len(m.Description) > 255 {
			m.Description = m.Description[:255]
		}
	}
	if len(m.GroupCodes) > 255 {
		return "groupCodes too long"
	}
	if err := modelmap.ValidateNames(m.PublicModel, m.UpstreamModel); err != nil {
		return err.Error()
	}
	if m.ProviderCode != "" {
		var n int64
		s.DB.Model(&data.Provider{}).Where("provider_code = ? AND deleted = ?", m.ProviderCode, false).Count(&n)
		if n == 0 {
			return "unknown providerCode: " + m.ProviderCode
		}
	}
	q := s.DB.Model(&data.ModelMapping{}).Where("public_model = ? AND provider_code = ?", m.PublicModel, m.ProviderCode)
	if !isNew {
		q = q.Where("id <> ?", m.ID)
	}
	var dup int64
	q.Count(&dup)
	if dup > 0 {
		return "duplicate mapping for publicModel " + m.PublicModel + " (same provider scope)"
	}
	return ""
}

func (s *ProviderService) createMapping(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var b mappingBody
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	now := time.Now()
	m := data.ModelMapping{Enabled: true, CreatedAt: now, UpdatedAt: now}
	if msg := s.applyMapping(&m, b, true); msg != "" {
		code := bizerr.ParamError
		if strings.HasPrefix(msg, "duplicate") {
			code = bizerr.Conflict
		}
		response.WriteFail(w, 200, code, msg)
		return
	}
	enabled := m.Enabled
	if err := s.DB.Create(&m).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, "cannot create mapping (duplicate?)")
		return
	}
	if !enabled { // GORM would apply the column default (true) to a zero value
		s.DB.Model(&data.ModelMapping{}).Where("id = ?", m.ID).UpdateColumn("enabled", false)
		m.Enabled = false
	}
	response.WriteOK(w, mappingDTO(m))
}

func (s *ProviderService) updateMapping(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var m data.ModelMapping
	if err := s.DB.First(&m, r.PathValue("id")).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Mapping not found")
		return
	}
	var b mappingBody
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	if msg := s.applyMapping(&m, b, false); msg != "" {
		code := bizerr.ParamError
		if strings.HasPrefix(msg, "duplicate") {
			code = bizerr.Conflict
		}
		response.WriteFail(w, 200, code, msg)
		return
	}
	m.UpdatedAt = time.Now()
	if err := s.DB.Save(&m).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, "cannot update mapping (duplicate?)")
		return
	}
	response.WriteOK(w, mappingDTO(m))
}

func (s *ProviderService) deleteMapping(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	res := s.DB.Delete(&data.ModelMapping{}, r.PathValue("id"))
	if res.RowsAffected == 0 {
		response.WriteFail(w, 200, bizerr.NotFound, "Mapping not found")
		return
	}
	response.WriteOK(w, nil)
}
