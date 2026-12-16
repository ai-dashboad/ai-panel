package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strings"
	"syscall"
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
	support "github.com/ai-dashboad/ai-panel/backend/app/support/service"
	sysdict "github.com/ai-dashboad/ai-panel/backend/app/sysdict/service"
	system "github.com/ai-dashboad/ai-panel/backend/app/system"
	user "github.com/ai-dashboad/ai-panel/backend/app/user/service"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/auth"
	"github.com/ai-dashboad/ai-panel/backend/pkg/bootstrap"
	"github.com/ai-dashboad/ai-panel/backend/pkg/cluster"
	"github.com/ai-dashboad/ai-panel/backend/pkg/demo"
	"github.com/ai-dashboad/ai-panel/backend/pkg/keypool"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/observability"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"github.com/go-kratos/kratos/v2"
	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

// All-in-one Kratos HTTP server: API gateway + SPA console.
func main() {
	if code, handled := runCLI(os.Args[1:], os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}
	logger := log.With(log.NewStdLogger(os.Stdout), "ts", log.DefaultTimestamp, "caller", log.DefaultCaller)
	helper := log.NewHelper(logger)

	flushOTel, err := observability.Init("gateway")
	if err != nil {
		helper.Errorf("otel init: %v", err)
	}
	defer flushOTel()

	db, err := data.Open()
	if err != nil {
		helper.Fatal(err)
	}
	if err := data.SeedIfEmpty(db); err != nil {
		helper.Fatal(err)
	}
	data.InstallModelcapsStore(db)
	if !demo.Enabled() {
		data.InitUpstreamSecrets(db) // encrypt plaintext provider keys at rest (idempotent)
	}
	if demo.Enabled() {
		// Public read-only demo: populated dataset relative to now, re-seeded on a timer.
		if err := data.ApplyDemoModeSeed(db); err != nil {
			helper.Fatal(err)
		}
		data.StartDemoResetLoop(db, demo.ResetInterval())
	}

	jwtSecret, err := resolveJWTSecret(helper)
	if err != nil {
		helper.Fatal(err)
	}
	jwtMgr := auth.NewManager(jwtSecret, 72)

	// Shared limiter / key-pool state when AI_PANEL_REDIS_URL is set; otherwise nothing changes (in-memory, single node).
	clusterRT, err := cluster.InstallFromEnv()
	if err != nil {
		helper.Fatal(err)
	}
	defer clusterRT.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /api/v1/public/observability", func(w http.ResponseWriter, r *http.Request) {
		response.WriteOK(w, observability.PublicConfigJSON())
	})

	(&user.UserService{DB: db, JWT: jwtMgr}).RegisterRoutes(mux)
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
	(&support.SupportService{DB: db, DisableSubscribe: demo.Enabled()}).RegisterRoutes(mux) // demo: never send messages
	(&system.SettingsService{DB: db}).RegisterRoutes(mux)
	if !demo.Enabled() { // demo alerts are seeded data; never post webhooks
		admin.StartAlertTicker(db, 5*time.Minute)
		// active upstream health probes (opt-in per provider; console / AI_PANEL_HEALTH_INTERVAL). Never in demo.
		keypool.HealthIntervalFunc = func() (time.Duration, bool) { return system.HealthInterval(db) }
		keypool.StartHealthLoop(context.Background(), keypool.For(db))
	}
	stopHoldJanitor := billing.StartHoldJanitorDynamic(db, func() (time.Duration, time.Duration) {
		return system.HoldJanitorInterval(db), system.HoldMaxAge(db)
	})
	defer stopHoldJanitor()
	system.NewDemoInfoService().RegisterRoutes(mux)
	versionSvc := system.NewVersionService(db, system.BuildInfo{Version: version, Commit: commit, BuildDate: buildDate})
	versionSvc.RegisterRoutes(mux)
	versionSvc.Warm()

	webRoot := env("WEB_ROOT", "/app/web")
	spa := spaHandler(webRoot)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/v1/") || p == "/healthz" {
			http.NotFound(w, r)
			return
		}
		spa.ServeHTTP(w, r)
	})

	var handler http.Handler = mux
	if demo.Enabled() {
		// Read-only guard + sandboxed chat mock: no upstream call can ever happen in demo mode.
		handler = demo.ReadOnly(demo.Options{})(handler)
	}
	handler = mw.JWTOptional(jwtMgr, db)(handler)
	handler = observability.Capture5xxMiddleware(handler)
	handler = observability.RecoverMiddleware(handler)
	handler = observability.TracingMiddleware(handler)
	handler = mw.RequestID(handler)
	handler = mw.CORS(handler)

	addr := env("HTTP_ADDR", ":8080")
	// Kratos' Timeout() puts a deadline on every request context, which would kill SSE
	// streams after 120s. Disable it and apply the same 120s deadline ourselves to
	// everything except the LLM endpoints, which bound upstream calls themselves
	// (header timeout, idle timeout, non-stream total timeout; see dispatch.Timeouts).
	handler = withDefaultDeadline(handler, 120*time.Second)
	httpSrv := khttp.NewServer(khttp.Address(addr), khttp.Timeout(0))
	httpSrv.HandlePrefix("/", handler)
	// No ReadTimeout/WriteTimeout on purpose: both would cut long-lived streams.
	httpSrv.Server.ReadHeaderTimeout = 15 * time.Second
	httpSrv.Server.IdleTimeout = 120 * time.Second

	app := kratos.New(
		kratos.Name("ai-panel-gateway"),
		kratos.Version(version),
		kratos.Logger(logger),
		kratos.Server(httpSrv),
	)

	helper.Infof("AI Panel Gateway listening on %s (web=%s)", addr, webRoot)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := app.Run(); err != nil {
		helper.Fatal(err)
	}
	<-ctx.Done()
	fmt.Println("shutting down")
}

// withDefaultDeadline bounds ordinary requests; streaming LLM endpoints are exempt.
func withDefaultDeadline(next http.Handler, d time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if dispatch.LongRunning(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), d)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// spaHandler serves the bundled UI. Caching rules matter for upgrades: index.html names the hashed bundles, so it
// must be revalidated on every load (otherwise a browser keeps showing the previous release after a deploy);
// files under /assets/ are content-hashed and can be cached for a year. Everything else (favicon, locales) is
// revalidated.
func spaHandler(webRoot string) http.Handler {
	index := filepath.Join(webRoot, "index.html")
	fileServer := http.FileServer(http.Dir(webRoot))
	serveIndex := func(w http.ResponseWriter, r *http.Request) {
		f, err := os.Open(index)
		if err != nil {
			http.Error(w, "UI not bundled; set WEB_ROOT or rebuild image with ai-panel-web dist", http.StatusNotFound)
			return
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			http.Error(w, "UI unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		// ServeContent (unlike ServeFile) never redirects /index.html to ./ and keeps If-Modified-Since working.
		http.ServeContent(w, r, "index.html", fi.ModTime(), f)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := path.Clean(r.URL.Path)
		if clean == "/" || clean == "/index.html" {
			serveIndex(w, r)
			return
		}
		full := filepath.Join(webRoot, filepath.FromSlash(clean))
		if fi, err := os.Stat(full); err == nil && !fi.IsDir() {
			if strings.HasPrefix(clean, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		serveIndex(w, r)
	})
}

func randomSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// resolveJWTSecret prefers env; empty/weak values are replaced by a volume-persisted secret
// under /data/secrets (Coolify one-click). Demo without JWT gets an ephemeral secret.
func resolveJWTSecret(helper *log.Helper) (string, error) {
	if demo.Enabled() && strings.TrimSpace(os.Getenv("JWT_SECRET")) == "" {
		helper.Warn("AI_PANEL_MODE=demo without JWT_SECRET: using an ephemeral random secret (sessions reset on restart)")
		return randomSecret(), nil
	}
	clearWeakSecret("JWT_SECRET")
	clearWeakSecret("AI_PANEL_SECRET_KEY")
	jwt, err := bootstrap.EnsureSecrets()
	if err != nil {
		// Local/dev without a writable data dir: fall back to a fixed-but-obvious default.
		if strings.TrimSpace(os.Getenv("JWT_SECRET")) == "" {
			helper.Warnf("bootstrap secrets unavailable (%v); using insecure local default — set JWT_SECRET for production", err)
			return "ai-panel-dev-secret-change-me", nil
		}
		return "", err
	}
	return jwt, nil
}

func clearWeakSecret(name string) {
	v := strings.TrimSpace(os.Getenv(name))
	switch v {
	case "", "change-me", "ai-panel-dev-secret-change-me":
		_ = os.Unsetenv(name)
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
