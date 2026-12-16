package service

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

type contextOrder struct {
	OrderNo   string  `json:"orderNo"`
	Purpose   string  `json:"purpose"`
	Provider  string  `json:"provider"`
	Status    string  `json:"status"`
	AmountUSD float64 `json:"amountUsd"`
	CreditUSD float64 `json:"creditUsd"`
	PaidAt    string  `json:"paidAt,omitempty"`
	CreatedAt string  `json:"createdAt"`
}

// context serves the customer-360 panel embedded as a Chatwoot Dashboard App. It is not behind a
// JWT (the iframe has none); it is gated by the admin-generated DashboardKey, compared in constant
// time, rate limited per IP, and a wrong or missing key answers 403 whether or not the support
// feature is configured (no oracle).
func (s *SupportService) context(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !s.ctxLim.allow(clientIP(r)) {
		response.WriteFail(w, http.StatusTooManyRequests, bizerr.TooManyRequests, "too many requests")
		return
	}
	st := loadSettings(s.DB)
	want := st.Chatwoot.DashboardKey
	got := r.URL.Query().Get("key")
	if !st.Enabled || want == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		response.WriteFail(w, http.StatusForbidden, bizerr.Forbidden, "forbidden")
		return
	}

	identifier := strings.TrimSpace(r.URL.Query().Get("identifier"))
	email := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("email")))
	var u data.User
	verified := false
	if uid := userIDFromIdentifier(identifier); uid != 0 {
		s.DB.Where("id = ?", uid).Limit(1).Find(&u)
		verified = u.ID != 0 // the identifier only reaches Chatwoot with a valid identity hash
	}
	if u.ID == 0 && email != "" {
		s.DB.Where("LOWER(email) = ?", email).Limit(1).Find(&u) // visitor-typed email: not proof of identity
	}
	if u.ID == 0 {
		response.WriteOK(w, map[string]interface{}{"found": false})
		return
	}

	var acc data.BillingAccount
	s.DB.Where("user_id = ?", u.ID).Limit(1).Find(&acc)
	var keys int64
	s.DB.Model(&data.APIKey{}).Where("user_id = ? AND status = 1", u.ID).Count(&keys)
	var reqs7 int64
	var spend7 float64
	since := timeNow().AddDate(0, 0, -7)
	s.DB.Model(&data.BillingRecord{}).Where("user_id = ? AND created_at > ?", u.ID, since).Count(&reqs7)
	s.DB.Model(&data.BillingRecord{}).Where("user_id = ? AND created_at > ?", u.ID, since).
		Select("COALESCE(SUM(cost),0)").Scan(&spend7)
	var orders []data.PaymentOrder
	s.DB.Where("user_id = ?", u.ID).Order("id DESC").Limit(5).Find(&orders)
	outOrders := make([]contextOrder, 0, len(orders))
	for _, o := range orders {
		co := contextOrder{
			OrderNo: o.OrderNo, Purpose: o.Purpose, Provider: o.Provider, Status: o.Status,
			AmountUSD: o.AmountUSD, CreditUSD: o.CreditUSD, CreatedAt: o.CreatedAt.UTC().Format("2006-01-02 15:04"),
		}
		if o.PaidAt != nil {
			co.PaidAt = o.PaidAt.UTC().Format("2006-01-02 15:04")
		}
		outOrders = append(outOrders, co)
	}
	var tg data.ContactIdentity
	s.DB.Where("user_id = ? AND channel = ?", u.ID, data.ContactTelegram).Limit(1).Find(&tg)
	var dc data.ContactIdentity
	s.DB.Where("user_id = ? AND channel = ?", u.ID, data.ContactDiscord).Limit(1).Find(&dc)

	response.WriteOK(w, map[string]interface{}{
		"found":    true,
		"verified": verified,
		"user": map[string]interface{}{
			"id": u.ID, "username": u.Username, "email": u.Email, "role": u.Role,
			"status": u.Status, "language": u.Language, "createdAt": u.CreatedAt.UTC().Format("2006-01-02"),
		},
		"balance":      acc.Balance,
		"balanceTier":  balanceTier(acc.Balance),
		"totalGranted": acc.TotalGranted,
		"totalSpent":   acc.TotalSpent,
		"activeKeys":   keys,
		"requests7d":   reqs7,
		"spend7d":      spend7,
		"orders":       outOrders,
		"telegram":     tg.ID != 0 && tg.OptIn,
		"discord":      dc.ID != 0 && dc.OptIn,
	})
}
