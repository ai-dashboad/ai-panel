package service

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

func (s *AdminService) registerInviteRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/invites", s.listInvites)
	mux.HandleFunc("POST /api/v1/admin/invites", s.createInvite)
	mux.HandleFunc("DELETE /api/v1/admin/invites/{id}", s.deleteInvite)
}

func (s *AdminService) listInvites(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var rows []data.InviteCode
	s.DB.Order("id desc").Limit(200).Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		out = append(out, inviteDTO(row))
	}
	response.WriteOK(w, out)
}

type createInviteReq struct {
	Code      string `json:"code"`
	Note      string `json:"note"`
	MaxUses   int    `json:"maxUses"`
	ExpiresIn int    `json:"expiresInHours"` // 0 = no expiry
}

func (s *AdminService) createInvite(w http.ResponseWriter, r *http.Request) {
	adminID, ok := mw.RequireAdmin(s.DB, w, r)
	if !ok {
		return
	}
	var req createInviteReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		b := make([]byte, 12)
		if _, err := rand.Read(b); err != nil {
			response.WriteFail(w, 200, bizerr.InternalError, "could not generate code")
			return
		}
		code = hex.EncodeToString(b)
	}
	if len(code) < 6 || len(code) > 64 {
		response.WriteFail(w, 200, bizerr.ParamError, "code must be 6-64 characters")
		return
	}
	maxUses := req.MaxUses
	if maxUses < 0 {
		maxUses = 1
	}
	if maxUses == 0 {
		maxUses = 0 // unlimited
	}
	now := time.Now().UTC()
	row := data.InviteCode{
		Code: code, Note: strings.TrimSpace(req.Note), MaxUses: maxUses,
		CreatedBy: adminID, CreatedAt: now, UpdatedAt: now,
	}
	if req.ExpiresIn > 0 {
		exp := now.Add(time.Duration(req.ExpiresIn) * time.Hour)
		row.ExpiresAt = &exp
	}
	if err := s.DB.Create(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, "code already exists")
		return
	}
	response.WriteOK(w, inviteDTO(row))
}

func (s *AdminService) deleteInvite(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = s.DB.Delete(&data.InviteCode{}, id).Error
	response.WriteOK(w, map[string]bool{"deleted": true})
}

func inviteDTO(row data.InviteCode) map[string]interface{} {
	var exp interface{}
	if row.ExpiresAt != nil {
		exp = row.ExpiresAt.UTC().Format(time.RFC3339)
	}
	return map[string]interface{}{
		"id": row.ID, "code": row.Code, "note": row.Note,
		"maxUses": row.MaxUses, "usedCount": row.UsedCount,
		"expiresAt": exp, "createdBy": row.CreatedBy,
		"createdAt": row.CreatedAt.UTC().Format(time.RFC3339),
	}
}
