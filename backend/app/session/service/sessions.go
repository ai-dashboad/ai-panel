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

type SessionService struct{ DB *gorm.DB }

func (s *SessionService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/sessions", mw.AdminOnly(s.DB, s.list))
	mux.HandleFunc("POST /api/v1/sessions", mw.AdminOnly(s.DB, s.create))
	mux.HandleFunc("POST /api/v1/sessions/import", mw.AdminOnly(s.DB, s.importJSON))
	mux.HandleFunc("GET /api/v1/sessions/{id}", mw.AdminOnly(s.DB, s.get))
	mux.HandleFunc("DELETE /api/v1/sessions/{id}", mw.AdminOnly(s.DB, s.delete))
	mux.HandleFunc("POST /api/v1/sessions/from-logs", mw.AdminOnly(s.DB, s.fromLogs))
}

type turnReq struct {
	Role    string          `json:"role"`
	Content string          `json:"content"`
	Tools   json.RawMessage `json:"tools"`
}

type sessionReq struct {
	Title   string    `json:"title"`
	ModelID string    `json:"modelId"`
	Source  string    `json:"source"`
	Turns   []turnReq `json:"turns"`
}

func (s *SessionService) list(w http.ResponseWriter, r *http.Request) {
	var rows []data.Session
	s.DB.Order("id desc").Limit(100).Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		var turns int64
		s.DB.Model(&data.SessionTurn{}).Where("session_id = ?", row.ID).Count(&turns)
		out = append(out, map[string]interface{}{
			"id": row.ID, "title": row.Title, "source": row.Source,
			"modelId": row.ModelID, "turnCount": turns,
			"createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt,
		})
	}
	response.WriteOK(w, out)
}

func (s *SessionService) get(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.Session
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Session not found")
		return
	}
	var turns []data.SessionTurn
	s.DB.Where("session_id = ?", id).Order("seq asc, id asc").Find(&turns)
	turnDTOs := make([]map[string]interface{}, 0, len(turns))
	for _, t := range turns {
		turnDTOs = append(turnDTOs, map[string]interface{}{
			"id": t.ID, "role": t.Role, "content": t.Content,
			"tools": parseJSON(t.ToolsJSON), "seq": t.Seq, "createdAt": t.CreatedAt,
		})
	}
	response.WriteOK(w, map[string]interface{}{
		"id": row.ID, "title": row.Title, "source": row.Source,
		"modelId": row.ModelID, "meta": parseJSON(row.MetaJSON),
		"turns": turnDTOs, "createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt,
	})
}

func (s *SessionService) create(w http.ResponseWriter, r *http.Request) {
	var req sessionReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Title) == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "title required")
		return
	}
	source := req.Source
	if source == "" {
		source = "manual"
	}
	now := time.Now()
	row := data.Session{
		Title: strings.TrimSpace(req.Title), Source: source, ModelID: req.ModelID,
		MetaJSON: "{}", CreatedAt: now, UpdatedAt: now,
	}
	if err := s.DB.Create(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	for i, t := range req.Turns {
		role := t.Role
		if role == "" {
			role = "user"
		}
		_ = s.DB.Create(&data.SessionTurn{
			SessionID: row.ID, Role: role, Content: t.Content,
			ToolsJSON: rawOrEmpty(t.Tools), Seq: i + 1, CreatedAt: now,
		}).Error
	}
	r2 := *r
	r2.SetPathValue("id", strconv.FormatInt(row.ID, 10))
	s.get(w, &r2)
}

func (s *SessionService) importJSON(w http.ResponseWriter, r *http.Request) {
	var req sessionReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid JSON")
		return
	}
	if strings.TrimSpace(req.Title) == "" {
		req.Title = "Imported session"
	}
	now := time.Now()
	row := data.Session{
		Title: strings.TrimSpace(req.Title), Source: "import", ModelID: req.ModelID,
		MetaJSON: "{}", CreatedAt: now, UpdatedAt: now,
	}
	if err := s.DB.Create(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	for i, t := range req.Turns {
		role := t.Role
		if role == "" {
			role = "user"
		}
		_ = s.DB.Create(&data.SessionTurn{
			SessionID: row.ID, Role: role, Content: t.Content,
			ToolsJSON: rawOrEmpty(t.Tools), Seq: i + 1, CreatedAt: now,
		}).Error
	}
	response.WriteOK(w, map[string]interface{}{"id": row.ID, "title": row.Title, "source": row.Source})
}

func (s *SessionService) delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = s.DB.Where("session_id = ?", id).Delete(&data.SessionTurn{}).Error
	_ = s.DB.Delete(&data.Session{}, id).Error
	response.WriteOK(w, map[string]bool{"deleted": true})
}

func (s *SessionService) fromLogs(w http.ResponseWriter, r *http.Request) {
	var logs []data.RequestLog
	s.DB.Order("id desc").Limit(20).Find(&logs)
	if len(logs) == 0 {
		response.WriteFail(w, 200, bizerr.NotFound, "No request logs yet")
		return
	}
	now := time.Now()
	row := data.Session{
		Title: "From request logs", Source: "request_log", ModelID: logs[0].ModelID,
		MetaJSON: "{}", CreatedAt: now, UpdatedAt: now,
	}
	_ = s.DB.Create(&row).Error
	for i, log := range logs {
		content := "Request " + log.RequestID + " model=" + log.ModelID + " provider=" + log.ProviderCode + " mode=" + log.Mode
		if log.ErrorMessage != "" {
			content += " error=" + log.ErrorMessage
		}
		_ = s.DB.Create(&data.SessionTurn{
			SessionID: row.ID, Role: "system", Content: content, Seq: i + 1, CreatedAt: log.CreatedAt,
		}).Error
	}
	response.WriteOK(w, map[string]interface{}{"id": row.ID, "title": row.Title, "turnCount": len(logs)})
}

func rawOrEmpty(v json.RawMessage) string {
	if len(v) == 0 {
		return "[]"
	}
	return string(v)
}

func parseJSON(s string) interface{} {
	if s == "" {
		return map[string]interface{}{}
	}
	var v interface{}
	if json.Unmarshal([]byte(s), &v) != nil {
		return s
	}
	return v
}
