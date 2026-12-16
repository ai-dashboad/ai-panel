package service

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *SubscriptionService) registerPlanRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/subscription-plans", s.listPlans)
	mux.HandleFunc("POST /api/v1/admin/subscription-plans", s.createPlan)
	mux.HandleFunc("PUT /api/v1/admin/subscription-plans/{id}", s.updatePlan)
	mux.HandleFunc("DELETE /api/v1/admin/subscription-plans/{id}", s.deletePlan)
}

func (s *SubscriptionService) listPlans(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireUser(w, r); !ok {
		return
	}
	q := s.DB.Model(&data.SubscriptionPlan{}).Order("id asc")
	if !mw.IsAdmin(r.Context()) {
		q = q.Where("enabled = ?", true)
	}
	var rows []data.SubscriptionPlan
	q.Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		out = append(out, planDTO(row))
	}
	response.WriteOK(w, out)
}

type planReq struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Service     string  `json:"service"`
	CreditUSD   float64 `json:"creditUsd"`
	Description string  `json:"description"`
	Enabled     *bool   `json:"enabled"`
}

func (s *SubscriptionService) createPlan(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var req planReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	code := strings.ToLower(strings.TrimSpace(req.Code))
	name := strings.TrimSpace(req.Name)
	if code == "" || name == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "code and name required")
		return
	}
	svc := strings.ToLower(strings.TrimSpace(req.Service))
	if svc == "" {
		svc = "any"
	}
	now := time.Now()
	row := data.SubscriptionPlan{
		Code: code, Name: name, Service: svc, CreditUSD: req.CreditUSD,
		Description: strings.TrimSpace(req.Description), Enabled: true,
		CreatedAt: now, UpdatedAt: now,
	}
	if req.Enabled != nil {
		row.Enabled = *req.Enabled
	}
	if err := s.DB.Create(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, err.Error())
		return
	}
	response.WriteOK(w, planDTO(row))
}

func (s *SubscriptionService) updatePlan(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.SubscriptionPlan
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "plan not found")
		return
	}
	var req planReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	if n := strings.TrimSpace(req.Name); n != "" {
		row.Name = n
	}
	if req.Service != "" {
		row.Service = strings.ToLower(strings.TrimSpace(req.Service))
	}
	row.CreditUSD = req.CreditUSD
	row.Description = strings.TrimSpace(req.Description)
	if req.Enabled != nil {
		row.Enabled = *req.Enabled
	}
	row.UpdatedAt = time.Now()
	_ = s.DB.Save(&row).Error
	response.WriteOK(w, planDTO(row))
}

func (s *SubscriptionService) deletePlan(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = s.DB.Delete(&data.SubscriptionPlan{}, id).Error
	response.WriteOK(w, map[string]bool{"deleted": true})
}

func planDTO(row data.SubscriptionPlan) map[string]interface{} {
	return map[string]interface{}{
		"id": row.ID, "code": row.Code, "name": row.Name, "service": row.Service,
		"creditUsd": row.CreditUSD, "description": row.Description, "enabled": row.Enabled,
		"createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt,
	}
}

func creditSubscription(tx *gorm.DB, userID int64, credit float64, note string) error {
	if credit <= 0 {
		return nil
	}
	now := time.Now()
	var pool data.PoolAccount
	if err := tx.First(&pool, 1).Error; err != nil {
		pool = data.PoolAccount{ID: 1, UpdatedAt: now}
		if err := tx.Create(&pool).Error; err != nil {
			return err
		}
	}
	var acc data.BillingAccount
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).First(&acc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		acc = data.BillingAccount{UserID: userID, Currency: "USD", BillingRate: 1, UpdatedAt: now}
		err = tx.Create(&acc).Error
	}
	if err != nil {
		return err
	}
	acc.Balance += credit
	acc.TotalGranted += credit
	acc.UpdatedAt = now
	if err := tx.Save(&acc).Error; err != nil {
		return err
	}
	if err := tx.Model(&data.PoolAccount{}).Where("id = ?", 1).Updates(map[string]interface{}{
		"total_budget": gorm.Expr("total_budget + ?", credit),
		"allocated":    gorm.Expr("allocated + ?", credit),
		"updated_at":   now,
	}).Error; err != nil {
		return err
	}
	return tx.Create(&data.QuotaLedger{
		UserID: userID, Kind: "subscription_approve", Amount: credit,
		BalanceAfter: acc.Balance, Note: note, CreatedAt: now,
	}).Error
}
