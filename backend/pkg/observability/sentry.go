package observability

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/getsentry/sentry-go"
)

// Init configures sentry-go when SENTRY_DSN is set. No-op when empty.
func Init(component string) (flush func(), err error) {
	dsn := strings.TrimSpace(os.Getenv("SENTRY_DSN"))
	if dsn == "" {
		return func() {}, nil
	}
	env := strings.TrimSpace(os.Getenv("SENTRY_ENVIRONMENT"))
	if env == "" {
		env = "production"
	}
	tracesRate := 0.15
	if v := strings.TrimSpace(os.Getenv("SENTRY_TRACES_SAMPLE_RATE")); v != "" {
		if parsed, perr := strconv.ParseFloat(v, 64); perr == nil && parsed >= 0 && parsed <= 1 {
			tracesRate = parsed
		}
	}
	err = sentry.Init(sentry.ClientOptions{
		Dsn:              dsn,
		Environment:      env,
		Release:          strings.TrimSpace(os.Getenv("SENTRY_RELEASE")),
		EnableTracing:    true,
		TracesSampleRate: tracesRate,
		AttachStacktrace: true,
		ServerName:       "ai-panel-gateway",
		BeforeSend: func(event *sentry.Event, hint *sentry.EventHint) *sentry.Event {
			if event.Tags == nil {
				event.Tags = map[string]string{}
			}
			event.Tags["component"] = component
			return event
		},
		BeforeSendLog: func(entry *sentry.Log) *sentry.Log {
			if entry == nil || strings.TrimSpace(entry.Body) == "" {
				return nil
			}
			return entry
		},
	})
	if err != nil {
		return func() {}, err
	}
	log.Printf("observability: sentry enabled (component=%s env=%s)", component, env)
	// Bridge process logs into GlitchTip Logs (stdout/stderr style via std log).
	sentryLog := sentry.NewLogger(context.Background())
	sentryLog.Info().
		String("component", component).
		Emit("ai-panel-gateway observability ready")
	sentryLog.Info().
		String("component", component).
		String("source", "boot").
		Emit("ai-panel-gateway log collection started")
	log.SetOutput(io.MultiWriter(os.Stderr, &sentryLogWriter{logger: sentryLog}))
	return func() { sentry.Flush(3 * time.Second) }, nil
}

// sentryLogWriter forwards stdlib log lines into GlitchTip structured Logs.
type sentryLogWriter struct {
	logger sentry.Logger
}

func (w *sentryLogWriter) Write(p []byte) (int, error) {
	if w == nil || w.logger == nil {
		return len(p), nil
	}
	msg := strings.TrimRight(string(p), "\n")
	if msg == "" {
		return len(p), nil
	}
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "error") || strings.Contains(lower, "panic") || strings.Contains(lower, "fatal"):
		w.logger.Error().String("source", "stdlib").Emit(msg)
	case strings.Contains(lower, "warn"):
		w.logger.Warn().String("source", "stdlib").Emit(msg)
	default:
		w.logger.Info().String("source", "stdlib").Emit(msg)
	}
	return len(p), nil
}

// CaptureHTTPError reports 5xx / unexpected handler failures.
func CaptureHTTPError(r *http.Request, status int, msg string, err error) {
	if strings.TrimSpace(os.Getenv("SENTRY_DSN")) == "" {
		return
	}
	hub := sentry.CurrentHub().Clone()
	hub.ConfigureScope(func(scope *sentry.Scope) {
		scope.SetTag("http.status_code", fmt.Sprintf("%d", status))
		scope.SetTag("http.method", r.Method)
		scope.SetTag("http.path", r.URL.Path)
		if rid := r.Header.Get("X-Request-ID"); rid != "" {
			scope.SetTag("request_id", rid)
		}
		scope.SetLevel(sentry.LevelError)
	})
	// Also emit into GlitchTip Logs for ongoing operational signal.
	body := msg
	if err != nil {
		body = err.Error()
	}
	if strings.TrimSpace(body) == "" {
		body = fmt.Sprintf("http %d", status)
	}
	sentry.NewLogger(r.Context()).Error().
		String("component", "gateway").
		String("source", "http").
		String("http.method", r.Method).
		String("http.path", r.URL.Path).
		Int("http.status_code", status).
		Emit(body)
	if err != nil {
		hub.CaptureException(err)
		return
	}
	hub.CaptureMessage(msg)
}

// RecoverMiddleware catches panics, reports to GlitchTip/Sentry, returns 500.
func RecoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				sentry.CurrentHub().RecoverWithContext(r.Context(), rec)
				sentry.Flush(2 * time.Second)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// TunnelHandler proxies browser Sentry envelopes to GlitchTip (avoids mixed-content / CORS).
// Clients should set Sentry.init({ tunnel: "/sentry-tunnel", dsn: "..." }).
func TunnelHandler() http.HandlerFunc {
	client := &http.Client{Timeout: 4 * time.Second}

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		_ = r.Body.Close()

		dsn := strings.TrimSpace(os.Getenv("SENTRY_DSN_PUBLIC"))
		if dsn == "" {
			dsn = strings.TrimSpace(os.Getenv("SENTRY_DSN"))
		}
		projectID, key := parseDSN(dsn)
		if projectID == "" || key == "" {
			http.Error(w, "invalid sentry dsn", http.StatusServiceUnavailable)
			return
		}

		upstreams := tunnelUpstreams(dsn)
		if len(upstreams) == 0 {
			http.Error(w, "sentry upstream not configured", http.StatusServiceUnavailable)
			return
		}

		var (
			resp *http.Response
			last error
		)
		for _, upstream := range upstreams {
			target := fmt.Sprintf("%s/api/%s/envelope/", upstream, projectID)
			req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, target, bytes.NewReader(body))
			if err != nil {
				last = err
				continue
			}
			req.Header.Set("Content-Type", r.Header.Get("Content-Type"))
			if req.Header.Get("Content-Type") == "" {
				req.Header.Set("Content-Type", "application/x-sentry-envelope")
			}
			req.Header.Set("X-Sentry-Auth", fmt.Sprintf("Sentry sentry_version=7,sentry_key=%s,sentry_client=ai-panel-tunnel/1.0", key))
			// Coolify Traefik routes by Host; when dialing via docker bridge IP, preserve DSN host.
			if hostOverride := strings.TrimSpace(os.Getenv("GLITCHTIP_HOST_HEADER")); hostOverride != "" {
				req.Host = hostOverride
				req.Header.Set("Host", hostOverride)
			} else if u, err := url.Parse(dsn); err == nil && u.Hostname() != "" {
				req.Host = u.Hostname()
				req.Header.Set("Host", u.Hostname())
			}
			resp, last = client.Do(req)
			if last == nil {
				break
			}
		}
		if last != nil || resp == nil {
			http.Error(w, "upstream unreachable", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}
}

func tunnelUpstreams(dsn string) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(u string) {
		u = strings.TrimRight(strings.TrimSpace(u), "/")
		if u == "" {
			return
		}
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	add(os.Getenv("GLITCHTIP_UPSTREAM"))
	if u, err := url.Parse(dsn); err == nil && u.Host != "" {
		scheme := u.Scheme
		if scheme == "" {
			scheme = "http"
		}
		add(scheme + "://" + u.Host)
		host := u.Hostname()
		// Coolify one-click service aliases on the shared docker network.
		if strings.Contains(host, "sslip.io") {
			parts := strings.Split(host, ".")
			if len(parts) > 0 && strings.HasPrefix(parts[0], "glitchtip-") {
				uuid := strings.TrimPrefix(parts[0], "glitchtip-")
				add("http://web-" + uuid + ":8000")
				add("http://glitchtip-" + uuid + ":8000")
				add("http://web-" + uuid + ":8080")
			}
		}
		// Docker bridge / Coolify host gateway fallbacks (hairpin to published port).
		port := u.Port()
		if port == "" {
			if scheme == "https" {
				port = "443"
			} else {
				port = "8080"
			}
		}
		add("http://172.17.0.1:" + port)
		add("http://host.docker.internal:" + port)
	}
	return out
}

func parseDSN(dsn string) (projectID, key string) {
	u, err := url.Parse(dsn)
	if err != nil || u.User == nil {
		return "", ""
	}
	key = u.User.Username()
	projectID = strings.Trim(u.Path, "/")
	if i := strings.Index(projectID, "/"); i >= 0 {
		projectID = projectID[i+1:]
	}
	return projectID, key
}

// PublicConfigJSON returns browser-safe observability settings.
func PublicConfigJSON() map[string]any {
	dsn := strings.TrimSpace(os.Getenv("SENTRY_DSN_PUBLIC"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("SENTRY_DSN"))
	}
	enabled := dsn != ""
	tunnel := strings.TrimSpace(os.Getenv("SENTRY_TUNNEL_PATH"))
	if tunnel == "" {
		tunnel = "/api/v1/public/sentry-tunnel"
	}
	out := map[string]any{
		"sentryEnabled": enabled,
		"sentryTunnel":  tunnel,
		"environment":   strings.TrimSpace(os.Getenv("SENTRY_ENVIRONMENT")),
	}
	if enabled {
		out["sentryDsn"] = dsn
	}
	if out["environment"] == "" {
		out["environment"] = "production"
	}
	if rel := strings.TrimSpace(os.Getenv("SENTRY_RELEASE")); rel != "" {
		out["release"] = rel
	}
	return out
}

// StartHeartbeat pings a GlitchTip Heartbeat monitor URL on an interval.
// Set SENTRY_HEARTBEAT_URL to the monitor's heartbeatEndpoint. No-op when empty.
func StartHeartbeat() {
	heartbeatURL := strings.TrimSpace(os.Getenv("SENTRY_HEARTBEAT_URL"))
	if heartbeatURL == "" {
		return
	}
	interval := 50 * time.Second
	if v := strings.TrimSpace(os.Getenv("SENTRY_HEARTBEAT_INTERVAL_SEC")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 15 {
			interval = time.Duration(n) * time.Second
		}
	}
	client := &http.Client{Timeout: 10 * time.Second}
	ping := func() {
		req, err := http.NewRequest(http.MethodPost, heartbeatURL, nil)
		if err != nil {
			return
		}
		// Cloudflare blocks Go's default User-Agent (error 1010).
		req.Header.Set("User-Agent", "ai-panel-GlitchTipHeartbeat/1.0")
		resp, err := client.Do(req)
		if err != nil {
			log.Printf("observability: heartbeat ping failed: %v", err)
			return
		}
		_ = resp.Body.Close()
	}
	go func() {
		ping()
		t := time.NewTicker(interval)
		defer t.Stop()
		for range t.C {
			ping()
		}
	}()
	log.Printf("observability: heartbeat enabled (interval=%s)", interval)
}
