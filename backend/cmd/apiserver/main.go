package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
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
	prompt "github.com/ai-dashboad/ai-panel/backend/app/prompt/service"
	recharge "github.com/ai-dashboad/ai-panel/backend/app/recharge/service"
	routing "github.com/ai-dashboad/ai-panel/backend/app/routing/service"
	session "github.com/ai-dashboad/ai-panel/backend/app/session/service"
	skill "github.com/ai-dashboad/ai-panel/backend/app/skill/service"
	subscription "github.com/ai-dashboad/ai-panel/backend/app/subscription/service"
	sysdict "github.com/ai-dashboad/ai-panel/backend/app/sysdict/service"
	system "github.com/ai-dashboad/ai-panel/backend/app/system"
	user "github.com/ai-dashboad/ai-panel/backend/app/user/service"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/auth"
	"github.com/ai-dashboad/ai-panel/backend/pkg/bootstrap"
	"github.com/ai-dashboad/ai-panel/backend/pkg/cluster"
	"github.com/ai-dashboad/ai-panel/backend/pkg/keypool"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/go-kratos/kratos/v2"
	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

// Build metadata, injected via -ldflags "-X main.version=...".
var version = "dev"

// All-in-one Kratos HTTP server replacing Java microservices.
func main() {
	logger := log.With(log.NewStdLogger(os.Stdout), "ts", log.DefaultTimestamp, "caller", log.DefaultCaller)
	helper := log.NewHelper(logger)

	db, err := data.Open()
	if err != nil {
		helper.Fatal(err)
	}
	if err := data.SeedIfEmpty(db); err != nil {
		helper.Fatal(err)
	}
	data.InstallModelcapsStore(db)
	data.InitUpstreamSecrets(db) // encrypt plaintext provider keys at rest (idempotent)

	clearWeak := func(name string) {
		switch strings.TrimSpace(os.Getenv(name)) {
		case "", "change-me", "ai-panel-dev-secret-change-me":
			_ = os.Unsetenv(name)
		}
	}
	clearWeak("JWT_SECRET")
	clearWeak("AI_PANEL_SECRET_KEY")
	jwtSecret, err := bootstrap.EnsureSecrets()
	if err != nil {
		if strings.TrimSpace(os.Getenv("JWT_SECRET")) == "" {
			helper.Warnf("bootstrap secrets unavailable (%v); using insecure local default — set JWT_SECRET for production", err)
			jwtSecret = "ai-panel-dev-secret-change-me"
		} else {
			helper.Fatal(err)
		}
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
	(&subscription.SubscriptionService{DB: db}).RegisterRoutes(mux)
	(&system.SettingsService{DB: db}).RegisterRoutes(mux)
	admin.StartAlertTicker(db, 5*time.Minute)
	keypool.HealthIntervalFunc = func() (time.Duration, bool) { return system.HealthInterval(db) }
	keypool.StartHealthLoop(context.Background(), keypool.For(db))
	stopHoldJanitor := billing.StartHoldJanitorDynamic(db, func() (time.Duration, time.Duration) {
		return system.HoldJanitorInterval(db), system.HoldMaxAge(db)
	})
	defer stopHoldJanitor()

	var handler http.Handler = mux
	handler = mw.JWTOptional(jwtMgr, db)(handler)
	handler = mw.RequestID(handler)
	handler = mw.CORS(handler)

	addr := env("HTTP_ADDR", ":8080")
	// Timeout(0): a total request deadline would cut SSE streams. The LLM endpoints bound upstream
	// calls themselves (see dispatch.Timeouts); cmd/gateway additionally applies a default deadline.
	httpSrv := khttp.NewServer(khttp.Address(addr), khttp.Timeout(0))
	httpSrv.HandlePrefix("/", handler)

	app := kratos.New(
		kratos.Name("ai-panel-apiserver"),
		kratos.Version(version),
		kratos.Logger(logger),
		kratos.Server(httpSrv),
	)

	helper.Infof("AI Panel Kratos API server listening on %s", addr)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := app.Run(); err != nil {
		helper.Fatal(err)
	}
	<-ctx.Done()
	fmt.Println("shutting down")
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
