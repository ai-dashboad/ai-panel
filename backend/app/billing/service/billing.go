package service

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type BillingService struct{ DB *gorm.DB }

func (s *BillingService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/billing/me", s.me)
	mux.HandleFunc("GET /api/v1/billing/usage/summary", s.summary)
	mux.HandleFunc("GET /api/v1/billing/usage/daily", s.daily)
	mux.HandleFunc("GET /api/v1/billing/records", s.records)
	mux.HandleFunc("GET /api/v1/billing/balance", s.balance)
	// legacy internal hooks
	mux.HandleFunc("POST /api/v1/billing/usage", mw.AdminOnly(s.DB, s.recordUsage))
	mux.HandleFunc("POST /api/v1/billing/credits", s.creditsLegacy)
}

func (s *BillingService) me(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Unauthorized")
		return
	}
	acc := s.ensureAccount(uid)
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

	spent := acc.TotalSpent
	if cost > spent {
		spent = cost
	}
	_, held, available := HoldTotals(s.DB, uid)
	payload := map[string]interface{}{
		"held": held, "availableBalance": available,
		"balance": acc.Balance, "totalGranted": acc.TotalGranted, "totalSpent": spent,
		"currency": acc.Currency, "billingRate": NormalizeBillingRate(acc.BillingRate),
		"summary": map[string]interface{}{
			"totalRequests": totalReq, "totalInputTokens": input, "totalOutputTokens": output,
			"totalTokens": input + output, "totalCost": cost,
		},
	}
	// Employees never see pool; admins may optionally peek remaining pool.
	if mw.IsAdmin(r.Context()) || mw.Role(r.Context()) == "admin" {
		var pool data.PoolAccount
		if s.DB.First(&pool, 1).Error == nil {
			payload["pool"] = map[string]interface{}{
				"totalBudget": pool.TotalBudget, "allocated": pool.Allocated,
				"consumed": pool.Consumed, "remaining": pool.TotalBudget - pool.Allocated,
			}
		}
	}
	response.WriteOK(w, payload)
}

func (s *BillingService) summary(w http.ResponseWriter, r *http.Request) {
	uid, ok := resolveScopedUser(w, r, s.DB)
	if !ok {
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
	uid, ok := resolveScopedUser(w, r, s.DB)
	if !ok {
		return
	}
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
			"providerCode": row.ProviderCode,
			"inputTokens":  row.InputTokens, "outputTokens": row.OutputTokens,
			"cost": row.Cost, "costBasis": row.CostBasis, "billingRate": row.BillingRate,
			"requestId": row.RequestID, "createdAt": row.CreatedAt,
		})
	}
	response.WriteOK(w, map[string]interface{}{
		"pageNum": page, "pageSize": size, "total": total, "list": list,
	})
}

func (s *BillingService) balance(w http.ResponseWriter, r *http.Request) {
	uid, ok := resolveScopedUser(w, r, s.DB)
	if !ok {
		return
	}
	acc := s.ensureAccount(uid)
	_, held, available := HoldTotals(s.DB, uid)
	response.WriteOK(w, map[string]interface{}{
		"held": held, "availableBalance": available,
		"balance": acc.Balance, "totalGranted": acc.TotalGranted, "totalSpent": acc.TotalSpent,
		"currency": acc.Currency, "billingRate": NormalizeBillingRate(acc.BillingRate),
	})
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
	if err := ChargeUsage(s.DB, req.UserID, req.APIKeyID, req.ModelID, "", req.InputTokens, req.OutputTokens, req.Cost, req.RequestID); err != nil {
		response.WriteFail(w, 200, bizerr.InsufficientQuota, err.Error())
		return
	}
	response.WriteOK(w, nil)
}

// creditsLegacy kept for compatibility; prefer admin allocate.
func (s *BillingService) creditsLegacy(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	uid, _ := strconv.ParseInt(r.URL.Query().Get("userId"), 10, 64)
	amount, _ := strconv.ParseFloat(r.URL.Query().Get("amount"), 64)
	if uid == 0 || amount == 0 {
		response.WriteFail(w, 200, bizerr.ParamError, "userId and amount required")
		return
	}
	response.WriteFail(w, 200, bizerr.ParamError, "use POST /api/v1/admin/quota/allocate instead")
}

func resolveScopedUser(w http.ResponseWriter, r *http.Request, db *gorm.DB) (int64, bool) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Unauthorized")
		return 0, false
	}
	qUID, _ := strconv.ParseInt(r.URL.Query().Get("userId"), 10, 64)
	if qUID > 0 && qUID != uid {
		if !mw.IsAdmin(r.Context()) {
			var role string
			_ = db.Table("t_user").Select("role").Where("id = ?", uid).Scan(&role).Error
			if role != "admin" {
				response.WriteFail(w, 200, bizerr.Forbidden, "cannot view other users")
				return 0, false
			}
		}
		return qUID, true
	}
	return uid, true
}

func (s *BillingService) ensureAccount(uid int64) data.BillingAccount {
	var acc data.BillingAccount
	if err := s.DB.Where("user_id = ?", uid).First(&acc).Error; err != nil {
		acc = data.BillingAccount{UserID: uid, Balance: 0, BillingRate: 1, Currency: "USD", UpdatedAt: time.Now()}
		_ = s.DB.Create(&acc).Error
	}
	return acc
}

// NormalizeBillingRate treats missing/invalid rates as 1×.
func NormalizeBillingRate(rate float64) float64 {
	if rate <= 0 {
		return 1
	}
	return rate
}

// UserBillingRate loads the employee's charge multiplier (default 1).
func UserBillingRate(db *gorm.DB, userID int64) float64 {
	if userID <= 0 || db == nil {
		return 1
	}
	var acc data.BillingAccount
	if err := db.Where("user_id = ?", userID).First(&acc).Error; err != nil {
		return 1
	}
	return NormalizeBillingRate(acc.BillingRate)
}

// ModelGroupMultiplier returns the primary model-group price multiplier (default 1).
func ModelGroupMultiplier(db *gorm.DB, modelID string) float64 {
	if db == nil || modelID == "" {
		return 1
	}
	type row struct {
		Mult float64
		Sort int
	}
	var rows []row
	db.Table("t_model_group_member m").
		Select("g.price_multiplier as mult, g.sort_order as sort").
		Joins("JOIN t_model_group g ON g.id = m.group_id AND g.deleted = ? AND g.enabled = ?", false, true).
		Where("m.model_id = ?", modelID).
		Order("g.sort_order asc").
		Limit(1).
		Scan(&rows)
	if len(rows) == 0 || rows[0].Mult <= 0 {
		return 1
	}
	return rows[0].Mult
}

// ChargeUsage deducts employee balance using:
//
//	charge = costBasis × groupMultiplier × userBillingRate
//
// `cost` is the raw model cost (EstimateCost*). Pool consumed tracks that cost basis;
// billing records store the marked-up charge shown to the employee.
func ChargeUsage(db *gorm.DB, userID int64, apiKeyID, modelID, provider string, inTok, outTok int64, cost float64, requestID string) error {
	if userID <= 0 {
		return nil
	}
	if cost < 0 {
		cost = 0
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var acc data.BillingAccount
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).First(&acc).Error; err != nil {
			acc = data.BillingAccount{UserID: userID, Currency: "USD", BillingRate: 1, UpdatedAt: time.Now()}
			if err := tx.Create(&acc).Error; err != nil {
				return err
			}
		}
		groupMult := ModelGroupMultiplier(tx, modelID)
		rate := NormalizeBillingRate(acc.BillingRate)
		charge := cost * groupMult * rate
		if acc.Balance+1e-9 < charge {
			return bizerr.New(bizerr.InsufficientQuota, "insufficient allocated quota")
		}
		acc.Balance -= charge
		acc.TotalSpent += charge
		acc.UpdatedAt = time.Now()
		if err := tx.Save(&acc).Error; err != nil {
			return err
		}
		var pool data.PoolAccount
		if tx.First(&pool, 1).Error == nil {
			pool.Consumed += cost // raw model cost, not employee markup
			pool.UpdatedAt = time.Now()
			_ = tx.Save(&pool).Error
		}
		return tx.Create(&data.BillingRecord{
			UserID: userID, APIKeyID: apiKeyID, ModelID: modelID, ProviderCode: provider,
			InputTokens: inTok, OutputTokens: outTok,
			Cost: charge, CostBasis: cost, BillingRate: rate,
			RequestID: requestID, CreatedAt: time.Now(),
		}).Error
	})
}

// EnsureBalance checks employee has positive remaining quota.
func EnsureBalance(db *gorm.DB, userID int64) error {
	if userID <= 0 {
		return bizerr.New(bizerr.APIKeyInvalid, "valid API key required")
	}
	var acc data.BillingAccount
	if err := db.Where("user_id = ?", userID).First(&acc).Error; err != nil {
		return bizerr.New(bizerr.InsufficientQuota, "no quota allocated")
	}
	if acc.Balance <= 0 {
		return bizerr.New(bizerr.InsufficientQuota, "insufficient allocated quota")
	}
	return nil
}

// EstimateCost uses per-1K token prices (converted to per-token), with peak/off-peak when enabled.
// Currency is treated as account billing units (USD or CNY cost basis already stored on the model).
func EstimateCost(m data.Model, inTok, outTok int64) float64 {
	return EstimateCostDetailed(m, inTok, outTok, 0, 0, time.Now())
}

// EstimateCostDetailed includes prompt-cache tokens and peak window selection (Asia/Shanghai).
func EstimateCostDetailed(m data.Model, inTok, outTok, cacheRead, cacheWrite int64, at time.Time) float64 {
	inPrice, outPrice := m.InputPrice, m.OutputPrice
	if m.PeakEnabled && !isPeakBeijing(at) {
		if m.OffPeakInputPrice > 0 {
			inPrice = m.OffPeakInputPrice
		}
		if m.OffPeakOutputPrice > 0 {
			outPrice = m.OffPeakOutputPrice
		}
	}
	// Prices are stored per 1K tokens.
	cost := float64(inTok)*inPrice + float64(outTok)*outPrice
	if cacheRead > 0 && m.CacheReadPrice > 0 {
		cost += float64(cacheRead) * m.CacheReadPrice
	}
	if cacheWrite > 0 && m.CacheWritePrice > 0 {
		cost += float64(cacheWrite) * m.CacheWritePrice
	}
	return cost / 1000
}

// isPeakBeijing: weekdays 09:00-12:00 and 14:00-18:00 Asia/Shanghai.
func isPeakBeijing(at time.Time) bool {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	t := at.In(loc)
	wd := t.Weekday()
	if wd == time.Saturday || wd == time.Sunday {
		return false
	}
	mins := t.Hour()*60 + t.Minute()
	morning := mins >= 9*60 && mins < 12*60
	afternoon := mins >= 14*60 && mins < 18*60
	return morning || afternoon
}
