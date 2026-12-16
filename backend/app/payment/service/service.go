package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

const (
	pollInterval      = 30 * time.Second
	maxPendingPerUser = 20
	amountTolerance   = 0.005
)

// PaymentService exposes online-payment routes and runs the background sweeper.
type PaymentService struct {
	DB *gorm.DB
	// Deps overrides HTTP client / clock (tests). Nil = production defaults.
	Deps *Deps
	// DisableBackground skips the 30s USDT poller / expiry sweeper.
	DisableBackground bool

	once   sync.Once
	usdtMu sync.Mutex // serialises unique-amount allocation for USDT orders
}

func (s *PaymentService) deps() *Deps {
	d := Deps{}
	if s.Deps != nil {
		d = *s.Deps
	}
	d.AmountTaken = s.usdtAmountTaken
	return &d
}

func (s *PaymentService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/payment/methods", s.methods)
	mux.HandleFunc("POST /api/v1/payment/orders", s.createOrder)
	mux.HandleFunc("GET /api/v1/payment/orders/mine", s.myOrders)
	mux.HandleFunc("GET /api/v1/payment/orders/{orderNo}", s.getOrder)
	// Public provider webhooks (authenticated by signature, not JWT).
	mux.HandleFunc("POST /api/v1/payment/notify/{provider}", s.notify)
	mux.HandleFunc("GET /api/v1/payment/notify/{provider}", s.notify)

	mux.HandleFunc("GET /api/v1/admin/payment/settings", s.adminGetSettings)
	mux.HandleFunc("PUT /api/v1/admin/payment/settings", s.adminPutSettings)
	mux.HandleFunc("GET /api/v1/admin/payment/orders", s.adminListOrders)
	mux.HandleFunc("POST /api/v1/admin/payment/orders/{orderNo}/mark-paid", s.adminMarkPaid)

	// Encrypt any legacy plaintext secrets at rest (idempotent) and warn when no key is configured.
	InitSecrets(s.DB)

	if !s.DisableBackground {
		s.once.Do(func() { go s.backgroundLoop(context.Background()) })
	}
}

// ---- helpers ----

func fail(w http.ResponseWriter, code int, msg string) { response.WriteFail(w, 200, code, msg) }

func publicBaseURL(db *gorm.DB, r *http.Request, g GlobalSettings) string {
	// Unified system public URL first (console system settings / AI_PANEL_PUBLIC_URL).
	if db != nil {
		if u := system.PublicBaseURL(db); u != "" {
			return u
		}
	}
	if u := strings.TrimRight(strings.TrimSpace(g.PublicBaseURL), "/"); u != "" {
		return u
	}
	for _, k := range []string{"PAYMENT_PUBLIC_BASE_URL", "PUBLIC_BASE_URL"} {
		if u := strings.TrimRight(strings.TrimSpace(os.Getenv(k)), "/"); u != "" {
			return u
		}
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	return scheme + "://" + host
}

// enabledProviders returns spec+cfg for providers that are enabled and fully configured.
type activeProvider struct {
	Spec Spec
	Cfg  Config
}

func (s *PaymentService) activeProvider(code string, requireEnabled bool) (*activeProvider, bool) {
	spec, ok := specFor(code)
	if !ok {
		return nil, false
	}
	ps := loadProvider(s.DB, code)
	if requireEnabled && !ps.Enabled {
		return nil, false
	}
	cfg := effectiveConfig(spec, ps)
	if !configured(spec, cfg) {
		return nil, false
	}
	return &activeProvider{Spec: spec, Cfg: cfg}, true
}

func newOrderNo() string {
	return "P" + time.Now().UTC().Format("20060102150405") + strings.ToUpper(randHex(4))
}

// ---- user routes ----

type methodView struct {
	Provider string   `json:"provider"`
	Kind     string   `json:"kind"`
	Channels []string `json:"channels"`
}

func (s *PaymentService) methods(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireUser(w, r); !ok {
		return
	}
	g := loadGlobal(s.DB)
	out := []methodView{}
	for _, code := range ProviderCodes {
		ap, ok := s.activeProvider(code, true)
		if !ok {
			continue
		}
		ch := []string{}
		if ap.Spec.Channels != nil {
			ch = append(ch, ap.Spec.Channels(ap.Cfg)...)
		}
		out = append(out, methodView{Provider: code, Kind: ap.Spec.Kind(ap.Cfg), Channels: ch})
	}
	response.WriteOK(w, map[string]interface{}{
		"methods": out, "cnyPerUsd": g.CnyPerUsd,
		"minAmountCny": g.MinAmountCny, "maxAmountCny": g.MaxAmountCny,
		"orderTtlMinutes": g.OrderTTLMinutes,
	})
}

type createOrderReq struct {
	Provider     string  `json:"provider"`
	Channel      string  `json:"channel"`
	Purpose      string  `json:"purpose"`
	Amount       float64 `json:"amount"` // CNY, balance_topup only
	SKU          string  `json:"sku"`
	Quantity     int     `json:"quantity"`
	BuyerPhone   string  `json:"buyerPhone"`
	BuyerMessage string  `json:"buyerMessage"`
}

func (s *PaymentService) createOrder(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	var req createOrderReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		fail(w, bizerr.ParamError, "invalid body")
		return
	}
	ap, ok := s.activeProvider(strings.ToLower(strings.TrimSpace(req.Provider)), true)
	if !ok {
		fail(w, bizerr.ParamError, "payment method not available")
		return
	}
	code := ap.Spec.Code
	channel := strings.ToLower(strings.TrimSpace(req.Channel))
	if chans := ap.Spec.Channels(ap.Cfg); len(chans) > 0 {
		valid := false
		for _, c := range chans {
			if c == channel {
				valid = true
			}
		}
		if !valid {
			fail(w, bizerr.ParamError, "invalid payment channel")
			return
		}
	} else {
		channel = ""
	}

	g := loadGlobal(s.DB)
	now := time.Now()
	order := data.PaymentOrder{
		OrderNo: newOrderNo(), UserID: uid, Provider: code, Channel: channel,
		Purpose: req.Purpose, Status: data.PaymentStatusPending, Quantity: 1,
		CreatedAt: now, UpdatedAt: now,
		ExpiresAt: now.Add(time.Duration(g.OrderTTLMinutes) * time.Minute),
	}
	subject := ""
	switch req.Purpose {
	case data.PaymentPurposeBalance:
		a := round2(req.Amount)
		if math.IsNaN(a) || math.IsInf(a, 0) || a < g.MinAmountCny || a > g.MaxAmountCny {
			fail(w, bizerr.ParamError, fmt.Sprintf("amount must be between %.2f and %.2f CNY", g.MinAmountCny, g.MaxAmountCny))
			return
		}
		order.AmountCNY = a
		order.AmountUSD = round4(a / g.CnyPerUsd)
		order.CreditUSD = order.AmountUSD
		subject = "AI Panel balance top-up"
	case data.PaymentPurposeSKU:
		// Amount is derived from the catalog; the client-supplied amount is ignored.
		var sku data.ProductSKU
		if err := s.DB.Where("sku = ? AND platform = ? AND enabled = ?", req.SKU, data.RechargePlatform, true).First(&sku).Error; err != nil {
			fail(w, bizerr.NotFound, "sku not found")
			return
		}
		qty := req.Quantity
		if qty <= 0 {
			qty = 1
		}
		if qty > 20 {
			fail(w, bizerr.ParamError, "quantity too large")
			return
		}
		if sku.PriceCNY <= 0 {
			fail(w, bizerr.ParamError, "sku is not purchasable online")
			return
		}
		order.SKU, order.Quantity = sku.SKU, qty
		order.AmountCNY = round2(sku.PriceCNY * float64(qty))
		order.AmountUSD = round4(order.AmountCNY / g.CnyPerUsd)
		order.BuyerPhone = truncate(req.BuyerPhone, 32)
		order.BuyerMessage = truncate(req.BuyerMessage, 1000)
		subject = truncate(sku.Name, 64)
	default:
		fail(w, bizerr.ParamError, "invalid purpose")
		return
	}

	var pending int64
	s.DB.Model(&data.PaymentOrder{}).Where("user_id = ? AND status = ? AND expires_at > ?", uid, data.PaymentStatusPending, now).Count(&pending)
	if pending >= maxPendingPerUser {
		fail(w, bizerr.Conflict, "too many unpaid orders, please pay or wait for them to expire")
		return
	}

	order.Currency = "CNY"
	order.PayAmount = order.AmountCNY
	if err := s.DB.Create(&order).Error; err != nil {
		fail(w, bizerr.InternalError, "failed to create order")
		return
	}

	base := publicBaseURL(s.DB, r, g)
	env := CreateEnv{
		NotifyURL: base + "/api/v1/payment/notify/" + code,
		ReturnURL: base + "/recharge?order=" + order.OrderNo,
		Subject:   subject,
	}
	prov := ap.Spec.New(ap.Cfg, s.deps())
	if code == ProviderUSDT {
		s.usdtMu.Lock()
		defer s.usdtMu.Unlock()
	}
	res, err := prov.CreatePayment(r.Context(), &order, env)
	if err != nil {
		log.Printf("payment: create failed provider=%s order=%s: %v", code, order.OrderNo, err)
		_ = s.DB.Model(&data.PaymentOrder{}).Where("id = ?", order.ID).Updates(map[string]interface{}{
			"status": data.PaymentStatusFailed, "fail_reason": truncate(err.Error(), 500), "updated_at": time.Now(),
		}).Error
		fail(w, bizerr.ServiceUnavailable, "payment provider error: "+truncate(err.Error(), 200))
		return
	}
	upd := map[string]interface{}{
		"pay_url": res.PayURL, "qr_code": res.QRCode, "pay_address": res.PayAddress,
		"updated_at": time.Now(),
	}
	if res.TradeNo != "" {
		upd["provider_trade_no"] = res.TradeNo
		order.ProviderTradeNo = res.TradeNo
	}
	if res.PayAmount > 0 {
		upd["pay_amount"] = res.PayAmount
		order.PayAmount = res.PayAmount
	}
	if res.Currency != "" {
		upd["currency"] = res.Currency
		order.Currency = res.Currency
	}
	if err := s.DB.Model(&data.PaymentOrder{}).Where("id = ?", order.ID).Updates(upd).Error; err != nil {
		fail(w, bizerr.InternalError, "failed to save order")
		return
	}
	order.PayURL, order.QRCode, order.PayAddress = res.PayURL, res.QRCode, res.PayAddress
	response.WriteOK(w, order)
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func (s *PaymentService) getOrder(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	var order data.PaymentOrder
	if err := s.DB.Where("order_no = ? AND user_id = ?", r.PathValue("orderNo"), uid).First(&order).Error; err != nil {
		fail(w, bizerr.NotFound, "order not found")
		return
	}
	if order.Status == data.PaymentStatusPending && time.Now().After(order.ExpiresAt) {
		// USDT orders may still be confirmed by the poller within the same sweep; mark expired lazily.
		if err := s.DB.Model(&data.PaymentOrder{}).Where("id = ? AND status = ?", order.ID, data.PaymentStatusPending).
			Updates(map[string]interface{}{"status": data.PaymentStatusExpired, "updated_at": time.Now()}).Error; err == nil {
			order.Status = data.PaymentStatusExpired
		}
	}
	response.WriteOK(w, order)
}

func (s *PaymentService) myOrders(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	var rows []data.PaymentOrder
	s.DB.Where("user_id = ?", uid).Order("id desc").Limit(50).Find(&rows)
	response.WriteOK(w, rows)
}

// ---- webhook ----

func (s *PaymentService) notify(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("provider")
	// Webhooks are accepted for any configured provider, even if just disabled, so in-flight payments settle.
	ap, ok := s.activeProvider(code, false)
	if !ok {
		http.NotFound(w, r)
		return
	}
	prov := ap.Spec.New(ap.Cfg, s.deps())
	res, err := prov.VerifyNotify(r)
	if err != nil {
		log.Printf("payment: notify rejected provider=%s: %v", code, err)
		prov.AckFailure(w, err)
		return
	}
	if !res.Paid {
		prov.AckSuccess(w)
		return
	}
	var order data.PaymentOrder
	if err := s.DB.Where("order_no = ?", res.OrderNo).First(&order).Error; err != nil {
		log.Printf("payment: notify for unknown order provider=%s", code)
		prov.AckSuccess(w) // authentic but not ours; stop provider retries
		return
	}
	if order.Provider != code {
		log.Printf("payment: notify provider mismatch order=%s", order.OrderNo)
		prov.AckFailure(w, nil)
		return
	}
	if err := checkAmount(&order, res); err != nil {
		log.Printf("payment: notify amount rejected order=%s: %v", order.OrderNo, err)
		_ = s.DB.Model(&data.PaymentOrder{}).Where("id = ? AND status <> ?", order.ID, data.PaymentStatusPaid).
			Updates(map[string]interface{}{"fail_reason": truncate(err.Error(), 500), "raw_notify": truncate(res.Raw, 8000), "updated_at": time.Now()}).Error
		prov.AckFailure(w, err)
		return
	}
	if _, err := s.Settle(order.OrderNo, res.TradeNo, truncate(res.Raw, 8000)); err != nil {
		log.Printf("payment: settle failed order=%s: %v", order.OrderNo, err)
		prov.AckFailure(w, err)
		return
	}
	prov.AckSuccess(w)
}

// checkAmount rejects notifications whose amount/currency differ from what we asked to charge.
func checkAmount(o *data.PaymentOrder, res *NotifyResult) error {
	if math.Abs(res.Amount-o.PayAmount) > amountTolerance {
		return fmt.Errorf("amount mismatch: notified %.4f, expected %.4f", res.Amount, o.PayAmount)
	}
	if res.Currency != "" && o.Currency != "" && !strings.EqualFold(res.Currency, o.Currency) {
		return fmt.Errorf("currency mismatch: notified %s, expected %s", res.Currency, o.Currency)
	}
	return nil
}

// ---- admin ----

func (s *PaymentService) adminGetSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	g := loadGlobal(s.DB)
	view := adminSettingsView(s.DB)
	response.WriteOK(w, map[string]interface{}{
		"global": view.Global, "providers": view.Providers,
		"baseUrl": publicBaseURL(s.DB, r, g), "maskedValue": MaskedSecret,
	})
}

func (s *PaymentService) adminPutSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var up settingsUpdate
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&up); err != nil {
		fail(w, bizerr.ParamError, "invalid body")
		return
	}
	if err := applySettingsUpdate(s.DB, up); err != nil {
		fail(w, bizerr.ParamError, err.Error())
		return
	}
	s.adminGetSettings(w, r)
}

type adminOrderDTO struct {
	data.PaymentOrder
	Username  string `json:"username"`
	RawNotify string `json:"rawNotify"`
}

func (s *PaymentService) adminListOrders(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	qs := r.URL.Query()
	page, _ := strconv.Atoi(qs.Get("pageNum"))
	if page < 1 {
		page, _ = strconv.Atoi(qs.Get("page"))
	}
	size, _ := strconv.Atoi(qs.Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 20
	}
	q := s.DB.Model(&data.PaymentOrder{})
	if v := qs.Get("status"); v != "" {
		q = q.Where("status = ?", v)
	}
	if v := qs.Get("provider"); v != "" {
		q = q.Where("provider = ?", v)
	}
	if v := qs.Get("purpose"); v != "" {
		q = q.Where("purpose = ?", v)
	}
	if kw := strings.TrimSpace(qs.Get("keyword")); kw != "" {
		q = data.WhereContains(q, kw, "order_no", "provider_trade_no")
	}
	var total int64
	q.Count(&total)
	var rows []data.PaymentOrder
	q.Order("id desc").Limit(size).Offset((page - 1) * size).Find(&rows)

	ids := make([]int64, 0, len(rows))
	for _, o := range rows {
		ids = append(ids, o.UserID)
	}
	names := map[int64]string{}
	if len(ids) > 0 {
		var users []data.User
		s.DB.Select("id", "username").Where("id IN ?", ids).Find(&users)
		for _, u := range users {
			names[u.ID] = u.Username
		}
	}
	list := make([]adminOrderDTO, 0, len(rows))
	for _, o := range rows {
		list = append(list, adminOrderDTO{PaymentOrder: o, Username: names[o.UserID], RawNotify: o.RawNotify})
	}
	totalPages := int((total + int64(size) - 1) / int64(size))
	response.WriteOK(w, map[string]interface{}{
		"total": total, "pageNum": page, "pageSize": size, "totalPages": totalPages,
		"list": list, "hasNext": page < totalPages, "hasPrevious": page > 1,
	})
}

func (s *PaymentService) adminMarkPaid(w http.ResponseWriter, r *http.Request) {
	adminID, ok := mw.RequireAdmin(s.DB, w, r)
	if !ok {
		return
	}
	orderNo := r.PathValue("orderNo")
	var order data.PaymentOrder
	if err := s.DB.Where("order_no = ?", orderNo).First(&order).Error; err != nil {
		fail(w, bizerr.NotFound, "order not found")
		return
	}
	res, err := s.Settle(orderNo, "manual", fmt.Sprintf("marked paid manually by admin #%d", adminID))
	if err != nil {
		log.Printf("payment: manual settle failed order=%s: %v", orderNo, err)
		fail(w, bizerr.InternalError, "failed to settle order")
		return
	}
	response.WriteOK(w, map[string]interface{}{"credited": res.Credited, "order": res.Order})
}

// ---- background ----

func (s *PaymentService) backgroundLoop(ctx context.Context) {
	t := time.NewTicker(pollInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Sweep(ctx)
		}
	}
}

// Sweep polls TronGrid for pending USDT orders, then expires overdue pending orders.
func (s *PaymentService) Sweep(ctx context.Context) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("payment: sweep panic: %v", rec)
		}
	}()
	s.pollUSDT(ctx)
	_ = s.DB.Model(&data.PaymentOrder{}).
		Where("status = ? AND expires_at < ?", data.PaymentStatusPending, time.Now()).
		Updates(map[string]interface{}{"status": data.PaymentStatusExpired, "updated_at": time.Now()}).Error
}

func (s *PaymentService) pollUSDT(ctx context.Context) {
	ap, ok := s.activeProvider(ProviderUSDT, false)
	if !ok || ap.Cfg.get("mode") == usdtModeEpusdt {
		return
	}
	var orders []data.PaymentOrder
	s.DB.Where("provider = ? AND status = ?", ProviderUSDT, data.PaymentStatusPending).
		Order("id asc").Limit(200).Find(&orders)
	if len(orders) == 0 {
		return
	}
	prov := newUSDT(ap.Cfg, s.deps())
	for i := range orders {
		o := &orders[i]
		txID, found, err := prov.FindTransfer(ctx, o)
		if err != nil {
			log.Printf("payment: trongrid poll failed: %v", err)
			return
		}
		if !found {
			continue
		}
		// A chain transaction can settle only one order.
		var used int64
		s.DB.Model(&data.PaymentOrder{}).Where("provider_trade_no = ? AND status = ?", txID, data.PaymentStatusPaid).Count(&used)
		if used > 0 {
			continue
		}
		if _, err := s.Settle(o.OrderNo, txID, "trongrid transfer "+txID); err != nil {
			log.Printf("payment: usdt settle failed order=%s: %v", o.OrderNo, err)
		}
	}
}

// usdtAmountTaken reports whether a live pending USDT order already reserved this micro amount.
func (s *PaymentService) usdtAmountTaken(micro int64) bool {
	lo := (float64(micro) - 0.5) / usdtMicroPerUnit
	hi := (float64(micro) + 0.5) / usdtMicroPerUnit
	var n int64
	s.DB.Model(&data.PaymentOrder{}).
		Where("provider = ? AND status = ? AND expires_at > ? AND pay_amount BETWEEN ? AND ?",
			ProviderUSDT, data.PaymentStatusPending, time.Now(), lo, hi).Count(&n)
	return n > 0
}
