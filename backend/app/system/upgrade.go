package system

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

// versionTagRe mirrors the updater's own validation: only letters, digits, '.', '_' and '-'.
var versionTagRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

const (
	updaterCallTimeout   = 10 * time.Second
	updaterStatusTimeout = 1500 * time.Millisecond
	updaterCacheTTL      = 2 * time.Second
	maxPublicMessage     = 300
)

func notConfiguredMessage() string {
	return "One-click upgrade is not configured on this install (AI_PANEL_UPDATER_URL is unset). " +
		"VPS installs: run `ai-panel upgrade` on the server. Coolify: trigger a redeploy from the Coolify dashboard."
}

// guardUpgrade applies the checks shared by both upgrade endpoints. ok=false means a response was written.
func (s *VersionService) guardUpgrade(w http.ResponseWriter, r *http.Request) (backend string, ok bool) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return "", false
	}
	if s.Mode == "demo" {
		response.WriteFail(w, http.StatusForbidden, bizerr.Forbidden, "Upgrade is disabled in demo mode")
		return "", false
	}
	backend = s.backend()
	if backend == "" {
		response.WriteFail(w, http.StatusNotImplemented, http.StatusNotImplemented, notConfiguredMessage())
		return "", false
	}
	return backend, true
}

// ---- POST /api/v1/admin/system/upgrade ----

func (s *VersionService) upgrade(w http.ResponseWriter, r *http.Request) {
	backend, ok := s.guardUpgrade(w, r)
	if !ok {
		return
	}
	if backend == "watchtower" {
		s.upgradeLegacy(w)
		return
	}

	// Optional body {"version":"<tag>"}: switch to / pin an exact image tag (also used to roll back by hand).
	var body struct {
		Version string `json:"version"`
	}
	if raw, _ := io.ReadAll(io.LimitReader(r.Body, 4096)); len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			response.WriteFail(w, http.StatusBadRequest, bizerr.ParamError, "Body must be JSON like {\"version\":\"0.4.2\"}")
			return
		}
	}
	body.Version = strings.TrimSpace(body.Version)
	if body.Version != "" && !versionTagRe.MatchString(body.Version) {
		response.WriteFail(w, http.StatusBadRequest, bizerr.ParamError, "Invalid version: only letters, digits, '.', '_' and '-' are allowed")
		return
	}
	payload, _ := json.Marshal(map[string]string{"version": body.Version})

	code, resp, err := s.callUpdater(r.Context(), http.MethodPost, "/v1/upgrade", payload)
	if err != nil {
		log.Printf("system: updater upgrade call: %v", err)
		response.WriteFail(w, http.StatusBadGateway, http.StatusBadGateway,
			"Cannot reach the AI Panel updater. Check `ai-panel status` (service \"updater\") or upgrade manually with `ai-panel upgrade`.")
		return
	}
	switch {
	case code == http.StatusAccepted || code == http.StatusOK:
		response.Write(w, http.StatusAccepted, response.OKMsg(map[string]interface{}{"accepted": true},
			"Upgrade started: pulling the new image. The service will restart shortly; if the new version fails its health check it is rolled back automatically."))
	case code == http.StatusConflict:
		response.WriteFail(w, http.StatusConflict, bizerr.Conflict, "An upgrade is already in progress")
	case code == http.StatusBadRequest:
		response.WriteFail(w, http.StatusBadRequest, bizerr.ParamError, updaterError(resp, "The updater rejected the request"))
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		log.Printf("system: updater rejected our token (HTTP %d)", code)
		response.WriteFail(w, http.StatusBadGateway, http.StatusBadGateway,
			"The updater rejected the gateway's token (AI_PANEL_UPDATER_TOKEN mismatch). Re-run the installer to repair it.")
	default:
		response.WriteFail(w, http.StatusBadGateway, http.StatusBadGateway, fmt.Sprintf("The updater answered HTTP %d", code))
	}
}

func updaterError(raw []byte, def string) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &e) == nil && e.Error != "" {
		return truncate(e.Error, maxPublicMessage)
	}
	return def
}

// ---- GET /api/v1/admin/system/upgrade/status ----

func (s *VersionService) upgradeStatus(w http.ResponseWriter, r *http.Request) {
	backend, ok := s.guardUpgrade(w, r)
	if !ok {
		return
	}
	if backend == "watchtower" {
		s.upgradeMu.Lock()
		st, msg := s.upgradeState, s.upgradeMsg
		s.upgradeMu.Unlock()
		if st == "" {
			st = "idle"
		}
		response.WriteOK(w, map[string]interface{}{"backend": "watchtower", "state": st, "error": msg, "logs": []string{}})
		return
	}
	code, raw, err := s.callUpdater(r.Context(), http.MethodGet, "/v1/status", nil)
	if err != nil {
		log.Printf("system: updater status call: %v", err)
		response.WriteFail(w, http.StatusBadGateway, http.StatusBadGateway, "Cannot reach the AI Panel updater.")
		return
	}
	if code != http.StatusOK {
		response.WriteFail(w, http.StatusBadGateway, http.StatusBadGateway, fmt.Sprintf("The updater answered HTTP %d", code))
		return
	}
	var st map[string]interface{}
	if err := json.Unmarshal(raw, &st); err != nil {
		response.WriteFail(w, http.StatusBadGateway, http.StatusBadGateway, "The updater returned an unreadable status")
		return
	}
	st["backend"] = "updater"
	response.WriteOK(w, st)
}

// callUpdater performs one authenticated request against the updater's internal API.
func (s *VersionService) callUpdater(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, updaterCallTimeout)
	defer cancel()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.UpdaterURL+path, rd)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if s.UpdaterToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.UpdaterToken)
	}
	resp, err := (&http.Client{Timeout: updaterCallTimeout}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, raw, nil
}

// ---- public summary for GET /api/v1/system/version ----

type updaterSummary struct {
	State      string
	Message    string
	StartedAt  string
	FinishedAt string
	From, To   string
}

type updaterCache struct {
	mu  sync.Mutex
	at  time.Time
	sum *updaterSummary
}

func (s *VersionService) fillFromUpdater(ctx context.Context, info *VersionInfo) {
	sum := s.updaterSummary(ctx)
	if sum == nil || sum.State == "" || sum.State == "idle" {
		return
	}
	info.UpgradeState = sum.State
	info.UpgradeMessage = sum.Message
	info.UpgradeStartedAt, info.UpgradeFinishedAt = sum.StartedAt, sum.FinishedAt
	info.UpgradeFrom, info.UpgradeTo = sum.From, sum.To
}

// updaterSummary fetches (and briefly caches) the updater status. The endpoint that serves it is
// public, so only the state, timestamps, versions and a one-line reason are exposed — never logs.
func (s *VersionService) updaterSummary(ctx context.Context) *updaterSummary {
	s.updCache.mu.Lock()
	defer s.updCache.mu.Unlock()
	if time.Since(s.updCache.at) < updaterCacheTTL {
		return s.updCache.sum
	}
	cctx, cancel := context.WithTimeout(ctx, updaterStatusTimeout)
	defer cancel()
	code, raw, err := s.callUpdater(cctx, http.MethodGet, "/v1/status", nil)
	s.updCache.at = time.Now()
	s.updCache.sum = nil
	if err != nil || code != http.StatusOK {
		return nil
	}
	var st struct {
		State      string `json:"state"`
		Error      string `json:"error"`
		StartedAt  string `json:"startedAt"`
		FinishedAt string `json:"finishedAt"`
		From       *struct {
			Version string `json:"version"`
		} `json:"from"`
		To *struct {
			Version string `json:"version"`
		} `json:"to"`
	}
	if json.Unmarshal(raw, &st) != nil {
		return nil
	}
	sum := &updaterSummary{State: st.State, StartedAt: st.StartedAt, FinishedAt: st.FinishedAt}
	if st.State == "rolled_back" || st.State == "failed" {
		sum.Message = truncate(firstLine(st.Error), maxPublicMessage)
	}
	if st.From != nil {
		sum.From = st.From.Version
	}
	if st.To != nil {
		sum.To = st.To.Version
	}
	s.updCache.sum = sum
	return sum
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// ---- legacy Watchtower backend (installs created before the updater) ----

func (s *VersionService) upgradeLegacy(w http.ResponseWriter) {
	s.upgradeMu.Lock()
	if s.upgradeBusy {
		s.upgradeMu.Unlock()
		response.WriteFail(w, http.StatusConflict, bizerr.Conflict, "An upgrade is already in progress")
		return
	}
	s.upgradeBusy = true
	s.upgradeState, s.upgradeMsg = "running", ""
	s.upgradeMu.Unlock()

	// Watchtower blocks until the update finishes and will restart *this* container,
	// so fire the call asynchronously and answer 202 immediately.
	go func() {
		err := s.callWatchtower()
		state, msg := "unchanged", ""
		if err != nil {
			log.Printf("system: watchtower upgrade call: %v", err)
			state, msg = "failed", err.Error()
		} else {
			// If Watchtower replaced this container we never get here. Give it a moment
			// to finish stopping us before reporting that nothing changed.
			grace := s.upgradeGrace
			if grace == 0 {
				grace = 8 * time.Second
			}
			time.Sleep(grace)
		}
		s.upgradeMu.Lock()
		s.upgradeBusy = false
		s.upgradeState, s.upgradeMsg = state, msg
		s.upgradeMu.Unlock()
	}()
	response.Write(w, http.StatusAccepted, response.OKMsg(map[string]interface{}{
		"accepted": true,
	}, "Upgrade started: pulling the latest image. The service will restart shortly. "+
		"This install still uses Watchtower (no automatic rollback): re-run the installer to switch to the AI Panel updater."))
}

func (s *VersionService) callWatchtower() error {
	ctx, cancel := context.WithTimeout(context.Background(), upgradeCallTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.WatchtowerURL, nil)
	if err != nil {
		return err
	}
	if s.WatchtowerToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.WatchtowerToken)
	}
	resp, err := (&http.Client{Timeout: upgradeCallTimeout}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("watchtower returned HTTP %d", resp.StatusCode)
	}
	return nil
}
