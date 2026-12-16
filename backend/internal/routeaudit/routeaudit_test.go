// Package routeaudit is a regression guard: every HTTP route registered under backend/app must
// reject anonymous callers (401) unless it is explicitly listed in publicRoutes.
//
// History: v0.3.0 shipped with sessions, MCP, provider keys and /billing/usage reachable without
// any credentials. New routes are therefore deny-by-default here; adding a public route requires
// a conscious edit to publicRoutes in review.
package routeaudit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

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
	support "github.com/ai-dashboad/ai-panel/backend/app/support/service"
	sysdict "github.com/ai-dashboad/ai-panel/backend/app/sysdict/service"
	system "github.com/ai-dashboad/ai-panel/backend/app/system"
	user "github.com/ai-dashboad/ai-panel/backend/app/user/service"
	"github.com/ai-dashboad/ai-panel/backend/pkg/auth"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// publicRoutes may be called anonymously on purpose. Keep this list short and justified.
var publicRoutes = map[string]string{
	// auth entry points
	"POST /api/v1/auth/login":    "login",
	"POST /api/v1/auth/register": "signup",
	"POST /api/v1/auth/logout":   "stateless logout",
	// auth-core: capability discovery, second factor, password reset (all rate limited / token gated)
	"GET /api/v1/auth/config":           "auth-core: login page capability discovery (no secrets)",
	"POST /api/v1/auth/mfa/verify":      "auth-core: needs a signed 5-minute mfaToken, throttled like passwords",
	"POST /api/v1/auth/password/forgot": "auth-core: always {ok:true}, rate limited per IP + e-mail, optional captcha",
	"POST /api/v1/auth/password/reset":  "auth-core: needs the single-use e-mail reset token (SHA-256 stored)",
	// auth-alt: alternative sign-in entry points. Each is gated by a server-side secret
	// (WebAuthn challenge + signature, QR pollToken, OAuth signed state cookie) and rate limited.
	"POST /api/v1/auth/passkey/login/begin":      "passkey login: issues a challenge, rate limited, decoy for unknown users",
	"POST /api/v1/auth/passkey/login/finish":     "passkey login: single-use challenge + authenticator signature",
	"POST /api/v1/auth/qr/create":                "QR login: requester creates a code (rate limited per IP)",
	"GET /api/v1/auth/qr/status":                 "QR login: poll with code + secret pollToken",
	"GET /api/v1/auth/oauth/{provider}/start":    "OAuth: browser redirect to the provider",
	"GET /api/v1/auth/oauth/{provider}/callback": "OAuth: provider redirect back, state cookie + single-use state row",
	// support: both are gated by a server-side secret and rate limited (see app/support/service)
	"POST /api/v1/support/telegram/webhook":     "support: Telegram secret_token header, constant-time compared; 403 otherwise",
	"POST /api/v1/support/discord/interactions": "support: Discord Ed25519 interaction signature; 401 otherwise",
	"POST /api/v1/support/chatwoot/webhook":     "support: Chatwoot→Panel webhook (optional HMAC); used by Discord relay",
	"GET /api/v1/support/context":               "support: Chatwoot Dashboard App, admin-generated key, constant-time compared, 403 otherwise",
	// public catalog / pricing page
	"GET /api/v1/models":              "public model catalog",
	"GET /api/v1/models/{modelId}":    "public model detail",
	"GET /api/v1/model-groups":        "public pricing groups",
	"GET /api/v1/model-groups/{code}": "public pricing group detail",
	"GET /api/v1/recharge/skus":       "public pricing page",
	"GET /api/v1/stats/models/health": "public status page",
	"GET /api/v1/system/mode":         "public deployment mode (login page banner)",
	"GET /api/v1/system/version":      "public version info",
	// OpenAI/Anthropic compatible data plane: authenticated by the Panel API key, not a JWT
	"GET /api/v1/models/openai": "key auth",
	"GET /v1/models":            "key auth",
}

// dataPlanePrefixes are authenticated by Panel API key inside the handler (invalid key => 401).
var dataPlanePrefixes = []string{"/v1/", "/api/v1/chat/", "/api/v1/responses", "/api/v1/messages", "/api/v1/completions", "/api/v1/embeddings", "/api/v1/images", "/api/v1/audio", "/api/v1/rerank", "/api/v1/moderations"}

// webhookPrefixes are authenticated by provider signatures inside the handler.
var webhookPrefixes = []string{"/api/v1/payment/notify/", "/api/v1/payment/webhook", "/api/v1/webhooks/"}

var routeRe = regexp.MustCompile(`^(GET|POST|PUT|PATCH|DELETE) (/\S*)$`)

func collectRoutes(t *testing.T) []string {
	t.Helper()
	var routes []string
	seen := map[string]bool{}
	root := filepath.Join("..", "..", "app")
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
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
			if routeRe.MatchString(pat) && !seen[pat] {
				seen[pat] = true
				routes = append(routes, pat)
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

func isExempt(pattern string) bool {
	if _, ok := publicRoutes[pattern]; ok {
		return true
	}
	path := routeRe.FindStringSubmatch(pattern)[2]
	for _, p := range append(append([]string{}, dataPlanePrefixes...), webhookPrefixes...) {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

func TestAnonymousRequestsAreRejected(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"),
		&gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	jwt := auth.NewManager("routeaudit-secret", 1)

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
	(&sysdict.SysDictService{DB: db}).RegisterRoutes(mux)
	(&delivery.DeliveryService{DB: db}).RegisterRoutes(mux)
	(&recharge.RechargeService{DB: db}).RegisterRoutes(mux)
	(&payment.PaymentService{DB: db}).RegisterRoutes(mux)
	(&subscription.SubscriptionService{DB: db}).RegisterRoutes(mux)
	(&support.SupportService{DB: db, DisableSubscribe: true}).RegisterRoutes(mux)
	(&system.SettingsService{DB: db}).RegisterRoutes(mux)
	system.NewDemoInfoService().RegisterRoutes(mux)
	system.NewVersionService(db, system.BuildInfo{Version: "test"}).RegisterRoutes(mux)

	routes := collectRoutes(t)
	if len(routes) < 100 {
		t.Fatalf("route discovery found only %d routes; parser broken?", len(routes))
	}
	pathParam := regexp.MustCompile(`\{[^}]+\}`)
	checked := 0
	for _, pat := range routes {
		if isExempt(pat) {
			continue
		}
		m := routeRe.FindStringSubmatch(pat)
		path := pathParam.ReplaceAllString(m[2], "1")
		req := httptest.NewRequest(m[1], path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		// a client-supplied identity header must never grant access
		req.Header.Set("X-User-ID", "1")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		body := rec.Body.String()
		rejected := rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden ||
			strings.Contains(body, `"code":401`) || strings.Contains(body, `"code":403`)
		if !rejected {
			t.Errorf("%s answered anonymous request with %d %.80s (add auth, or list it in publicRoutes with a reason)", pat, rec.Code, strings.TrimSpace(body))
		}
		checked++
	}
	t.Logf("audited %d protected routes of %d total", checked, len(routes))
}

// The upgrade endpoints drive docker via the updater; they must stay discovered by the audit
// above (never exempt) so an anonymous caller can only ever see a 401.
func TestUpgradeRoutesAreAudited(t *testing.T) {
	routes := collectRoutes(t)
	for _, want := range []string{"POST /api/v1/admin/system/upgrade", "GET /api/v1/admin/system/upgrade/status"} {
		found := false
		for _, r := range routes {
			if r == want {
				found = true
			}
		}
		if !found {
			t.Errorf("route %q not discovered by the audit", want)
		}
		if isExempt(want) {
			t.Errorf("route %q must not be exempt from the anonymous-401 check", want)
		}
	}
}
