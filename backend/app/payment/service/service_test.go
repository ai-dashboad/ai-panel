package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var dbSeq atomic.Int64

func newTestService(t *testing.T) (*PaymentService, *http.ServeMux) {
	t.Helper()
	dsn := fmt.Sprintf("file:payment_test_%d?mode=memory&cache=shared", dbSeq.Add(1))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&data.User{}, &data.BillingAccount{}, &data.PoolAccount{}, &data.QuotaLedger{},
		&data.ProductSKU{}, &data.ExternalOrder{}, &data.DeliveryLog{}, &data.PaymentOrder{}, &data.PaymentSetting{}); err != nil {
		t.Fatal(err)
	}
	db.Create(&data.User{ID: 1, Username: "alice", Email: "a@x.io", PasswordHash: "x", Role: "employee"})
	db.Create(&data.User{ID: 2, Username: "bob", Email: "b@x.io", PasswordHash: "x", Role: "employee"})
	db.Create(&data.User{ID: 9, Username: "root", Email: "r@x.io", PasswordHash: "x", Role: "admin"})
	db.Create(&data.ProductSKU{Platform: data.RechargePlatform, SKU: "gpt-plus-month", Name: "Plus", PriceCNY: 149, Enabled: true})
	s := &PaymentService{DB: db, DisableBackground: true}
	mux := http.NewServeMux()
	s.RegisterRoutes(mux)
	return s, mux
}

func enableEpay(t *testing.T, s *PaymentService) {
	t.Helper()
	err := applySettingsUpdate(s.DB, settingsUpdate{
		Global: &GlobalSettings{CnyPerUsd: 7.2, MinAmountCny: 1, MaxAmountCny: 1000, OrderTTLMinutes: 30},
		Providers: map[string]ProviderSettings{ProviderEpay: {Enabled: true, Fields: map[string]string{
			"apiUrl": "https://pay.example.com", "pid": "1001", "merchantKey": "k3y", "types": "alipay,wxpay",
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func asUser(r *http.Request, uid int64, role string) *http.Request {
	ctx := context.WithValue(r.Context(), mw.CtxUserID, uid)
	if role != "" {
		ctx = context.WithValue(ctx, mw.CtxRole, role)
	}
	return r.WithContext(ctx)
}

type envelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"message"`
	Data json.RawMessage `json:"data"`
}

func call(t *testing.T, mux *http.ServeMux, method, path string, body interface{}, uid int64, role string) (envelope, *httptest.ResponseRecorder) {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	if uid > 0 {
		req = asUser(req, uid, role)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var env envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return env, rec
}

func createOrder(t *testing.T, mux *http.ServeMux, uid int64, body map[string]interface{}) data.PaymentOrder {
	t.Helper()
	env, _ := call(t, mux, "POST", "/api/v1/payment/orders", body, uid, "")
	if env.Code != 200 {
		t.Fatalf("create order failed: %d %s", env.Code, env.Msg)
	}
	var o data.PaymentOrder
	if err := json.Unmarshal(env.Data, &o); err != nil {
		t.Fatal(err)
	}
	return o
}

func epayNotify(mux *http.ServeMux, orderNo, money string, key string) *httptest.ResponseRecorder {
	n := map[string]string{"pid": "1001", "trade_no": "TRADE1", "out_trade_no": orderNo, "type": "alipay", "name": "x", "money": money, "trade_status": "TRADE_SUCCESS", "sign_type": "MD5"}
	n["sign"] = epaySign(n, key)
	v := url.Values{}
	for k, val := range n {
		v.Set(k, val)
	}
	req := httptest.NewRequest("GET", "/api/v1/payment/notify/epay?"+v.Encode(), nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func balanceOf(s *PaymentService, uid int64) (float64, int64) {
	var acc data.BillingAccount
	s.DB.Where("user_id = ?", uid).First(&acc)
	var n int64
	s.DB.Model(&data.QuotaLedger{}).Where("user_id = ? AND kind = ?", uid, "payment_topup").Count(&n)
	return acc.Balance, n
}

func TestMethodsHidesUnconfiguredProviders(t *testing.T) {
	s, mux := newTestService(t)
	env, _ := call(t, mux, "GET", "/api/v1/payment/methods", nil, 1, "")
	var m struct{ Methods []methodView }
	_ = json.Unmarshal(env.Data, &m)
	if len(m.Methods) != 0 {
		t.Fatalf("expected none, got %v", m.Methods)
	}
	// enabled but missing required fields -> still hidden
	_ = applySettingsUpdate(s.DB, settingsUpdate{Providers: map[string]ProviderSettings{
		ProviderStripe: {Enabled: true, Fields: map[string]string{"secretKey": "sk"}},
	}})
	env, _ = call(t, mux, "GET", "/api/v1/payment/methods", nil, 1, "")
	_ = json.Unmarshal(env.Data, &m)
	if len(m.Methods) != 0 {
		t.Fatalf("incomplete stripe visible: %v", m.Methods)
	}
	enableEpay(t, s)
	env, _ = call(t, mux, "GET", "/api/v1/payment/methods", nil, 1, "")
	_ = json.Unmarshal(env.Data, &m)
	if len(m.Methods) != 1 || m.Methods[0].Provider != "epay" || len(m.Methods[0].Channels) != 2 {
		t.Fatalf("unexpected %v", m.Methods)
	}
	// disabled -> hidden
	_ = applySettingsUpdate(s.DB, settingsUpdate{Providers: map[string]ProviderSettings{
		ProviderEpay: {Enabled: false, Fields: map[string]string{"apiUrl": "https://pay.example.com", "pid": "1001", "merchantKey": MaskedSecret}},
	}})
	env, _ = call(t, mux, "GET", "/api/v1/payment/methods", nil, 1, "")
	_ = json.Unmarshal(env.Data, &m)
	if len(m.Methods) != 0 {
		t.Fatalf("disabled visible: %v", m.Methods)
	}
	// unauthenticated
	if _, rec := call(t, mux, "GET", "/api/v1/payment/methods", nil, 0, ""); rec.Code != 401 {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestCreateOrderRejectsBadInput(t *testing.T) {
	s, mux := newTestService(t)
	enableEpay(t, s)
	cases := []map[string]interface{}{
		{"provider": "epay", "channel": "alipay", "purpose": "balance_topup", "amount": 0.5},
		{"provider": "epay", "channel": "alipay", "purpose": "balance_topup", "amount": 999999},
		{"provider": "epay", "channel": "alipay", "purpose": "balance_topup", "amount": -5},
		{"provider": "epay", "channel": "bogus", "purpose": "balance_topup", "amount": 10},
		{"provider": "stripe", "purpose": "balance_topup", "amount": 10}, // not configured
		{"provider": "epay", "channel": "alipay", "purpose": "weird", "amount": 10},
		{"provider": "epay", "channel": "alipay", "purpose": "sku_order", "sku": "nope"},
		{"provider": "epay", "channel": "alipay", "purpose": "sku_order", "sku": "gpt-plus-month", "quantity": 99},
	}
	for i, c := range cases {
		env, _ := call(t, mux, "POST", "/api/v1/payment/orders", c, 1, "")
		if env.Code == 200 {
			t.Fatalf("case %d should fail: %v", i, c)
		}
	}
	var n int64
	s.DB.Model(&data.PaymentOrder{}).Count(&n)
	if n != 0 {
		t.Fatalf("rejected requests created %d orders", n)
	}
}

func TestTopupNotifyIsIdempotent(t *testing.T) {
	s, mux := newTestService(t)
	enableEpay(t, s)
	o := createOrder(t, mux, 1, map[string]interface{}{"provider": "epay", "channel": "alipay", "purpose": "balance_topup", "amount": 72})
	if o.Status != "pending" || o.AmountCNY != 72 || o.CreditUSD != 10 || !strings.Contains(o.PayURL, "submit.php") {
		t.Fatalf("unexpected order %+v", o)
	}

	for i := 0; i < 3; i++ {
		rec := epayNotify(mux, o.OrderNo, "72.00", "k3y")
		if rec.Body.String() != "success" {
			t.Fatalf("notify %d ack = %q", i, rec.Body.String())
		}
	}
	bal, ledger := balanceOf(s, 1)
	if bal != 10 || ledger != 1 {
		t.Fatalf("balance=%v ledgerRows=%d, want 10 and 1", bal, ledger)
	}
	var pool data.PoolAccount
	s.DB.First(&pool, 1)
	if pool.TotalBudget != 10 || pool.Allocated != 10 {
		t.Fatalf("pool %+v", pool)
	}
	var got data.PaymentOrder
	s.DB.First(&got, o.ID)
	if got.Status != "paid" || got.ProviderTradeNo != "TRADE1" || got.PaidAt == nil {
		t.Fatalf("order %+v", got)
	}
	// manual mark-paid after paid is a no-op
	env, _ := call(t, mux, "POST", "/api/v1/admin/payment/orders/"+o.OrderNo+"/mark-paid", nil, 9, "admin")
	if env.Code != 200 {
		t.Fatalf("mark-paid: %s", env.Msg)
	}
	if bal, ledger = balanceOf(s, 1); bal != 10 || ledger != 1 {
		t.Fatalf("mark-paid double credited: %v %d", bal, ledger)
	}
}

func TestSettleDirectIsExactlyOnce(t *testing.T) {
	s, mux := newTestService(t)
	enableEpay(t, s)
	o := createOrder(t, mux, 1, map[string]interface{}{"provider": "epay", "channel": "wxpay", "purpose": "balance_topup", "amount": 36})
	first, err := s.Settle(o.OrderNo, "T", "raw")
	if err != nil || !first.Credited {
		t.Fatalf("first settle: %+v %v", first, err)
	}
	for i := 0; i < 5; i++ {
		r, err := s.Settle(o.OrderNo, "T", "raw")
		if err != nil || r.Credited {
			t.Fatalf("repeat settle credited again: %+v %v", r, err)
		}
	}
	if bal, n := balanceOf(s, 1); bal != 5 || n != 1 {
		t.Fatalf("bal=%v n=%d", bal, n)
	}
}

func TestAmountTamperingRejected(t *testing.T) {
	s, mux := newTestService(t)
	enableEpay(t, s)
	o := createOrder(t, mux, 1, map[string]interface{}{"provider": "epay", "channel": "alipay", "purpose": "balance_topup", "amount": 720})
	// Validly signed notification that pays far less than the order.
	rec := epayNotify(mux, o.OrderNo, "0.01", "k3y")
	if rec.Body.String() == "success" || rec.Code == 200 {
		t.Fatalf("underpayment acked: %d %q", rec.Code, rec.Body.String())
	}
	// Bad signature (wrong key) with the right amount.
	rec = epayNotify(mux, o.OrderNo, "720.00", "attacker-key")
	if rec.Body.String() == "success" {
		t.Fatal("forged signature acked")
	}
	if bal, n := balanceOf(s, 1); bal != 0 || n != 0 {
		t.Fatalf("credited despite tampering: %v %d", bal, n)
	}
	var got data.PaymentOrder
	s.DB.First(&got, o.ID)
	if got.Status != "pending" {
		t.Fatalf("status %s", got.Status)
	}
	// Legit notification afterwards still works.
	if rec = epayNotify(mux, o.OrderNo, "720.00", "k3y"); rec.Body.String() != "success" {
		t.Fatalf("legit notify rejected: %q", rec.Body.String())
	}
	if bal, _ := balanceOf(s, 1); bal != 100 {
		t.Fatalf("balance %v", bal)
	}
}

func TestSKUOrderServerSidePriceAndSingleFulfilment(t *testing.T) {
	s, mux := newTestService(t)
	enableEpay(t, s)
	// client-supplied amount must be ignored for SKU orders
	o := createOrder(t, mux, 1, map[string]interface{}{
		"provider": "epay", "channel": "alipay", "purpose": "sku_order", "sku": "gpt-plus-month", "quantity": 2, "amount": 0.01,
	})
	if o.AmountCNY != 298 || o.CreditUSD != 0 || o.SKU != "gpt-plus-month" {
		t.Fatalf("price not server-side: %+v", o)
	}
	if rec := epayNotify(mux, o.OrderNo, "0.01", "k3y"); rec.Body.String() == "success" {
		t.Fatal("underpaid SKU acked")
	}
	var n int64
	s.DB.Model(&data.ExternalOrder{}).Count(&n)
	if n != 0 {
		t.Fatal("external order created before payment")
	}
	for i := 0; i < 3; i++ {
		if rec := epayNotify(mux, o.OrderNo, "298.00", "k3y"); rec.Body.String() != "success" {
			t.Fatalf("notify %d: %q", i, rec.Body.String())
		}
	}
	var ext []data.ExternalOrder
	s.DB.Find(&ext)
	if len(ext) != 1 || ext[0].Status != "pending" || ext[0].Quantity != 2 || ext[0].Amount != 298 || *ext[0].UserID != 1 {
		t.Fatalf("external orders: %+v", ext)
	}
	var got data.PaymentOrder
	s.DB.First(&got, o.ID)
	if got.SKUOrderID == nil || *got.SKUOrderID != ext[0].ID || got.Status != "paid" {
		t.Fatalf("link %+v", got)
	}
	if bal, _ := balanceOf(s, 1); bal != 0 {
		t.Fatal("SKU purchase must not credit balance")
	}
}

func TestOrderOwnershipAndPolling(t *testing.T) {
	s, mux := newTestService(t)
	enableEpay(t, s)
	o := createOrder(t, mux, 1, map[string]interface{}{"provider": "epay", "channel": "alipay", "purpose": "balance_topup", "amount": 10})
	if env, _ := call(t, mux, "GET", "/api/v1/payment/orders/"+o.OrderNo, nil, 2, ""); env.Code == 200 {
		t.Fatal("other user can read order")
	}
	env, _ := call(t, mux, "GET", "/api/v1/payment/orders/"+o.OrderNo, nil, 1, "")
	var got data.PaymentOrder
	_ = json.Unmarshal(env.Data, &got)
	if env.Code != 200 || got.OrderNo != o.OrderNo || got.Status != "pending" {
		t.Fatalf("%+v", env)
	}
	if strings.Contains(string(env.Data), "rawNotify") {
		t.Fatal("rawNotify leaked to user")
	}
	env, _ = call(t, mux, "GET", "/api/v1/payment/orders/mine", nil, 1, "")
	var mine []data.PaymentOrder
	_ = json.Unmarshal(env.Data, &mine)
	if len(mine) != 1 {
		t.Fatalf("mine=%d", len(mine))
	}
	// expiry is applied lazily on poll
	s.DB.Model(&data.PaymentOrder{}).Where("id = ?", o.ID).Update("expires_at", time.Now().Add(-time.Minute))
	env, _ = call(t, mux, "GET", "/api/v1/payment/orders/"+o.OrderNo, nil, 1, "")
	_ = json.Unmarshal(env.Data, &got)
	if got.Status != "expired" {
		t.Fatalf("status %s", got.Status)
	}
	// a late (but valid) payment of an expired order is still credited once
	if rec := epayNotify(mux, o.OrderNo, "10.00", "k3y"); rec.Body.String() != "success" {
		t.Fatalf("late notify: %q", rec.Body.String())
	}
	if bal, n := balanceOf(s, 1); n != 1 || bal <= 0 {
		t.Fatalf("late credit %v %d", bal, n)
	}
}

func TestAdminSettingsMaskingAndAuthz(t *testing.T) {
	s, mux := newTestService(t)
	// non-admin blocked
	if env, _ := call(t, mux, "GET", "/api/v1/admin/payment/settings", nil, 1, "employee"); env.Code == 200 {
		t.Fatal("employee read settings")
	}
	if env, _ := call(t, mux, "PUT", "/api/v1/admin/payment/settings", map[string]interface{}{}, 1, "employee"); env.Code == 200 {
		t.Fatal("employee wrote settings")
	}
	enableEpay(t, s)
	env, _ := call(t, mux, "GET", "/api/v1/admin/payment/settings", nil, 9, "admin")
	if env.Code != 200 {
		t.Fatal(env.Msg)
	}
	if strings.Contains(string(env.Data), "k3y") {
		t.Fatal("secret leaked in GET")
	}
	if !strings.Contains(string(env.Data), MaskedSecret) {
		t.Fatal("expected masked secret")
	}
	// round-trip masked value keeps the old secret
	_, _ = call(t, mux, "PUT", "/api/v1/admin/payment/settings", map[string]interface{}{
		"providers": map[string]interface{}{"epay": map[string]interface{}{
			"enabled": true, "fields": map[string]string{"apiUrl": "https://pay2.example.com", "pid": "1001", "merchantKey": MaskedSecret},
		}},
	}, 9, "admin")
	ps := loadProvider(s.DB, ProviderEpay)
	if ps.Fields["merchantKey"] != "k3y" || ps.Fields["apiUrl"] != "https://pay2.example.com" {
		t.Fatalf("fields %v", ps.Fields)
	}
	// invalid option rejected
	env, _ = call(t, mux, "PUT", "/api/v1/admin/payment/settings", map[string]interface{}{
		"providers": map[string]interface{}{"stripe": map[string]interface{}{"enabled": true, "fields": map[string]string{"currency": "eur"}}},
	}, 9, "admin")
	if env.Code == 200 {
		t.Fatal("invalid currency accepted")
	}
	// explicit clear works
	_, _ = call(t, mux, "PUT", "/api/v1/admin/payment/settings", map[string]interface{}{
		"providers": map[string]interface{}{"epay": map[string]interface{}{"enabled": true, "fields": map[string]string{"merchantKey": ""}}},
	}, 9, "admin")
	if loadProvider(s.DB, ProviderEpay).Fields["merchantKey"] != "" {
		t.Fatal("clear failed")
	}
}

func TestAdminListAndManualMarkPaid(t *testing.T) {
	s, mux := newTestService(t)
	enableEpay(t, s)
	o := createOrder(t, mux, 1, map[string]interface{}{"provider": "epay", "channel": "alipay", "purpose": "balance_topup", "amount": 36})
	if env, _ := call(t, mux, "POST", "/api/v1/admin/payment/orders/"+o.OrderNo+"/mark-paid", nil, 1, "employee"); env.Code == 200 {
		t.Fatal("employee marked paid")
	}
	env, _ := call(t, mux, "GET", "/api/v1/admin/payment/orders?pageNum=1&pageSize=10", nil, 9, "admin")
	var page struct {
		Total int64
		List  []adminOrderDTO
	}
	_ = json.Unmarshal(env.Data, &page)
	if page.Total != 1 || len(page.List) != 1 || page.List[0].Username != "alice" {
		t.Fatalf("%+v", page)
	}
	env, _ = call(t, mux, "POST", "/api/v1/admin/payment/orders/"+o.OrderNo+"/mark-paid", nil, 9, "admin")
	if env.Code != 200 {
		t.Fatal(env.Msg)
	}
	if bal, n := balanceOf(s, 1); bal != 5 || n != 1 {
		t.Fatalf("%v %d", bal, n)
	}
	if env, _ = call(t, mux, "POST", "/api/v1/admin/payment/orders/NOPE/mark-paid", nil, 9, "admin"); env.Code == 200 {
		t.Fatal("unknown order marked")
	}
}

func TestNotifyUnknownProviderAndPublicAccess(t *testing.T) {
	_, mux := newTestService(t)
	// no auth context at all: route must be reachable (404 for unconfigured provider, not 401)
	req := httptest.NewRequest("POST", "/api/v1/payment/notify/stripe", strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Fatalf("code %d", rec.Code)
	}
	req = httptest.NewRequest("POST", "/api/v1/payment/notify/doesnotexist", strings.NewReader("{}"))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Fatalf("code %d", rec.Code)
	}
}

func TestStripeEndToEndWebhookCreditsOnce(t *testing.T) {
	s, mux := newTestService(t)
	stripeAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"cs_1","url":"https://checkout.stripe.com/pay/cs_1"}`))
	}))
	defer stripeAPI.Close()
	now := time.Unix(1_700_000_000, 0)
	s.Deps = &Deps{Now: func() time.Time { return now }}
	_ = applySettingsUpdate(s.DB, settingsUpdate{Providers: map[string]ProviderSettings{
		ProviderStripe: {Enabled: true, Fields: map[string]string{"secretKey": "sk", "webhookSecret": "whsec", "currency": "usd"}},
	}})
	// Point the adapter at the fake API by swapping the HTTP client transport.
	s.Deps.HTTP = &http.Client{Transport: rewriteTransport{target: stripeAPI.URL}}
	o := createOrder(t, mux, 1, map[string]interface{}{"provider": "stripe", "purpose": "balance_topup", "amount": 72})
	if o.PayURL == "" || o.Currency != "USD" || o.PayAmount != 10 {
		t.Fatalf("order %+v", o)
	}
	send := func(body []byte, sig string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/v1/payment/notify/stripe", bytes.NewReader(body))
		req.Header.Set("Stripe-Signature", sig)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	good := stripeEvent("checkout.session.completed", o.OrderNo, "paid", 1000)
	sig := "t=1700000000,v1=" + stripeSign("whsec", 1_700_000_000, good)
	if rec := send(good, "t=1700000000,v1=bad"); rec.Code != 400 {
		t.Fatalf("bad sig code %d", rec.Code)
	}
	// underpaid event with valid signature
	cheap := stripeEvent("checkout.session.completed", o.OrderNo, "paid", 100)
	if rec := send(cheap, "t=1700000000,v1="+stripeSign("whsec", 1_700_000_000, cheap)); rec.Code != 400 {
		t.Fatalf("underpaid code %d", rec.Code)
	}
	if bal, _ := balanceOf(s, 1); bal != 0 {
		t.Fatal("credited on bad events")
	}
	for i := 0; i < 3; i++ {
		if rec := send(good, sig); rec.Code != 200 {
			t.Fatalf("webhook %d code %d", i, rec.Code)
		}
	}
	if bal, n := balanceOf(s, 1); bal != 10 || n != 1 {
		t.Fatalf("bal=%v n=%d", bal, n)
	}
}

// rewriteTransport redirects every request to a test server.
type rewriteTransport struct{ target string }

func (rt rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	u, _ := url.Parse(rt.target)
	r2 := r.Clone(r.Context())
	r2.URL.Scheme, r2.URL.Host = u.Scheme, u.Host
	return http.DefaultTransport.RoundTrip(r2)
}

func TestUSDTPollerSettlesMatchingTransferOnce(t *testing.T) {
	s, mux := newTestService(t)
	var transfers atomic.Value
	transfers.Store("[]")
	tron := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"data":%s}`, transfers.Load().(string))
	}))
	defer tron.Close()
	_ = applySettingsUpdate(s.DB, settingsUpdate{
		Global: &GlobalSettings{CnyPerUsd: 7.2, MinAmountCny: 1, MaxAmountCny: 1000, OrderTTLMinutes: 30},
		Providers: map[string]ProviderSettings{ProviderUSDT: {Enabled: true, Fields: map[string]string{
			"mode": "trongrid", "address": "TADDR", "tronGridUrl": tron.URL,
		}}},
	})
	o1 := createOrder(t, mux, 1, map[string]interface{}{"provider": "usdt", "purpose": "balance_topup", "amount": 72})
	o2 := createOrder(t, mux, 2, map[string]interface{}{"provider": "usdt", "purpose": "balance_topup", "amount": 72})
	if o1.PayAddress != "TADDR" || o1.PayAmount <= 10 || o1.PayAmount >= 10.1 || o1.PayAmount == o2.PayAmount {
		t.Fatalf("amounts not unique: %v %v", o1.PayAmount, o2.PayAmount)
	}
	ctx := context.Background()

	s.Sweep(ctx)
	if bal, _ := balanceOf(s, 1); bal != 0 {
		t.Fatal("credited without transfer")
	}
	// transfer for order1 only (wrong amount transfer for nobody ignored)
	transfers.Store(fmt.Sprintf(`[
	  {"transaction_id":"txA","block_timestamp":%d,"to":"TADDR","type":"Transfer","value":"%d","token_info":{"decimals":6}},
	  {"transaction_id":"txZ","block_timestamp":%d,"to":"TADDR","type":"Transfer","value":"10000000","token_info":{"decimals":6}}]`,
		time.Now().UnixMilli()+1000, usdtMicro(o1.PayAmount), time.Now().UnixMilli()+1000))
	s.Sweep(ctx)
	s.Sweep(ctx)
	if bal, n := balanceOf(s, 1); bal != 10 || n != 1 {
		t.Fatalf("user1 bal=%v n=%d", bal, n)
	}
	if bal, _ := balanceOf(s, 2); bal != 0 {
		t.Fatalf("user2 credited %v", bal)
	}
	var got data.PaymentOrder
	s.DB.First(&got, o1.ID)
	if got.Status != "paid" || got.ProviderTradeNo != "txA" {
		t.Fatalf("%+v", got)
	}
	// expiry sweep
	s.DB.Model(&data.PaymentOrder{}).Where("id = ?", o2.ID).Update("expires_at", time.Now().Add(-time.Second))
	s.Sweep(ctx)
	var got2 data.PaymentOrder
	s.DB.First(&got2, o2.ID)
	if got2.Status != "expired" {
		t.Fatalf("o2 status %s", got2.Status)
	}
}

func TestConcurrentSettleCreditsOnce(t *testing.T) {
	s, mux := newTestService(t)
	enableEpay(t, s)
	o := createOrder(t, mux, 1, map[string]interface{}{"provider": "epay", "channel": "alipay", "purpose": "balance_topup", "amount": 72})
	const n = 8
	credited := make(chan bool, n)
	for i := 0; i < n; i++ {
		go func() {
			r, err := s.Settle(o.OrderNo, "T", "raw")
			credited <- err == nil && r.Credited
		}()
	}
	count := 0
	for i := 0; i < n; i++ {
		if <-credited {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("credited %d times, want 1", count)
	}
	if bal, rows := balanceOf(s, 1); bal != 10 || rows != 1 {
		t.Fatalf("bal=%v rows=%d", bal, rows)
	}
}
