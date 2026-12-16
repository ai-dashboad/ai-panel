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

type MCPService struct{ DB *gorm.DB }

func (s *MCPService) RegisterRoutes(mux *http.ServeMux) {
	// List is available to signed-in users so Connect can export enabled MCP servers into client configs.
	mux.HandleFunc("GET /api/v1/mcp", mw.UserOnly(s.list))
	mux.HandleFunc("POST /api/v1/mcp", mw.AdminOnly(s.DB, s.create))
	mux.HandleFunc("GET /api/v1/mcp/{id}", mw.AdminOnly(s.DB, s.get))
	mux.HandleFunc("PUT /api/v1/mcp/{id}", mw.AdminOnly(s.DB, s.update))
	mux.HandleFunc("DELETE /api/v1/mcp/{id}", mw.AdminOnly(s.DB, s.delete))
	mux.HandleFunc("POST /api/v1/mcp/{id}/toggle", mw.AdminOnly(s.DB, s.toggle))
}

type mcpReq struct {
	Name        string          `json:"name"`
	Transport   string          `json:"transport"`
	Command     string          `json:"command"`
	Args        json.RawMessage `json:"args"`
	URL         string          `json:"url"`
	Env         json.RawMessage `json:"env"`
	Description string          `json:"description"`
	Enabled     *bool           `json:"enabled"`
}

func (s *MCPService) list(w http.ResponseWriter, r *http.Request) {
	q := s.DB.Model(&data.MCPServer{}).Order("id asc")
	if !mw.IsAdmin(r.Context()) {
		q = q.Where("enabled = ?", true)
	}
	var rows []data.MCPServer
	q.Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		out = append(out, mcpDTO(row))
	}
	response.WriteOK(w, out)
}

func (s *MCPService) get(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.MCPServer
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "MCP server not found")
		return
	}
	response.WriteOK(w, mcpDTO(row))
}

func (s *MCPService) create(w http.ResponseWriter, r *http.Request) {
	var req mcpReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "name required")
		return
	}
	transport := strings.ToLower(strings.TrimSpace(req.Transport))
	if transport == "" {
		transport = "stdio"
	}
	now := time.Now()
	row := data.MCPServer{
		Name: strings.TrimSpace(req.Name), Transport: transport,
		Command: req.Command, ArgsJSON: rawOrEmpty(req.Args), URL: req.URL,
		EnvJSON: rawOrEmpty(req.Env), Description: req.Description,
		Enabled: req.Enabled == nil || *req.Enabled, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.DB.Create(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, "create failed: "+err.Error())
		return
	}
	response.WriteOK(w, mcpDTO(row))
}

func (s *MCPService) update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.MCPServer
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "MCP server not found")
		return
	}
	var req mcpReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	if strings.TrimSpace(req.Name) != "" {
		row.Name = strings.TrimSpace(req.Name)
	}
	if req.Transport != "" {
		row.Transport = strings.ToLower(req.Transport)
	}
	row.Command = req.Command
	row.URL = req.URL
	row.Description = req.Description
	if req.Args != nil {
		row.ArgsJSON = rawOrEmpty(req.Args)
	}
	if req.Env != nil {
		row.EnvJSON = rawOrEmpty(req.Env)
	}
	if req.Enabled != nil {
		row.Enabled = *req.Enabled
	}
	row.UpdatedAt = time.Now()
	_ = s.DB.Save(&row).Error
	response.WriteOK(w, mcpDTO(row))
}

func (s *MCPService) delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := s.DB.Delete(&data.MCPServer{}, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	response.WriteOK(w, map[string]bool{"deleted": true})
}

func (s *MCPService) toggle(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.MCPServer
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "MCP server not found")
		return
	}
	row.Enabled = !row.Enabled
	row.UpdatedAt = time.Now()
	_ = s.DB.Save(&row).Error
	response.WriteOK(w, mcpDTO(row))
}

func mcpDTO(row data.MCPServer) map[string]interface{} {
	return map[string]interface{}{
		"id": row.ID, "name": row.Name, "transport": row.Transport,
		"command": row.Command, "args": parseJSON(row.ArgsJSON), "url": row.URL,
		"env": parseJSON(row.EnvJSON), "description": row.Description,
		"enabled": row.Enabled, "createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt,
	}
}

func rawOrEmpty(v json.RawMessage) string {
	if len(v) == 0 {
		return "[]"
	}
	return string(v)
}

func parseJSON(s string) interface{} {
	if s == "" {
		return []interface{}{}
	}
	var v interface{}
	if json.Unmarshal([]byte(s), &v) != nil {
		return s
	}
	return v
}
