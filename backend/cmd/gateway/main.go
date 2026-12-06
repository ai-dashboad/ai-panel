package main

import (
	"context"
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
	delivery "github.com/ai-dashboad/ai-panel/backend/app/delivery/service"
	dispatch "github.com/ai-dashboad/ai-panel/backend/app/dispatch/service"
	recharge "github.com/ai-dashboad/ai-panel/backend/app/recharge/service"
	subscription "github.com/ai-dashboad/ai-panel/backend/app/subscription/service"
	key "github.com/ai-dashboad/ai-panel/backend/app/key/service"
	mcp "github.com/ai-dashboad/ai-panel/backend/app/mcp/service"
	model "github.com/ai-dashboad/ai-panel/backend/app/model/service"
	prompt "github.com/ai-dashboad/ai-panel/backend/app/prompt/service"
	routing "github.com/ai-dashboad/ai-panel/backend/app/routing/service"
	session "github.com/ai-dashboad/ai-panel/backend/app/session/service"
	skill "github.com/ai-dashboad/ai-panel/backend/app/skill/service"
	user "github.com/ai-dashboad/ai-panel/backend/app/user/service"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/auth"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/observability"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"github.com/go-kratos/kratos/v2"
	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

// All-in-one Kratos HTTP server: API gateway + SPA console.
func main() {
	logger := log.With(log.NewStdLogger(os.Stdout), "ts", log.DefaultTimestamp, "caller", log.DefaultCaller)
	helper := log.NewHelper(logger)

	flushSentry, err := observability.Init("gateway")
	if err != nil {
		helper.Errorf("sentry init: %v", err)
	}
	defer flushSentry()
	observability.StartHeartbeat()

	db, err := data.Open()
	if err != nil {
		helper.Fatal(err)
	}
	if err := data.SeedIfEmpty(db); err != nil {
		helper.Fatal(err)
	}

	jwtSecret := env("JWT_SECRET", "ai-panel-dev-secret-change-me")
	jwtMgr := auth.NewManager(jwtSecret, 72)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("POST /sentry-tunnel", observability.TunnelHandler())
	mux.HandleFunc("POST /api/v1/public/sentry-tunnel", observability.TunnelHandler())
	mux.HandleFunc("GET /api/v1/public/observability", func(w http.ResponseWriter, r *http.Request) {
		response.WriteOK(w, observability.PublicConfigJSON())
	})

	(&user.UserService{DB: db, JWT: jwtMgr}).RegisterRoutes(mux)
	(&key.KeyService{DB: db}).RegisterRoutes(mux)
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
	(&subscription.SubscriptionService{DB: db}).RegisterRoutes(mux)
	admin.StartAlertTicker(db, 5*time.Minute)

	webRoot := env("WEB_ROOT", "/app/web")
	spa := spaHandler(webRoot)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/v1/") || p == "/healthz" || p == "/sentry-tunnel" {
			http.NotFound(w, r)
			return
		}
		spa.ServeHTTP(w, r)
	})

	var handler http.Handler = mux
	handler = mw.JWTOptional(jwtMgr)(handler)
	handler = observability.Capture5xxMiddleware(handler)
	handler = observability.RecoverMiddleware(handler)
	handler = observability.TracingMiddleware(handler)
	handler = mw.RequestID(handler)
	handler = mw.CORS(handler)

	addr := env("HTTP_ADDR", ":8080")
	httpSrv := khttp.NewServer(khttp.Address(addr), khttp.Timeout(120*time.Second))
	httpSrv.HandlePrefix("/", handler)

	app := kratos.New(
		kratos.Name("ai-panel-gateway"),
		kratos.Version("2.1.0"),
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

func spaHandler(webRoot string) http.Handler {
	index := filepath.Join(webRoot, "index.html")
	fileServer := http.FileServer(http.Dir(webRoot))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := path.Clean(r.URL.Path)
		if clean == "/" {
			http.ServeFile(w, r, index)
			return
		}
		full := filepath.Join(webRoot, filepath.FromSlash(clean))
		if fi, err := os.Stat(full); err == nil && !fi.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}
		if _, err := os.Stat(index); err != nil {
			http.Error(w, "UI not bundled; set WEB_ROOT or rebuild image with ai-panel-web dist", http.StatusNotFound)
			return
		}
		http.ServeFile(w, r, index)
	})
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
