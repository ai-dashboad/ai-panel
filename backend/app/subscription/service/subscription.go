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

type SubscriptionService struct{ DB *gorm.DB }

func (s *SubscriptionService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/subscription-requests/whoami", s.whoami)
	mux.HandleFunc("GET /api/v1/subscription-requests/mine", s.listMine)
	mux.HandleFunc("GET /api/v1/subscription-requests", s.listAll)
	mux.HandleFunc("POST /api/v1/subscription-requests", s.create)
	mux.HandleFunc("DELETE /api/v1/subscription-requests/{id}", s.cancel)
	mux.HandleFunc("PUT /api/v1/subscription-requests/{id}/review", s.review)
}

func (s *SubscriptionService) whoami(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	var u data.User
	_ = s.DB.First(&u, uid).Error
	response.WriteOK(w, map[string]interface{}{
		"userId":   uid,
		"username": u.Username,
		"isAdmin":  mw.IsAdmin(r.Context()) || u.Role == "admin",
	})
}

func (s *SubscriptionService) listMine(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	var rows []data.SubscriptionRequest
	s.DB.Where("user_id = ?", uid).Order("id desc").Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		out = append(out, dto(row))
	}
	response.WriteOK(w, out)
}

func (s *SubscriptionService) listAll(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	q := s.DB.Model(&data.SubscriptionRequest{}).Order("id desc")
	if st := strings.TrimSpace(r.URL.Query().Get("status")); st != "" {
		q = q.Where("status = ?", st)
	}
	var rows []data.SubscriptionRequest
	q.Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		out = append(out, dto(row))
	}
	response.WriteOK(w, out)
}

type createReq struct {
	Email   string `json:"email"`
	Service string `json:"service"`
	Note    string `json:"note"`
}

func (s *SubscriptionService) create(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	var req createReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	email := strings.TrimSpace(req.Email)
	service := strings.ToLower(strings.TrimSpace(req.Service))
	if email == "" || service == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "email and service required")
		return
	}
	switch service {
	case "claude", "chatgpt", "other":
	default:
		response.WriteFail(w, 200, bizerr.ParamError, "service must be claude|chatgpt|other")
		return
	}
	var u data.User
	_ = s.DB.First(&u, uid).Error
	now := time.Now()
	row := data.SubscriptionRequest{
		UserID: uid, Username: u.Username, Email: email, Service: service,
		Note: strings.TrimSpace(req.Note), Status: "pending",
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.DB.Create(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, err.Error())
		return
	}
	response.WriteOK(w, dto(row))
}

func (s *SubscriptionService) cancel(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.SubscriptionRequest
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Request not found")
		return
	}
	if row.UserID != uid && !mw.IsAdmin(r.Context()) {
		if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
			return
		}
	}
	if row.Status != "pending" {
		response.WriteFail(w, 200, bizerr.ParamError, "only pending can be cancelled")
		return
	}
	row.Status = "cancelled"
	row.UpdatedAt = time.Now()
	_ = s.DB.Save(&row).Error
	response.WriteOK(w, dto(row))
}

type reviewReq struct {
	Status    string `json:"status"`
	AdminNote string `json:"adminNote"`
}

func (s *SubscriptionService) review(w http.ResponseWriter, r *http.Request) {
	adminID, ok := mw.RequireAdmin(s.DB, w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.SubscriptionRequest
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "Request not found")
		return
	}
	var req reviewReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	st := strings.ToLower(strings.TrimSpace(req.Status))
	if st != "approved" && st != "rejected" {
		response.WriteFail(w, 200, bizerr.ParamError, "status must be approved|rejected")
		return
	}
	if row.Status != "pending" {
		response.WriteFail(w, 200, bizerr.ParamError, "only pending can be reviewed")
		return
	}
	now := time.Now()
	row.Status = st
	row.AdminNote = strings.TrimSpace(req.AdminNote)
	row.ReviewedBy = &adminID
	row.ReviewedAt = &now
	row.UpdatedAt = now
	_ = s.DB.Save(&row).Error
	response.WriteOK(w, dto(row))
}

func dto(row data.SubscriptionRequest) map[string]interface{} {
	var username interface{} = row.Username
	if row.Username == "" {
		username = nil
	}
	var note interface{} = row.Note
	if row.Note == "" {
		note = nil
	}
	var adminNote interface{} = row.AdminNote
	if row.AdminNote == "" {
		adminNote = nil
	}
	return map[string]interface{}{
		"id": row.ID, "userId": row.UserID, "username": username,
		"email": row.Email, "service": row.Service, "note": note,
		"status": row.Status, "adminNote": adminNote,
		"reviewedBy": row.ReviewedBy, "reviewedAt": row.ReviewedAt,
		"createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt,
	}
}
