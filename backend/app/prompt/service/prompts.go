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

type PromptService struct{ DB *gorm.DB }

func (s *PromptService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/prompts", mw.UserOnly(s.list))
	mux.HandleFunc("POST /api/v1/prompts", mw.AdminOnly(s.DB, s.create))
	mux.HandleFunc("GET /api/v1/prompts/{id}", mw.UserOnly(s.get))
	mux.HandleFunc("PUT /api/v1/prompts/{id}", mw.AdminOnly(s.DB, s.update))
	mux.HandleFunc("DELETE /api/v1/prompts/{id}", mw.AdminOnly(s.DB, s.delete))
	mux.HandleFunc("POST /api/v1/prompts/{id}/toggle", mw.AdminOnly(s.DB, s.toggle))
}

type promptReq struct {
	Name      string          `json:"name"`
	Body      string          `json:"body"`
	Variables json.RawMessage `json:"variables"`
	ToolScope string          `json:"toolScope"`
	Enabled   *bool           `json:"enabled"`
}

func (s *PromptService) list(w http.ResponseWriter, r *http.Request) {
	var rows []data.Prompt
	s.DB.Order("id asc").Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		out = append(out, promptDTO(row))
	}
	response.WriteOK(w, out)
}

func (s *PromptService) get(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.Prompt
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Prompt not found")
		return
	}
	response.WriteOK(w, promptDTO(row))
}

func (s *PromptService) create(w http.ResponseWriter, r *http.Request) {
	var req promptReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "name required")
		return
	}
	scope := req.ToolScope
	if scope == "" {
		scope = "all"
	}
	now := time.Now()
	row := data.Prompt{
		Name: strings.TrimSpace(req.Name), Body: req.Body,
		VariablesJSON: rawOrArray(req.Variables), ToolScope: scope,
		Enabled: req.Enabled == nil || *req.Enabled, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.DB.Create(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, err.Error())
		return
	}
	response.WriteOK(w, promptDTO(row))
}

func (s *PromptService) update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.Prompt
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Prompt not found")
		return
	}
	var req promptReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	if strings.TrimSpace(req.Name) != "" {
		row.Name = strings.TrimSpace(req.Name)
	}
	if req.Body != "" {
		row.Body = req.Body
	}
	if req.Variables != nil {
		row.VariablesJSON = rawOrArray(req.Variables)
	}
	if req.ToolScope != "" {
		row.ToolScope = req.ToolScope
	}
	if req.Enabled != nil {
		row.Enabled = *req.Enabled
	}
	row.UpdatedAt = time.Now()
	_ = s.DB.Save(&row).Error
	response.WriteOK(w, promptDTO(row))
}

func (s *PromptService) delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = s.DB.Delete(&data.Prompt{}, id).Error
	response.WriteOK(w, map[string]bool{"deleted": true})
}

func (s *PromptService) toggle(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.Prompt
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Prompt not found")
		return
	}
	row.Enabled = !row.Enabled
	row.UpdatedAt = time.Now()
	_ = s.DB.Save(&row).Error
	response.WriteOK(w, promptDTO(row))
}

func promptDTO(row data.Prompt) map[string]interface{} {
	return map[string]interface{}{
		"id": row.ID, "name": row.Name, "body": row.Body,
		"variables": parseArr(row.VariablesJSON), "toolScope": row.ToolScope,
		"enabled": row.Enabled, "createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt,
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
