// Package dbtest holds cross-package database portability tests: the same application code is
// driven against SQLite and PostgreSQL and must answer identically.
package dbtest

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	admin "github.com/ai-dashboad/ai-panel/backend/app/admin/service"
	billing "github.com/ai-dashboad/ai-panel/backend/app/billing/service"
	channel "github.com/ai-dashboad/ai-panel/backend/app/channel/service"
	connect "github.com/ai-dashboad/ai-panel/backend/app/connect/service"
	delivery "github.com/ai-dashboad/ai-panel/backend/app/delivery/service"
	dispatch "github.com/ai-dashboad/ai-panel/backend/app/dispatch/service"
	key "github.com/ai-dashboad/ai-panel/backend/app/key/service"
	mcp "github.com/ai-dashboad/ai-panel/backend/app/mcp/service"
	model "github.com/ai-dashboad/ai-panel/backend/app/model/service"
	payment "github.com/ai-dashboad/ai-panel/backend/app/payment/service"
	prompt "github.com/ai-dashboad/ai-panel/backend/app/prompt/service"
	recharge "github.com/ai-dashboad/ai-panel/backend/app/recharge/service"
	routing "github.com/ai-dashboad/ai-panel/backend/app/routing/service"
	session "github.com/ai-dashboad/ai-panel/backend/app/session/service"
	skill "github.com/ai-dashboad/ai-panel/backend/app/skill/service"
	subscription "github.com/ai-dashboad/ai-panel/backend/app/subscription/service"
	user "github.com/ai-dashboad/ai-panel/backend/app/user/service"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"github.com/ai-dashboad/ai-panel/backend/pkg/auth"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"gorm.io/gorm"
)

func TestMain(m *testing.M) {
	// SQLite stores time.Time as text including the zone offset, so comparisons against "now"
	// are only exact when every value is UTC. Production containers run in UTC; make the test do too.
	time.Local = time.UTC
	os.Exit(testpg.Main(m))
}

// firstDiff reports the first place two decoded JSON values differ.
func firstDiff(path string, a, b interface{}) string {
	switch x := a.(type) {
	case map[string]interface{}:
		y, ok := b.(map[string]interface{})
		if !ok {
			return path + ": type differs"
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			yv, ok := y[k]
			if !ok {
				return path + "." + k + ": missing on postgres"
			}
			if d := firstDiff(path+"."+k, x[k], yv); d != "" {
				return d
			}
		}
		for k := range y {
			if _, ok := x[k]; !ok {
				return path + "." + k + ": missing on sqlite"
			}
		}
	case []interface{}:
		y, ok := b.([]interface{})
		if !ok || len(x) != len(y) {
			return fmt.Sprintf("%s: length %d vs %v", path, len(x), b)
		}
		for i := range x {
			if d := firstDiff(fmt.Sprintf("%s[%d]", path, i), x[i], y[i]); d != "" {
				return d
			}
		}
	default:
		if !reflect.DeepEqual(a, b) {
			return fmt.Sprintf("%s: sqlite=%v postgres=%v", path, a, b)
		}
	}
	return ""
}

var routeRe = regexp.MustCompile(`^GET (/\S*)$`)

// getRoutes finds every `HandleFunc("GET /...")` registered under backend/app.
func getRoutes(t *testing.T) []string {
	t.Helper()
	seen := map[string]bool{}
	var routes []string
	err := filepath.Walk(filepath.Join("..", "..", "app"), func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		f, perr := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if perr != nil {
			return perr
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "HandleFunc" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			pat, _ := strconv.Unquote(lit.Value)
			if m := routeRe.FindStringSubmatch(pat); m != nil && !seen[m[1]] {
				seen[m[1]] = true
				routes = append(routes, m[1])
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(routes)
	return routes
}

// dbErrorText matches driver error text leaking into a response body.
var dbErrorText = regexp.MustCompile(`SQLSTATE|no such (table|column)|syntax error at|does not exist|database is locked|operator does not exist`)

type outcome struct {
	HTTP int
	Code int
	Body interface{} // normalised JSON body
}

// normalize drops fields that legitimately differ between two runs/databases (clock, request ids,
// timestamps whose rendering depends on the server time zone, password/key hashes) and rounds
// floats, so what remains is the data the API computed from the database.
func normalize(v interface{}) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		out := map[string]interface{}{}
		for k, x := range t {
			lk := strings.ToLower(k)
			if lk == "timestamp" || lk == "uptimeseconds" || lk == "created" || lk == "requestid" || strings.HasSuffix(lk, "at") || strings.HasSuffix(lk, "time") ||
				strings.HasSuffix(lk, "hash") || lk == "keyprefix" || lk == "lastused" || lk == "recentstatuses" {
				continue
			}
			out[k] = normalize(x)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(t))
		for i, x := range t {
			out[i] = normalize(x)
		}
		return out
	case float64:
		return math.Round(t*1e6) / 1e6
	}
	return v
}

func buildMux(db *gorm.DB, jwt *auth.Manager) http.Handler {
	mux := http.NewServeMux()
	(&user.UserService{DB: db, JWT: jwt}).RegisterRoutes(mux)
	(&key.KeyService{DB: db}).RegisterRoutes(mux)
	(&connect.ConnectService{DB: db}).RegisterRoutes(mux)
	(&model.ModelService{DB: db}).RegisterRoutes(mux)
	(&billing.BillingService{DB: db}).RegisterRoutes(mux)
	(&channel.ProviderService{DB: db}).RegisterRoutes(mux)
	dispatch.NewChatService(db).RegisterRoutes(mux)
	(&mcp.MCPService{DB: db}).RegisterRoutes(mux)
	(&skill.SkillService{DB: db}).RegisterRoutes(mux)
	(&prompt.PromptService{DB: db}).RegisterRoutes(mux)
	(&session.SessionService{DB: db}).RegisterRoutes(mux)
	(&routing.RoutingService{DB: db}).RegisterRoutes(mux)
	(&admin.AdminService{DB: db}).RegisterRoutes(mux)
	(&delivery.DeliveryService{DB: db}).RegisterRoutes(mux)
	(&recharge.RechargeService{DB: db}).RegisterRoutes(mux)
	(&payment.PaymentService{DB: db}).RegisterRoutes(mux)
	(&subscription.SubscriptionService{DB: db}).RegisterRoutes(mux)
	return mw.JWTOptional(jwt, db)(mux)
}

// Every GET endpoint, called as an admin against a database full of demo data, must answer
// without a database error, and with the same HTTP status / envelope code on SQLite and
// PostgreSQL. This is what catches SQL that only one dialect accepts (boolean = integer, LIKE
// case sensitivity, reserved words, GROUP BY strictness, ...).
func TestEveryGETRouteBehavesTheSameOnSQLiteAndPostgres(t *testing.T) {
	routes := getRoutes(t)
	if len(routes) < 40 {
		t.Fatalf("route discovery found only %d GET routes", len(routes))
	}
	extra := []string{ // searches / filters that exercise LIKE and parameterised SQL
		"/api/v1/admin/billing/records?userId=2&page=1&pageSize=5",
		"/api/v1/delivery/orders?keyword=RC&status=pending",
		"/api/v1/admin/payment/orders?keyword=P&provider=epay",
		"/api/v1/stats/models/health?hours=24",
		"/api/v1/billing/daily?days=7&scope=all",
	}
	demoNow := time.Now()
	results := map[string]map[string]outcome{}
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		t.Setenv("AI_PANEL_ADMIN_PASSWORD", "initial-pass-1")
		if _, err := data.MigrateUp(context.Background(), db, data.MigrateOptions{Logf: func(string, ...any) {}}); err != nil {
			t.Fatal(err)
		}
		if err := data.SeedIfEmpty(db); err != nil {
			t.Fatal(err)
		}
		if _, err := data.ResetDemo(db, demoNow, 11); err != nil {
			t.Fatal(err)
		}
		jwt := auth.NewManager("dbtest-secret", 1)
		tok, _, _ := jwt.Issue(1, "admin", "admin")
		h := buildMux(db, jwt)
		got := map[string]outcome{}
		results[driver] = got

		paths := append([]string{}, extra...)
		for _, r := range routes {
			paths = append(paths, regexp.MustCompile(`\{[^}]+\}`).ReplaceAllString(r, "1"))
		}
		for _, p := range paths {
			req := httptest.NewRequest("GET", p, nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			body := rec.Body.String()
			var env struct {
				Code int `json:"code"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &env)
			if strings.HasPrefix(p, "/v1/") || strings.Contains(p, "/chat/") || strings.HasPrefix(p, "/api/v1/messages") {
				continue // data plane: Panel API key auth, not covered here
			}
			if rec.Code >= 500 || (env.Code >= 500 && env.Code < 600) || dbErrorText.MatchString(body) {
				t.Errorf("%s %s: http=%d code=%d body=%.200s", driver, p, rec.Code, env.Code, body)
			}
			var parsed interface{}
			_ = json.Unmarshal(rec.Body.Bytes(), &parsed)
			got[p] = outcome{rec.Code, env.Code, normalize(parsed)}
		}
		t.Logf("%s: %d GET requests", driver, len(got))
	})
	a, b := results["sqlite"], results["postgres"]
	if a == nil || b == nil {
		t.Skip("PostgreSQL not available; nothing to compare")
	}
	for p, oa := range a {
		ob, ok := b[p]
		if !ok || oa.HTTP != ob.HTTP || oa.Code != ob.Code {
			t.Errorf("GET %s differs: sqlite=%d/%d postgres=%+v", p, oa.HTTP, oa.Code, ob)
			continue
		}
		x, y := oa.Body, ob.Body
		if timeWindowed(p) {
			// the handler computes its window from time.Now() and the two databases are queried seconds
			// apart, so rows sitting right on the window edge can flip: compare structure, not values
			x, y = shape(x), shape(y)
		}
		if !reflect.DeepEqual(x, y) {
			t.Errorf("GET %s returns different data at %s", p, firstDiff("$", x, y))
		}
	}
}

// Case-insensitive keyword search returns the same rows everywhere.
func TestKeywordSearchIsCaseInsensitiveOnEveryDB(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		if _, err := data.MigrateUp(context.Background(), db, data.MigrateOptions{Logf: func(string, ...any) {}}); err != nil {
			t.Fatal(err)
		}
		for _, o := range []data.ExternalOrder{
			{Platform: "p", ExternalOrderID: "AbC-100%", BuyerNick: "Zoë", SKU: "sku_1", Status: "pending", CreatedAt: time.Now()},
			{Platform: "p", ExternalOrderID: "other", BuyerNick: "bob", SKU: "skuX1", Status: "pending", CreatedAt: time.Now()},
		} {
			o := o
			if err := db.Create(&o).Error; err != nil {
				t.Fatal(err)
			}
		}
		count := func(term string) int64 {
			var n int64
			data.WhereContains(db.Model(&data.ExternalOrder{}), term, "external_order_id", "buyer_nick", "sku").Count(&n)
			return n
		}
		for term, want := range map[string]int64{
			"abc": 1, "ABC-100": 1, "bob": 1, "BOB": 1, "100%": 1, "%": 1, // % is literal, not a wildcard
			"sku_1":   1, // _ is literal: must not also match "skuX1"
			"nomatch": 0, "": 2,
		} {
			if got := count(term); got != want {
				t.Errorf("%s: search %q = %d rows, want %d", driver, term, got, want)
			}
		}
	})
}

// timeWindowed reports whether a route aggregates over "now - N hours", which makes its numbers depend on
// the instant of the request.
func timeWindowed(path string) bool {
	return strings.HasPrefix(path, "/api/v1/stats/models/health")
}

// shape replaces every number (and null) with 0 so only keys, nesting and value kinds are compared.
func shape(v interface{}) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		out := map[string]interface{}{}
		for k, x := range t {
			out[k] = shape(x)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(t))
		for i, x := range t {
			out[i] = shape(x)
		}
		return out
	case float64, nil:
		return 0.0 // a window edge can also flip a metric between "no data" (null) and a number
	}
	return v
}
