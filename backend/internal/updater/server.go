package updater

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// Handler returns the internal HTTP API:
//
//	POST /v1/upgrade   {"version":"<tag>"} optional   → 202 | 400 | 409
//	GET  /v1/status                                   → 200 Status
//	GET  /healthz                                     → 200 (unauthenticated, container healthcheck)
func (u *Updater) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("POST /v1/upgrade", u.auth(u.handleUpgrade))
	mux.HandleFunc("GET /v1/status", u.auth(u.handleStatus))
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// tokenOK compares in constant time (hashing first hides the token length as well).
func tokenOK(got, want string) bool {
	a, b := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

func (u *Updater) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		got, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || !tokenOK(strings.TrimSpace(got), u.Cfg.Token) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="ai-panel-updater"`)
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func (u *Updater) handleUpgrade(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version string `json:"version"`
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
		return
	}
	if len(strings.TrimSpace(string(b))) > 0 {
		if err := json.Unmarshal(b, &body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "body must be JSON like {\"version\":\"0.4.2\"}"})
			return
		}
	}
	body.Version = strings.TrimSpace(body.Version)
	if err := u.Start(Request{Version: body.Version, Trigger: "manual"}); err != nil {
		if errors.Is(err, ErrBusy) {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "state": u.Store.Snapshot().State})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"accepted": true, "state": StateChecking})
}

func (u *Updater) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, u.statusView())
}

func (u *Updater) statusView() Status {
	st := u.Store.Snapshot()
	st.UpdaterVersion = Version
	st.Policy = u.Cfg.Policy
	st.IntervalSec = int(u.Cfg.Interval.Seconds())
	st.Backups = u.Cfg.Backup
	st.HealthTimeout = int(u.Cfg.Health.Seconds())
	return st
}

// RunScheduler performs periodic automatic checks until ctx ends (Cfg.Policy == "auto").
func (u *Updater) RunScheduler(ctx context.Context) {
	if u.Cfg.Policy != "auto" {
		u.logf("automatic upgrades are off (AI_PANEL_UPDATE_POLICY=off); console / API upgrades still work")
		return
	}
	u.logf("automatic upgrades on: checking every %s", u.Cfg.Interval)
	for {
		next := u.Now().Add(u.Cfg.Interval).UTC()
		u.Store.Update(func(s *Status) { s.NextCheckAt = &next })
		select {
		case <-ctx.Done():
			return
		case <-time.After(u.Cfg.Interval):
		}
		if u.Busy() {
			continue
		}
		// never cancelled mid-switch: shutdown waits for it instead
		if _, err := u.Run(context.Background(), Request{Trigger: "auto"}); err != nil && !errors.Is(err, ErrBusy) {
			u.logf("periodic check error: %v", err)
		}
	}
}
