package service

import (
	"encoding/json"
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

type SkillService struct{ DB *gorm.DB }

func (s *SkillService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/skills", mw.UserOnly(s.list))
	mux.HandleFunc("POST /api/v1/skills", mw.AdminOnly(s.DB, s.create))
	mux.HandleFunc("GET /api/v1/skills/{id}", mw.UserOnly(s.get))
	mux.HandleFunc("PUT /api/v1/skills/{id}", mw.AdminOnly(s.DB, s.update))
	mux.HandleFunc("DELETE /api/v1/skills/{id}", mw.AdminOnly(s.DB, s.delete))
	mux.HandleFunc("POST /api/v1/skills/{id}/toggle", mw.AdminOnly(s.DB, s.toggle))
}

type skillReq struct {
	Name    string          `json:"name"`
	Content string          `json:"content"`
	Tags    json.RawMessage `json:"tags"`
	Enabled *bool           `json:"enabled"`
}

func (s *SkillService) list(w http.ResponseWriter, r *http.Request) {
	var rows []data.Skill
	s.DB.Order("id asc").Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		out = append(out, skillDTO(row))
	}
	response.WriteOK(w, out)
}

func (s *SkillService) get(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.Skill
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Skill not found")
		return
	}
	response.WriteOK(w, skillDTO(row))
}

func (s *SkillService) create(w http.ResponseWriter, r *http.Request) {
	var req skillReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "name required")
		return
	}
	now := time.Now()
	row := data.Skill{
		Name: strings.TrimSpace(req.Name), Content: req.Content,
		TagsJSON: rawOrArray(req.Tags), Enabled: req.Enabled == nil || *req.Enabled,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.DB.Create(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, err.Error())
		return
	}
	response.WriteOK(w, skillDTO(row))
}

func (s *SkillService) update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.Skill
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Skill not found")
		return
	}
	var req skillReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	if strings.TrimSpace(req.Name) != "" {
		row.Name = strings.TrimSpace(req.Name)
	}
	if req.Content != "" {
		row.Content = req.Content
	}
	if req.Tags != nil {
		row.TagsJSON = rawOrArray(req.Tags)
	}
	if req.Enabled != nil {
		row.Enabled = *req.Enabled
	}
	row.UpdatedAt = time.Now()
	_ = s.DB.Save(&row).Error
	response.WriteOK(w, skillDTO(row))
}

func (s *SkillService) delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = s.DB.Delete(&data.Skill{}, id).Error
	response.WriteOK(w, map[string]bool{"deleted": true})
}

func (s *SkillService) toggle(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.Skill
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Skill not found")
		return
	}
	row.Enabled = !row.Enabled
	row.UpdatedAt = time.Now()
	_ = s.DB.Save(&row).Error
	response.WriteOK(w, skillDTO(row))
}

func skillDTO(row data.Skill) map[string]interface{} {
	return map[string]interface{}{
		"id": row.ID, "name": row.Name, "content": row.Content,
		"tags": parseArr(row.TagsJSON), "enabled": row.Enabled,
		"createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt,
	}
}

func rawOrArray(v json.RawMessage) string {
	if len(v) == 0 {
		return "[]"
	}
	return string(v)
}

func parseArr(s string) interface{} {
	if s == "" {
		return []interface{}{}
	}
	var v interface{}
	if json.Unmarshal([]byte(s), &v) != nil {
		return []interface{}{}
	}
	return v
}
