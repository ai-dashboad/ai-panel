package keypool

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

// EnvHealthInterval configures the active health-check loop: a Go duration ("90s"),
// plain seconds ("60"), or "0"/"off" to disable it. Default 60s.
const EnvHealthInterval = "AI_PANEL_HEALTH_INTERVAL"

// ProbeEnabled reports whether the provider opted in to active probing (ConfigJSON {"healthProbe":true}).
func ProbeEnabled(p data.Provider) bool {
	if strings.TrimSpace(p.ConfigJSON) == "" {
		return false
	}
	var cfg struct {
		HealthProbe bool `json:"healthProbe"`
	}
	_ = json.Unmarshal([]byte(p.ConfigJSON), &cfg)
	return cfg.HealthProbe
}

// SetProbeEnabled returns ConfigJSON with the healthProbe flag set, preserving other keys.
func SetProbeEnabled(configJSON string, on bool) string {
	m := map[string]interface{}{}
	if strings.TrimSpace(configJSON) != "" {
		if json.Unmarshal([]byte(configJSON), &m) != nil || m == nil {
			m = map[string]interface{}{}
		}
	}
	m["healthProbe"] = on
	b, _ := json.Marshal(m)
	return string(b)
}

// HealthInterval parses AI_PANEL_HEALTH_INTERVAL; ok=false means the loop is disabled.
func HealthInterval() (time.Duration, bool) {
	v := strings.TrimSpace(os.Getenv(EnvHealthInterval))
	switch strings.ToLower(v) {
	case "":
		return 60 * time.Second, true
	case "0", "off", "false", "disabled", "no":
		return 0, false
	}
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d, true
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return time.Duration(n) * time.Second, true
	}
	log.Printf("keypool: invalid %s=%q; using 60s", EnvHealthInterval, v)
	return 60 * time.Second, true
}

// ProbeResult is the outcome of one cheap, non-billing probe (GET /models).
type ProbeResult struct {
	OK           bool
	Inconclusive bool // endpoint not supported (404/405...): says nothing about the key
	Reachable    bool // the vendor answered (any HTTP status < 500, incl. 401/429)
	Status       int
	Class        ErrClass
	Latency      time.Duration
	RetryAfter   time.Duration
}

// modelsURL is the cheapest probe endpoint: the vendor's model list (never billed).
func modelsURL(p data.Provider) string {
	base := strings.TrimRight(p.BaseURL, "/")
	if p.Protocol == "anthropic" || (p.Protocol == "" && p.ProviderCode == "anthropic") {
		if strings.HasSuffix(base, "/v1") {
			return base + "/models"
		}
		return base + "/v1/models"
	}
	return base + "/models"
}

// Probe issues GET {base}/models with the credential. It never returns the credential or the
// vendor's response body.
func Probe(ctx context.Context, client *http.Client, p data.Provider, secret string) ProbeResult {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL(p), nil)
	if err != nil {
		return ProbeResult{Class: ClassOther}
	}
	if p.Protocol == "anthropic" || (p.Protocol == "" && p.ProviderCode == "anthropic") {
		req.Header.Set("x-api-key", secret)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	start := time.Now()
	resp, err := client.Do(req)
	lat := time.Since(start)
	if err != nil {
		var ne net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
			return ProbeResult{Class: ClassTimeout, Latency: lat}
		}
		return ProbeResult{Class: ClassNetwork, Latency: lat}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	r := ProbeResult{Status: resp.StatusCode, Latency: lat, Reachable: resp.StatusCode < 500}
	switch {
	case resp.StatusCode < 300:
		r.OK, r.Class = true, ClassNone
	case resp.StatusCode == 401 || resp.StatusCode == 403:
		r.Class = ClassAuth
	case resp.StatusCode == 429:
		r.Class = ClassRateLimited
		if n, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && n > 0 {
			r.RetryAfter = time.Duration(n) * time.Second
		}
	case resp.StatusCode >= 500:
		r.Class = ClassServer
	default: // 404 / 405 / 400: the vendor has no (compatible) models endpoint
		r.Inconclusive, r.Class = true, ClassOther
	}
	return r
}

// TestResult is what the admin "test key" endpoint reports. It never contains the key.
type TestResult struct {
	OK           bool
	Inconclusive bool
	Status       int
	Class        ErrClass
	LatencyMs    int64
	KeyState     string
}

// TestKey probes one pool key (or the legacy provider key when row is nil) and applies the
// result to the key/provider state exactly like live traffic would.
func (p *Pool) TestKey(ctx context.Context, client *http.Client, prov data.Provider, row *data.ProviderAPIKey) TestResult {
	var sel *Selection
	var secret string
	if row != nil {
		s, err := data.OpenUpstreamKey(row.KeyCipher)
		if err != nil || s == "" {
			return TestResult{Class: ClassOther, KeyState: "invalid"}
		}
		secret = s
		sel = &Selection{KeyID: row.ID, ProviderID: prov.ID, Name: row.KeyName}
	} else {
		s, err := data.OpenUpstreamKey(prov.APIKey)
		if err != nil || s == "" {
			return TestResult{Class: ClassOther}
		}
		secret = s
		sel = &Selection{ProviderID: prov.ID, Name: "provider key"}
	}
	res := Probe(ctx, client, prov, secret)
	now := p.now()
	tr := TestResult{OK: res.OK, Inconclusive: res.Inconclusive, Status: res.Status, Class: res.Class, LatencyMs: res.Latency.Milliseconds()}
	if row != nil {
		p.db.Model(&data.ProviderAPIKey{}).Where("id = ?", row.ID).UpdateColumn("last_checked_at", now)
	}
	switch {
	case res.Inconclusive:
		// nothing learned about the key
	case res.OK:
		prevClass := ErrClass("")
		if st, ok := p.store.Load(sel.scope()); ok {
			prevClass = st.LastClass
		}
		wasInvalid := row != nil && row.Status == "invalid"
		// A passing /models probe does not prove a 429 cooldown is over: keep that one.
		if prevClass != ClassRateLimited || wasInvalid {
			p.ReportSuccess(sel)
		}
		if wasInvalid {
			p.db.Model(&data.ProviderAPIKey{}).Where("id = ?", row.ID).UpdateColumn("status", "active")
		}
	default:
		p.ReportFailure(sel, Failure{Class: res.Class, Status: res.Status, RetryAfter: res.RetryAfter})
	}
	if row != nil {
		var cur data.ProviderAPIKey
		if err := p.db.First(&cur, row.ID).Error; err == nil {
			tr.KeyState = p.Inspect(cur).State
		}
	}
	return tr
}

// CheckProvider probes every enabled key of prov (or the legacy key) and refreshes
// Provider.HealthStatus: up when any key's vendor answered, down when every probe failed.
// Inconclusive probes leave the status untouched.
func (p *Pool) CheckProvider(ctx context.Context, client *http.Client, prov data.Provider) {
	var rows []data.ProviderAPIKey
	p.db.Where("provider_id = ? AND enabled = ? AND key_cipher <> ''", prov.ID, true).Order("id asc").Find(&rows)
	var results []TestResult
	if len(rows) == 0 {
		if prov.APIKey == "" {
			return
		}
		results = append(results, p.TestKey(ctx, client, prov, nil))
	}
	for i := range rows {
		results = append(results, p.TestKey(ctx, client, prov, &rows[i]))
	}
	conclusive, reachable := 0, 0
	worst := ClassNone
	for _, r := range results {
		if r.Inconclusive {
			continue
		}
		conclusive++
		if r.OK || r.Class == ClassRateLimited || r.Class == ClassAuth {
			// a 401/403/429 still proves the vendor is up; the key state carries the bad news
			reachable++
		} else {
			worst = r.Class
		}
	}
	switch {
	case conclusive == 0:
		return
	case reachable > 0:
		p.setProviderHealth(prov.ID, 1, "")
	default:
		p.setProviderHealth(prov.ID, 2, string(worst))
	}
}

// CheckAll probes every enabled provider that opted in.
func (p *Pool) CheckAll(ctx context.Context, client *http.Client) {
	var provs []data.Provider
	p.db.Where("enabled = ? AND deleted = ?", true, false).Find(&provs)
	for _, prov := range provs {
		if ctx.Err() != nil {
			return
		}
		if ProbeEnabled(prov) {
			p.CheckProvider(ctx, client, prov)
		}
	}
	p.ResetStaleQuotas()
}

// HealthIntervalFunc overrides HealthInterval (e.g. console system settings). Nil = env only.
var HealthIntervalFunc func() (time.Duration, bool)

// ResolveHealthInterval uses HealthIntervalFunc when set, otherwise env.
func ResolveHealthInterval() (time.Duration, bool) {
	if HealthIntervalFunc != nil {
		return HealthIntervalFunc()
	}
	return HealthInterval()
}

// StartHealthLoop runs CheckAll every health interval until ctx ends. It returns
// false (and starts nothing) when the loop is disabled at start. Interval is
// re-read each tick so operator settings can change without restart; if it
// becomes disabled the loop idles until re-enabled or ctx ends.
func StartHealthLoop(ctx context.Context, p *Pool) bool {
	iv, ok := ResolveHealthInterval()
	if !ok {
		log.Printf("keypool: active health checks disabled (%s)", EnvHealthInterval)
		// Still start a watcher so enabling via console later takes effect.
	}
	client := &http.Client{Timeout: 15 * time.Second}
	go func() {
		cur := iv
		if !ok || cur <= 0 {
			cur = 30 * time.Second // idle poll while disabled
		}
		t := time.NewTicker(cur)
		defer t.Stop()
		if ok && iv > 0 {
			log.Printf("keypool: active health checks every %s (opt-in per provider via ConfigJSON {\"healthProbe\":true})", iv)
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				niv, nok := ResolveHealthInterval()
				if !nok || niv <= 0 {
					if cur != 30*time.Second {
						t.Stop()
						t = time.NewTicker(30 * time.Second)
						cur = 30 * time.Second
					}
					continue
				}
				if niv != cur {
					t.Stop()
					t = time.NewTicker(niv)
					cur = niv
					log.Printf("keypool: active health checks every %s", niv)
				}
				p.CheckAll(ctx, client)
			}
		}
	}()
	return true
}
