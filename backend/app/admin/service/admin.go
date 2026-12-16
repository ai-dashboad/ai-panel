package service

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/keypool"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type AdminService struct{ DB *gorm.DB }

func (s *AdminService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/users", s.listUsers)
	mux.HandleFunc("POST /api/v1/admin/users", s.createUser)
	mux.HandleFunc("PUT /api/v1/admin/users/{id}/role", s.setRole)
	mux.HandleFunc("PUT /api/v1/admin/users/{id}/status", s.setStatus)
	mux.HandleFunc("PUT /api/v1/admin/users/{id}/billing-rate", s.setBillingRate)
	mux.HandleFunc("POST /api/v1/admin/users/{id}/reset-password", s.resetUserPassword)
	mux.HandleFunc("POST /api/v1/admin/quota/allocate", s.allocate)
	mux.HandleFunc("GET /api/v1/admin/quota/ledger", s.ledger)
	mux.HandleFunc("GET /api/v1/admin/pool", s.pool)
	mux.HandleFunc("POST /api/v1/admin/pool/topup", s.poolTopup)
	mux.HandleFunc("GET /api/v1/admin/pool/providers", s.poolProviders)
	mux.HandleFunc("GET /api/v1/admin/billing/records", s.billingRecords)
	mux.HandleFunc("GET /api/v1/admin/billing/summary", s.billingSummary)
	mux.HandleFunc("GET /api/v1/admin/alerts", s.getAlerts)
	mux.HandleFunc("PUT /api/v1/admin/alerts", s.putAlerts)
	mux.HandleFunc("POST /api/v1/admin/alerts/check", s.checkAlerts)
	mux.HandleFunc("GET /api/v1/admin/alerts/events", s.alertEvents)
	s.registerInviteRoutes(mux)
}

func (s *AdminService) listUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var users []data.User
	s.DB.Order("id asc").Find(&users)
	out := make([]map[string]interface{}, 0, len(users))
	for _, u := range users {
		var acc data.BillingAccount
		_ = s.DB.Where("user_id = ?", u.ID).First(&acc).Error
		role := u.Role
		if role == "" {
			role = "employee"
		}
		rate := acc.BillingRate
		if rate <= 0 {
			rate = 1
		}
		out = append(out, map[string]interface{}{
			"id": u.ID, "username": u.Username, "email": u.Email,
			"displayName": u.DisplayName, "role": role, "status": u.Status,
			"balance": acc.Balance, "totalGranted": acc.TotalGranted, "totalSpent": acc.TotalSpent,
			"billingRate": rate, "createdAt": u.CreatedAt,
		})
	}
	response.WriteOK(w, out)
}

type createUserReq struct {
	Username     string  `json:"username"`
	Email        string  `json:"email"`
	Password     string  `json:"password"`
	DisplayName  string  `json:"displayName"`
	Role         string  `json:"role"`
	InitialQuota float64 `json:"initialQuota"`
	BillingRate  float64 `json:"billingRate"`
}

func (s *AdminService) createUser(w http.ResponseWriter, r *http.Request) {
	adminID, ok := mw.RequireAdmin(s.DB, w, r)
	if !ok {
		return
	}
	var req createUserReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.TrimSpace(req.Email)
	if req.Username == "" || req.Email == "" || len(req.Password) < 6 {
		response.WriteFail(w, 200, bizerr.ParamError, "username/email/password required")
		return
	}
	role := strings.ToLower(strings.TrimSpace(req.Role))
	if role != "admin" {
		role = "employee"
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	now := time.Now()
	u := data.User{
		Username: req.Username, Email: req.Email, PasswordHash: string(hash),
		DisplayName: req.DisplayName, Role: role, Status: 1, CreatedAt: now, UpdatedAt: now,
	}
	if u.DisplayName == "" {
		u.DisplayName = u.Username
	}
	if err := s.DB.Create(&u).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, "username or email exists")
		return
	}
	rate := req.BillingRate
	if rate <= 0 {
		rate = 1
	}
	acc := data.BillingAccount{UserID: u.ID, Currency: "USD", BillingRate: rate, UpdatedAt: now}
	_ = s.DB.Create(&acc).Error
	if req.InitialQuota > 0 {
		if err := s.doAllocate(adminID, u.ID, req.InitialQuota, "Initial quota on create"); err != nil {
			response.WriteFail(w, 200, bizerr.ParamError, err.Error())
			return
		}
	}
	_ = s.DB.Where("user_id = ?", u.ID).First(&acc).Error
	response.WriteOK(w, map[string]interface{}{
		"id": u.ID, "username": u.Username, "email": u.Email, "role": u.Role,
		"balance": acc.Balance, "displayName": u.DisplayName, "billingRate": NormalizeAdminRate(acc.BillingRate),
	})
}

// tempPasswordAlphabet has no look-alike characters (0/O, 1/l/I) because an administrator reads it out or
// pastes it into a chat.
const tempPasswordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"

func newTempPassword(n int) (string, error) {
	max := big.NewInt(int64(len(tempPasswordAlphabet)))
	out := make([]byte, n)
	for i := range out {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = tempPasswordAlphabet[v.Int64()]
	}
	return string(out), nil
}

type resetPasswordReq struct {
	// ResetMFA also turns off two-factor authentication (authenticator app + recovery codes) so a user
	// who lost their device can sign in; they enrol again from Settings -> Security.
	ResetMFA bool `json:"resetMfa"`
}

// resetUserPassword: POST /api/v1/admin/users/{id}/reset-password. Sets a random one-time password,
// shown to the administrator exactly once, flags the account so the console prompts for a new password
// at the next sign-in, lifts the failure lock of the account, voids pending e-mail reset links, and
// bumps token_version so existing sessions stop working immediately.
func (s *AdminService) resetUserPassword(w http.ResponseWriter, r *http.Request) {
	adminID, ok := mw.RequireAdmin(s.DB, w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id <= 0 {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid user id")
		return
	}
	if id == adminID {
		response.WriteFail(w, 200, bizerr.ParamError, "Use Settings -> Security to change your own password")
		return
	}
	var req resetPasswordReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	var u data.User
	if err := s.DB.First(&u, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "User not found")
		return
	}
	temp, err := newTempPassword(16)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "Could not generate a password")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(temp), bcrypt.DefaultCost)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "Could not hash password")
		return
	}
	now := time.Now().UTC()
	err = data.RetryTx(s.DB.WithContext(r.Context()), func(tx *gorm.DB) error {
		if err := tx.Model(&data.User{}).Where("id = ?", u.ID).Updates(map[string]interface{}{
			"password_hash": string(hash), "must_change_password": true, "updated_at": now,
		}).Error; err != nil {
			return err
		}
		if err := data.BumpTokenVersion(tx, u.ID); err != nil {
			return err
		}
		return data.ClearAccountLockout(tx, u, req.ResetMFA)
	})
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "Could not reset the password")
		return
	}
	// audit trail: who reset whom; never the password itself
	slog.Warn("admin_password_reset", "admin_id", adminID, "user_id", u.ID, "username", u.Username, "mfa_reset", req.ResetMFA)
	w.Header().Set("Cache-Control", "no-store")
	response.WriteOK(w, map[string]interface{}{
		"password": temp, "mustChange": true, "mfaReset": req.ResetMFA, "username": u.Username,
	})
}

func (s *AdminService) setRole(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var body struct {
		Role string `json:"role"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	role := strings.ToLower(strings.TrimSpace(body.Role))
	if role != "admin" && role != "employee" {
		response.WriteFail(w, 200, bizerr.ParamError, "role must be admin|employee")
		return
	}
	if err := s.DB.Model(&data.User{}).Where("id = ?", id).Updates(map[string]interface{}{
		"role": role, "updated_at": time.Now(),
	}).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "user not found")
		return
	}
	response.WriteOK(w, map[string]interface{}{"id": id, "role": role})
}

func (s *AdminService) setStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var body struct {
		Status int `json:"status"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	_ = s.DB.Model(&data.User{}).Where("id = ?", id).Updates(map[string]interface{}{
		"status": body.Status, "updated_at": time.Now(),
	}).Error
	response.WriteOK(w, map[string]interface{}{"id": id, "status": body.Status})
}

func (s *AdminService) setBillingRate(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var body struct {
		BillingRate float64 `json:"billingRate"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	if body.BillingRate <= 0 || body.BillingRate > 100 {
		response.WriteFail(w, 200, bizerr.ParamError, "billingRate must be between 0 exclusive and 100")
		return
	}
	var acc data.BillingAccount
	if err := s.DB.Where("user_id = ?", id).First(&acc).Error; err != nil {
		acc = data.BillingAccount{UserID: id, Currency: "USD", BillingRate: body.BillingRate, UpdatedAt: time.Now()}
		if err := s.DB.Create(&acc).Error; err != nil {
			response.WriteFail(w, 200, bizerr.NotFound, "user billing account missing")
			return
		}
	} else {
		acc.BillingRate = body.BillingRate
		acc.UpdatedAt = time.Now()
		if err := s.DB.Save(&acc).Error; err != nil {
			response.WriteFail(w, 200, bizerr.InternalError, err.Error())
			return
		}
	}
	response.WriteOK(w, map[string]interface{}{"userId": id, "billingRate": acc.BillingRate})
}

func NormalizeAdminRate(rate float64) float64 {
	if rate <= 0 {
		return 1
	}
	return rate
}

type allocateReq struct {
	UserID int64   `json:"userId"`
	Amount float64 `json:"amount"`
	Note   string  `json:"note"`
}

func (s *AdminService) allocate(w http.ResponseWriter, r *http.Request) {
	adminID, ok := mw.RequireAdmin(s.DB, w, r)
	if !ok {
		return
	}
	var req allocateReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.UserID == 0 || req.Amount == 0 {
		response.WriteFail(w, 200, bizerr.ParamError, "userId and non-zero amount required")
		return
	}
	if err := s.doAllocate(adminID, req.UserID, req.Amount, req.Note); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, err.Error())
		return
	}
	var acc data.BillingAccount
	_ = s.DB.Where("user_id = ?", req.UserID).First(&acc).Error
	response.WriteOK(w, map[string]interface{}{
		"userId": req.UserID, "balance": acc.Balance,
		"totalGranted": acc.TotalGranted, "amount": req.Amount,
	})
}

// doAllocate moves quota between the model pool and one employee, in one transaction.
//
// Lock order is account row -> pool row, the same as billing (hold/settle/charge) and payment
// credit, so concurrent operations on PostgreSQL cannot deadlock. The pool is changed with
// atomic guarded UPDATEs, not read-modify-write: concurrent allocations can neither overspend
// the pool budget nor overwrite each other's counters.
func (s *AdminService) doAllocate(adminID, userID int64, amount float64, note string) error {
	note = data.ClipString(note, 512)
	return data.RetryTx(s.DB, func(tx *gorm.DB) error {
		s.ensurePoolTx(tx)
		var acc data.BillingAccount
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).First(&acc).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			acc = data.BillingAccount{UserID: userID, Currency: "USD", BillingRate: 1, UpdatedAt: time.Now()}
			err = tx.Create(&acc).Error
		}
		if err != nil {
			return err
		}
		if amount < 0 && acc.Balance+amount < -1e-9 {
			return bizerr.New(bizerr.ParamError, "cannot revoke more than employee balance")
		}
		now := time.Now()
		if amount > 0 {
			res := tx.Model(&data.PoolAccount{}).
				Where("id = ? AND total_budget - allocated + 0.000000001 >= ?", 1, amount).
				Updates(map[string]interface{}{"allocated": gorm.Expr("allocated + ?", amount), "updated_at": now})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return bizerr.New(bizerr.InsufficientQuota, "model pool remaining budget insufficient")
			}
		} else if err := tx.Model(&data.PoolAccount{}).Where("id = ?", 1).Updates(map[string]interface{}{
			"allocated":  gorm.Expr("CASE WHEN allocated + ? < 0 THEN 0 ELSE allocated + ? END", amount, amount),
			"updated_at": now,
		}).Error; err != nil {
			return err
		}
		acc.Balance += amount
		if amount > 0 {
			acc.TotalGranted += amount
		}
		acc.UpdatedAt = now
		if err := tx.Save(&acc).Error; err != nil {
			return err
		}
		kind := "allocate"
		if amount < 0 {
			kind = "revoke"
		}
		return tx.Create(&data.QuotaLedger{
			Kind: kind, UserID: userID, AdminID: adminID, Amount: amount,
			BalanceAfter: acc.Balance, Note: note, CreatedAt: now,
		}).Error
	})
}

func (s *AdminService) ledger(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 200 {
		limit = 50
	}
	var rows []data.QuotaLedger
	s.DB.Order("id desc").Limit(limit).Find(&rows)
	response.WriteOK(w, rows)
}

func (s *AdminService) pool(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	pool := s.ensurePool()
	response.WriteOK(w, poolDTO(pool))
}

func (s *AdminService) poolTopup(w http.ResponseWriter, r *http.Request) {
	adminID, ok := mw.RequireAdmin(s.DB, w, r)
	if !ok {
		return
	}
	var body struct {
		Amount float64 `json:"amount"`
		Note   string  `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Amount <= 0 {
		response.WriteFail(w, 200, bizerr.ParamError, "positive amount required")
		return
	}
	var pool data.PoolAccount
	note := data.ClipString(body.Note, 512)
	err := data.RetryTx(s.DB, func(tx *gorm.DB) error {
		s.ensurePoolTx(tx)
		if err := tx.Model(&data.PoolAccount{}).Where("id = ?", 1).Updates(map[string]interface{}{
			"total_budget": gorm.Expr("total_budget + ?", body.Amount), "updated_at": time.Now(),
		}).Error; err != nil { // atomic: concurrent top-ups add up
			return err
		}
		pool = s.ensurePoolTx(tx)
		return tx.Create(&data.QuotaLedger{
			Kind: "pool_topup", AdminID: adminID, Amount: body.Amount,
			BalanceAfter: pool.TotalBudget - pool.Allocated, Note: note, CreatedAt: time.Now(),
		}).Error
	})
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	response.WriteOK(w, poolDTO(pool))
}

func (s *AdminService) poolProviders(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	keypool.For(s.DB).ResetStaleQuotas()
	var providers []data.Provider
	s.DB.Where("deleted = ?", false).Order("priority asc").Find(&providers)
	out := make([]map[string]interface{}, 0, len(providers))
	for _, p := range providers {
		var keys []data.ProviderAPIKey
		s.DB.Where("provider_id = ?", p.ID).Find(&keys)
		var dailyQuota, used int64
		active := 0
		for _, k := range keys {
			dailyQuota += k.DailyQuota
			used += k.UsedQuotaToday
			if k.Enabled && k.Status == "active" {
				active++
			}
		}
		remaining := dailyQuota - used
		if dailyQuota == 0 {
			remaining = -1 // unlimited / unset
		}
		out = append(out, map[string]interface{}{
			"id": p.ID, "providerCode": p.ProviderCode, "providerName": p.ProviderName,
			"enabled": p.Enabled, "healthStatus": p.HealthStatus,
			"keyCount": len(keys), "activeKeys": active,
			"dailyQuota": dailyQuota, "usedQuotaToday": used, "remainingQuotaToday": remaining,
		})
	}
	response.WriteOK(w, out)
}

func (s *AdminService) billingRecords(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	uid, _ := strconv.ParseInt(r.URL.Query().Get("userId"), 10, 64)
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	q := s.DB.Model(&data.BillingRecord{})
	if uid > 0 {
		q = q.Where("user_id = ?", uid)
	}
	var total int64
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

func (s *AdminService) billingSummary(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	uid, _ := strconv.ParseInt(r.URL.Query().Get("userId"), 10, 64)
	q := s.DB.Model(&data.BillingRecord{})
	if uid > 0 {
		q = q.Where("user_id = ?", uid)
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

func (s *AdminService) getAlerts(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	response.WriteOK(w, s.ensureAlert())
}

func (s *AdminService) putAlerts(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var body data.AlertConfig
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	cfg := s.ensureAlert()
	cfg.Enabled = body.Enabled
	cfg.WebhookURL = strings.TrimSpace(body.WebhookURL)
	if body.ProviderThreshold > 0 {
		cfg.ProviderThreshold = body.ProviderThreshold
	}
	if body.PoolThreshold > 0 {
		cfg.PoolThreshold = body.PoolThreshold
	}
	if body.EmployeeThreshold > 0 {
		cfg.EmployeeThreshold = body.EmployeeThreshold
	}
	cfg.NotifyAdminsOnly = body.NotifyAdminsOnly
	cfg.UpdatedAt = time.Now()
	_ = s.DB.Save(&cfg).Error
	response.WriteOK(w, cfg)
}

func (s *AdminService) checkAlerts(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	events := RunAlertCheck(s.DB)
	response.WriteOK(w, events)
}

func (s *AdminService) alertEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var rows []data.AlertEvent
	s.DB.Order("id desc").Limit(50).Find(&rows)
	response.WriteOK(w, rows)
}

func (s *AdminService) ensurePool() data.PoolAccount {
	return s.ensurePoolTx(s.DB)
}

func (s *AdminService) ensurePoolTx(tx *gorm.DB) data.PoolAccount {
	var pool data.PoolAccount
	if err := tx.First(&pool, 1).Error; err != nil {
		pool = data.PoolAccount{ID: 1, TotalBudget: 0, Currency: "USD", UpdatedAt: time.Now()}
		_ = tx.Create(&pool).Error
	}
	return pool
}

func (s *AdminService) ensureAlert() data.AlertConfig {
	var cfg data.AlertConfig
	if err := s.DB.First(&cfg, 1).Error; err != nil {
		cfg = data.AlertConfig{
			ID: 1, ProviderThreshold: 10, PoolThreshold: 100,
			EmployeeThreshold: 5, NotifyAdminsOnly: true, UpdatedAt: time.Now(),
		}
		_ = s.DB.Create(&cfg).Error
	}
	return cfg
}

func poolDTO(p data.PoolAccount) map[string]interface{} {
	remaining := p.TotalBudget - p.Allocated
	return map[string]interface{}{
		"totalBudget":        p.TotalBudget,
		"allocated":          p.Allocated,
		"consumed":           p.Consumed,
		"remaining":          remaining,
		"unspentOnEmployees": p.Allocated - p.Consumed,
		"currency":           p.Currency,
		"updatedAt":          p.UpdatedAt,
	}
}
