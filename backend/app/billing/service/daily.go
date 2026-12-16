package service

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

type dailyRow struct {
	Requests int64
	Errors   int64
	Tokens   int64
}

// daily powers the dashboard charts: per-day requests/tokens/cost for the last N
// days (rolling 24h windows ending now, UTC) plus the model mix. Admins may pass scope=all for the
// whole organisation; everyone else always sees their own traffic.
//
//	GET /api/v1/billing/usage/daily?days=30&scope=all
func (s *BillingService) daily(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, bizerr.Unauthorized, "Unauthorized")
		return
	}
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days < 1 {
		days = 30
	}
	if days > 90 {
		days = 90
	}
	scopeAll := false
	if strings.EqualFold(r.URL.Query().Get("scope"), "all") {
		scopeAll = mw.IsAdmin(r.Context())
		if !scopeAll {
			var role string
			_ = s.DB.Model(&data.User{}).Select("role").Where("id = ?", uid).Scan(&role).Error
			scopeAll = role == "admin"
		}
	}

	// Rolling 24h buckets ending now: every point is a complete window, so the
	// right edge of the chart never collapses into a half-finished calendar day.
	now := time.Now().UTC().Truncate(time.Second)
	start := now.Add(-time.Duration(days) * 24 * time.Hour)

	reqBase := func() *gorm.DB {
		q := s.DB.Model(&data.RequestLog{})
		if !scopeAll {
			q = q.Where("user_id = ?", uid)
		}
		return q
	}
	costBase := func() *gorm.DB {
		q := s.DB.Model(&data.BillingRecord{})
		if !scopeAll {
			q = q.Where("user_id = ?", uid)
		}
		return q
	}

	labels := make([]string, 0, days)
	requests := make([]int64, 0, days)
	errorsPerDay := make([]int64, 0, days)
	tokens := make([]int64, 0, days)
	cost := make([]float64, 0, days)
	var totReq, totErr, totTok int64
	var totCost, totBasis float64
	for i := 0; i < days; i++ {
		begin := start.Add(time.Duration(i) * 24 * time.Hour)
		end := begin.Add(24 * time.Hour)
		var agg dailyRow
		reqBase().Where("created_at > ? AND created_at <= ?", begin, end).
			Select("COUNT(*) AS requests, COALESCE(SUM(CASE WHEN success THEN 0 ELSE 1 END), 0) AS errors, " +
				"COALESCE(SUM(input_tokens + output_tokens), 0) AS tokens").Scan(&agg)
		var c, basis float64
		costBase().Where("created_at > ? AND created_at <= ?", begin, end).
			Select("COALESCE(SUM(cost), 0), COALESCE(SUM(cost_basis), 0)").Row().Scan(&c, &basis)
		labels = append(labels, end.Format("2006-01-02"))
		requests = append(requests, agg.Requests)
		errorsPerDay = append(errorsPerDay, agg.Errors)
		tokens = append(tokens, agg.Tokens)
		cost = append(cost, c)
		totReq += agg.Requests
		totErr += agg.Errors
		totTok += agg.Tokens
		totCost += c
		totBasis += basis
	}

	mixQ := reqBase().Where("created_at > ?", start)
	type mixRow struct {
		ModelID string
		N       int64
	}
	var mix []mixRow
	mixQ.Select("model_id, COUNT(*) AS n").Group("model_id").Order("n desc").Limit(40).Scan(&mix)
	sort.SliceStable(mix, func(i, j int) bool { return mix[i].N > mix[j].N })
	dist := make([]map[string]interface{}, 0, 7)
	var other int64
	for i, m := range mix {
		if i < 6 {
			dist = append(dist, map[string]interface{}{"name": m.ModelID, "value": m.N})
		} else {
			other += m.N
		}
	}
	if other > 0 {
		dist = append(dist, map[string]interface{}{"name": "other", "value": other})
	}

	successRate := 100.0
	if totReq > 0 {
		successRate = float64(totReq-totErr) * 100 / float64(totReq)
	}
	totals := map[string]interface{}{
		"requests": totReq, "errors": totErr, "tokens": totTok,
		"cost": totCost, "costBasis": totBasis, "margin": totCost - totBasis,
		"successRate": successRate,
	}
	// Organisation scope: gateway operators care about who pays, not only request volume.
	if scopeAll {
		var customers, activeUsers int64
		_ = s.DB.Model(&data.User{}).Where("role <> ?", "admin").Count(&customers).Error
		_ = costBase().Where("created_at > ?", start).
			Select("COUNT(DISTINCT user_id)").Scan(&activeUsers).Error
		totals["customers"] = customers
		totals["activeUsers"] = activeUsers
	}
	response.WriteOK(w, map[string]interface{}{
		"days": days, "scope": map[bool]string{true: "all", false: "me"}[scopeAll],
		"labels": labels, "requests": requests, "errors": errorsPerDay, "tokens": tokens, "cost": cost,
		"modelDistribution": dist,
		"totals":            totals,
	})
}
