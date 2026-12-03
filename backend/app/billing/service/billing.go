package service

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

type BillingService struct{ DB *gorm.DB }

func (s *BillingService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/billing/usage", s.recordUsage)
	mux.HandleFunc("GET /api/v1/billing/usage/summary", s.summary)
	mux.HandleFunc("GET /api/v1/billing/records", s.records)
	mux.HandleFunc("GET /api/v1/billing/balance", s.balance)
	mux.HandleFunc("POST /api/v1/billing/credits", s.credits)
}

type usageReq struct {
	UserID       int64   `json:"userId"`
	APIKeyID     string  `json:"apiKeyId"`
	ModelID      string  `json:"modelId"`
	InputTokens  int64   `json:"inputTokens"`
	OutputTokens int64   `json:"outputTokens"`
	Cost         float64 `json:"cost"`
	RequestID    string  `json:"requestId"`
}

func (s *BillingService) recordUsage(w http.ResponseWriter, r *http.Request) {
	var req usageReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.UserID == 0 {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid usage payload")
		return
	}
	rec := data.BillingRecord{
		UserID: req.UserID, APIKeyID: req.APIKeyID, ModelID: req.ModelID,
		InputTokens: req.InputTokens, OutputTokens: req.OutputTokens, Cost: req.Cost,
		RequestID: req.RequestID, CreatedAt: time.Now(),
	}
	if err := s.DB.Create(&rec).Error; err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	s.ensureAccount(req.UserID)
	s.DB.Model(&data.BillingAccount{}).Where("user_id = ?", req.UserID).
		UpdateColumn("balance", gorm.Expr("balance - ?", req.Cost))
	response.WriteOK(w, nil)
}

func (s *BillingService) summary(w http.ResponseWriter, r *http.Request) {
	uid, _ := strconv.ParseInt(r.URL.Query().Get("userId"), 10, 64)
	if uid == 0 {
		response.WriteFail(w, 200, bizerr.ParamError, "userId required")
		return
	}
	start := r.URL.Query().Get("startDate")
	end := r.URL.Query().Get("endDate")
	q := s.DB.Model(&data.BillingRecord{}).Where("user_id = ?", uid)
	if start != "" {
		q = q.Where("created_at >= ?", start)
	}
	if end != "" {
		q = q.Where("created_at <= ?", end+" 23:59:59")
	}
	var totalReq int64
	var input, output int64
	var cost float64
	q.Count(&totalReq)
	q.Select("COALESCE(SUM(input_tokens),0), COALESCE(SUM(output_tokens),0), COALESCE(SUM(cost),0)").
		Row().Scan(&input, &output, &cost)
	response.WriteOK(w, map[string]interface{}{
		"userId": uid, "totalRequests": totalReq,
		"totalInputTokens": input, "totalOutputTokens": output,
		"totalTokens": input + output, "totalCost": cost,
	})
}

func (s *BillingService) records(w http.ResponseWriter, r *http.Request) {
	uid, _ := strconv.ParseInt(r.URL.Query().Get("userId"), 10, 64)
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	var total int64
	q := s.DB.Model(&data.BillingRecord{}).Where("user_id = ?", uid)
	q.Count(&total)
	var rows []data.BillingRecord
	q.Order("created_at desc").Limit(size).Offset((page - 1) * size).Find(&rows)
	list := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		list = append(list, map[string]interface{}{
			"id": row.ID, "userId": row.UserID, "apiKeyId": row.APIKeyID, "modelId": row.ModelID,
			"inputTokens": row.InputTokens, "outputTokens": row.OutputTokens, "cost": row.Cost,
			"requestId": row.RequestID, "createdAt": row.CreatedAt,
		})
	}
	response.WriteOK(w, map[string]interface{}{
		"pageNum": page, "pageSize": size, "total": total, "list": list,
	})
}

func (s *BillingService) balance(w http.ResponseWriter, r *http.Request) {
	uid, _ := strconv.ParseInt(r.URL.Query().Get("userId"), 10, 64)
	acc := s.ensureAccount(uid)
	response.WriteOK(w, acc.Balance)
}

func (s *BillingService) credits(w http.ResponseWriter, r *http.Request) {
	uid, _ := strconv.ParseInt(r.URL.Query().Get("userId"), 10, 64)
	amount, _ := strconv.ParseFloat(r.URL.Query().Get("amount"), 64)
	if uid == 0 || amount == 0 {
		response.WriteFail(w, 200, bizerr.ParamError, "userId and amount required")
		return
	}
	s.ensureAccount(uid)
	s.DB.Model(&data.BillingAccount{}).Where("user_id = ?", uid).
		UpdateColumn("balance", gorm.Expr("balance + ?", amount))
	response.WriteOK(w, nil)
}

func (s *BillingService) ensureAccount(uid int64) data.BillingAccount {
	var acc data.BillingAccount
	if err := s.DB.Where("user_id = ?", uid).First(&acc).Error; err != nil {
		acc = data.BillingAccount{UserID: uid, Balance: 0, Currency: "USD", UpdatedAt: time.Now()}
		s.DB.Create(&acc)
	}
	return acc
}
