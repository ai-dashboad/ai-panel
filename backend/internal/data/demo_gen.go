package data

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"
)

// ---- demo traffic generator (pure; no DB access) ----
//
// Everything here is relative to `now` so the dashboard always looks alive:
// 30 days of requests with a weekday/weekend rhythm, two daily peaks, a growth
// trend, day-level noise, a busy day and a provider incident.

// demoDays is the history window in days.
const demoDays = 30

type demoStyle struct {
	InMedian, InSigma, InMin, InMax    float64
	OutMedian, OutSigma, OutMin, OutMax float64
}

var demoStyles = map[string]demoStyle{
	// IDE agents / coding CLIs: big contexts.
	"agent": {InMedian: 9000, InSigma: 0.95, InMin: 400, InMax: 150000, OutMedian: 520, OutSigma: 0.85, OutMin: 20, OutMax: 8000},
	// Chat UIs and bots.
	"chat": {InMedian: 650, InSigma: 0.85, InMin: 30, InMax: 24000, OutMedian: 380, OutSigma: 0.7, OutMin: 15, OutMax: 4000},
	// CI / batch jobs: steady, mid-size prompts.
	"ci": {InMedian: 11000, InSigma: 0.45, InMin: 2000, InMax: 60000, OutMedian: 950, OutSigma: 0.5, OutMin: 100, OutMax: 4000},
}

// demoModelProfile gives latency shape + error propensity per model.
type demoModelProfile struct {
	TTFBms   float64 // fixed latency
	MsPerOut float64 // ms per output token
	ErrMult  float64
}

var demoProfiles = map[string]demoModelProfile{
	"claude-sonnet-4":            {650, 14, 1.0},
	"claude-opus-4":              {1300, 30, 1.1},
	"claude-3-5-haiku-20241022":  {320, 6, 0.8},
	"gpt-4o":                     {480, 11, 0.9},
	"gpt-4o-mini":                {300, 7, 0.7},
	"o3-mini":                    {1700, 20, 1.0},
	"deepseek-chat":              {720, 18, 1.4},
	"deepseek-reasoner":          {2600, 26, 1.6},
	"gemini-2.0-flash":           {260, 5, 0.8},
	"kimi-k2.5":                  {850, 20, 1.8},
	"qwen-max":                   {520, 13, 1.2},
	"glm-4-flash":                {300, 8, 1.0},
}

// DemoKeyDef describes one seeded panel API key and how much traffic it carries.
type DemoKeyDef struct {
	Username    string
	Name        string
	Description string
	Style       string
	Weight      float64            // relative share of traffic
	Models      map[string]float64 // relative model weights
	FirstDay    int                // days ago when traffic starts (<= demoDays)
	LastDay     int                // days ago when traffic stops (0 = still active)
	Disabled    bool
}

// DemoUserDef describes one seeded user.
type DemoUserDef struct {
	ID          int64
	Username    string
	Email       string
	DisplayName string
	Role        string
	Status      int
	Rate        float64
	CreatedDays int     // days ago the account was created
	Remaining   float64 // target remaining balance
	LowBalance  bool
	ReclaimNote string
	Reclaim     float64 // positive number revoked mid-period
	ReclaimDay  int
	EndDay      int // >0: account disabled that many days ago, remaining quota revoked
}

var demoUsers = []DemoUserDef{
	{ID: 1, Username: "admin", Email: "admin@acme.dev", DisplayName: "Platform Admin", Role: "admin", Status: 1, Rate: 1, CreatedDays: 38},
	{ID: 2, Username: "demo", Email: "demo@acme.dev", DisplayName: "Demo Admin", Role: "admin", Status: 1, Rate: 1, CreatedDays: 36, Remaining: 180},
	{ID: 3, Username: "alice", Email: "alice@acme.dev", DisplayName: "Alice Chen", Role: "employee", Status: 1, Rate: 1, CreatedDays: 34, Remaining: 64.2},
	{ID: 4, Username: "bob", Email: "bob@acme.dev", DisplayName: "Bob Martinez", Role: "employee", Status: 1, Rate: 1, CreatedDays: 34, Remaining: 118},
	{ID: 5, Username: "carol", Email: "carol@acme.dev", DisplayName: "Carol Nguyen", Role: "employee", Status: 1, Rate: 1.2, CreatedDays: 33, Remaining: 41.5, Reclaim: 25, ReclaimDay: 6, ReclaimNote: "Reclaimed unused quota (project paused)"},
	{ID: 6, Username: "dave", Email: "dave@acme.dev", DisplayName: "Dave Okafor", Role: "employee", Status: 1, Rate: 1, CreatedDays: 33, Remaining: 92},
	{ID: 7, Username: "eve", Email: "eve@acme.dev", DisplayName: "Eve Lindqvist", Role: "employee", Status: 1, Rate: 1, CreatedDays: 31, LowBalance: true},
	{ID: 8, Username: "frank", Email: "frank@acme.dev", DisplayName: "Frank Weber", Role: "employee", Status: 1, Rate: 1.5, CreatedDays: 32, Remaining: 27.8},
	{ID: 9, Username: "grace", Email: "grace@acme.dev", DisplayName: "Grace Park", Role: "employee", Status: 1, Rate: 2, CreatedDays: 31, Remaining: 75.3},
	{ID: 10, Username: "henry", Email: "henry@acme.dev", DisplayName: "Henry Walker", Role: "employee", Status: 0, Rate: 1, CreatedDays: 31, EndDay: 9},
}

func mm(pairs ...interface{}) map[string]float64 {
	out := map[string]float64{}
	for i := 0; i+1 < len(pairs); i += 2 {
		out[pairs[i].(string)] = pairs[i+1].(float64)
	}
	return out
}

var (
	modelsAgent = mm("claude-sonnet-4", 0.46, "gpt-4o", 0.14, "deepseek-chat", 0.11, "gemini-2.0-flash", 0.09,
		"kimi-k2.5", 0.06, "claude-3-5-haiku-20241022", 0.05, "qwen-max", 0.03, "o3-mini", 0.025, "claude-opus-4", 0.015, "deepseek-reasoner", 0.02)
	modelsChat = mm("gpt-4o", 0.26, "gpt-4o-mini", 0.14, "gemini-2.0-flash", 0.2, "deepseek-chat", 0.16,
		"claude-sonnet-4", 0.1, "qwen-max", 0.06, "kimi-k2.5", 0.05, "glm-4-flash", 0.03)
	modelsCI = mm("claude-sonnet-4", 0.35, "gpt-4o", 0.3, "deepseek-chat", 0.2, "gemini-2.0-flash", 0.15)
)

var demoKeys = []DemoKeyDef{
	{Username: "demo", Name: "Cursor - Demo", Description: "Cursor IDE on the shared gateway", Style: "agent", Weight: 0.09, Models: modelsAgent, FirstDay: 30},
	{Username: "demo", Name: "Claude Code - Demo", Description: "Claude Code CLI", Style: "agent", Weight: 0.07, Models: mm("claude-sonnet-4", 0.82, "claude-opus-4", 0.05, "claude-3-5-haiku-20241022", 0.13), FirstDay: 30},
	{Username: "demo", Name: "CI pipeline", Description: "GitHub Actions: PR summaries & test triage", Style: "ci", Weight: 0.035, Models: modelsCI, FirstDay: 26},
	{Username: "demo", Name: "Internal tools bot", Description: "Slack assistant", Style: "chat", Weight: 0.02, Models: modelsChat, FirstDay: 20},
	{Username: "demo", Name: "Staging gateway", Description: "Retired staging environment", Style: "chat", Weight: 0.01, Models: modelsChat, FirstDay: 30, LastDay: 12, Disabled: true},
	{Username: "alice", Name: "Cursor - Alice", Description: "Cursor IDE", Style: "agent", Weight: 0.10, Models: modelsAgent, FirstDay: 30},
	{Username: "alice", Name: "Claude Code - Alice", Description: "Claude Code CLI", Style: "agent", Weight: 0.05, Models: mm("claude-sonnet-4", 0.85, "claude-opus-4", 0.04, "claude-3-5-haiku-20241022", 0.11), FirstDay: 22},
	{Username: "bob", Name: "Claude Code - Bob", Description: "Claude Code CLI", Style: "agent", Weight: 0.09, Models: mm("claude-sonnet-4", 0.8, "claude-3-5-haiku-20241022", 0.12, "gpt-4o", 0.08), FirstDay: 28},
	{Username: "bob", Name: "Playground", Description: "Prompt experiments", Style: "chat", Weight: 0.02, Models: modelsChat, FirstDay: 28},
	{Username: "carol", Name: "Cursor - Carol", Description: "Cursor IDE", Style: "agent", Weight: 0.06, Models: modelsAgent, FirstDay: 30},
	{Username: "carol", Name: "Research notebook", Description: "Jupyter helper", Style: "chat", Weight: 0.03, Models: mm("gemini-2.0-flash", 0.4, "kimi-k2.5", 0.25, "gpt-4o", 0.2, "deepseek-chat", 0.15), FirstDay: 30},
	{Username: "dave", Name: "Cursor - Dave", Description: "Cursor IDE", Style: "agent", Weight: 0.08, Models: mm("gpt-4o", 0.34, "claude-sonnet-4", 0.3, "deepseek-chat", 0.16, "gemini-2.0-flash", 0.1, "o3-mini", 0.05, "gpt-4o-mini", 0.05), FirstDay: 29},
	{Username: "dave", Name: "Windsurf - Dave", Description: "Windsurf IDE", Style: "agent", Weight: 0.02, Models: modelsAgent, FirstDay: 14},
	{Username: "eve", Name: "Open WebUI - Eve", Description: "Self-hosted chat UI", Style: "chat", Weight: 0.04, Models: modelsChat, FirstDay: 30},
	{Username: "frank", Name: "Continue.dev - Frank", Description: "VS Code extension", Style: "agent", Weight: 0.05, Models: mm("deepseek-chat", 0.4, "qwen-max", 0.2, "claude-sonnet-4", 0.2, "gpt-4o", 0.2), FirstDay: 27},
	{Username: "frank", Name: "Data-science scripts", Description: "Nightly batch jobs", Style: "ci", Weight: 0.02, Models: mm("gemini-2.0-flash", 0.5, "deepseek-chat", 0.3, "gpt-4o-mini", 0.2), FirstDay: 21},
	{Username: "grace", Name: "Customer bot", Description: "Support assistant (domestic models)", Style: "chat", Weight: 0.06, Models: mm("deepseek-chat", 0.34, "qwen-max", 0.26, "kimi-k2.5", 0.2, "glm-4-flash", 0.12, "gemini-2.0-flash", 0.08), FirstDay: 30},
	{Username: "grace", Name: "Cline - Grace", Description: "VS Code agent", Style: "agent", Weight: 0.03, Models: modelsAgent, FirstDay: 18},
	{Username: "henry", Name: "Cursor - Henry", Description: "Cursor IDE", Style: "agent", Weight: 0.03, Models: modelsAgent, FirstDay: 30, LastDay: 9, Disabled: true},
}

// DemoModelInfo is the pricing info the generator needs (loaded from t_model).
type DemoModelInfo struct {
	ModelID, Provider string
	InPrice, OutPrice float64 // per 1K tokens
	GroupMult         float64
}

// DemoRequest is one generated request (log + optional billing row).
type DemoRequest struct {
	RequestID    string
	At           time.Time
	UserID       int64
	KeyID        string
	Model        string
	Provider     string
	Mode         string
	Status       int
	Success      bool
	LatencyMs    int64
	In, Out      int64
	Err          string
	Basis, Cost  float64
	Rate         float64
}

// DemoTraffic is the generator output.
type DemoTraffic struct {
	Requests []DemoRequest
}

func normal(rng *rand.Rand) float64 { return rng.NormFloat64() }

func logNormal(rng *rand.Rand, median, sigma, lo, hi float64) float64 {
	v := median * math.Exp(sigma*normal(rng))
	if v < lo {
		v = lo
	}
	if v > hi {
		v = hi
	}
	return v
}

func gauss(h, mu, sigma float64) float64 {
	d := h - mu
	return math.Exp(-(d * d) / (2 * sigma * sigma))
}

func hourWeights() [24]float64 {
	var w [24]float64
	var sum float64
	for h := 0; h < 24; h++ {
		c := float64(h) + 0.5
		w[h] = 0.03 + 0.55*gauss(c, 9.5, 2.0) + 0.45*gauss(c, 15.5, 2.5) + 0.10*gauss(c, 21.5, 2.0)
		sum += w[h]
	}
	for h := range w {
		w[h] /= sum
	}
	return w
}

func pickWeighted(rng *rand.Rand, keys []string, weights []float64) int {
	var sum float64
	for _, w := range weights {
		sum += w
	}
	if sum <= 0 {
		return -1
	}
	r := rng.Float64() * sum
	for i, w := range weights {
		r -= w
		if r <= 0 {
			return i
		}
	}
	return len(weights) - 1
}

func round(v float64, n int) float64 {
	p := math.Pow(10, float64(n))
	return math.Round(v*p) / p
}

// GenerateDemoTraffic builds ~30 days of requests ending at `now`.
// keyIDs maps "<username>|<key name>" to the seeded KeyID.
func GenerateDemoTraffic(rng *rand.Rand, now time.Time, models map[string]DemoModelInfo, keyIDs map[string]string, userByName map[string]DemoUserDef) DemoTraffic {
	hw := hourWeights()
	now = now.UTC().Truncate(time.Second)
	today := now.Truncate(24 * time.Hour)
	var out DemoTraffic
	var counter uint32

	const baseWeekday = 470.0

	for d := demoDays - 1; d >= 0; d-- { // d = days ago
		dayStart := today.AddDate(0, 0, -d)
		trend := 0.78 + 0.5*(1-float64(d)/float64(demoDays-1))
		dayTotal := baseWeekday * trend * math.Exp(0.10*normal(rng))
		switch dayStart.Weekday() {
		case time.Saturday, time.Sunday:
			dayTotal *= 0.3
		}
		if d == 9 {
			dayTotal *= 1.35 // launch-day spike
		}
		if d == 17 {
			dayTotal *= 0.92
		}

		// Active keys for this day.
		type activeKey struct {
			def  DemoKeyDef
			uid  int64
			rate float64
			kid  string
			ms   []string
			mw   []float64
		}
		var act []activeKey
		var kw []float64
		for _, k := range demoKeys {
			if d > k.FirstDay || d < k.LastDay || k.Weight <= 0 {
				continue
			}
			u := userByName[k.Username]
			ak := activeKey{def: k, uid: u.ID, rate: u.Rate, kid: keyIDs[k.Username+"|"+k.Name]}
			for mid, w := range k.Models {
				if _, ok := models[mid]; ok {
					ak.ms = append(ak.ms, mid)
					ak.mw = append(ak.mw, w)
				}
			}
			// Deterministic model order (map iteration is random).
			idx := make([]int, len(ak.ms))
			for i := range idx {
				idx[i] = i
			}
			sort.Slice(idx, func(a, b int) bool { return ak.ms[idx[a]] < ak.ms[idx[b]] })
			ms2, mw2 := make([]string, len(idx)), make([]float64, len(idx))
			for i, j := range idx {
				ms2[i], mw2[i] = ak.ms[j], ak.mw[j]
			}
			ak.ms, ak.mw = ms2, mw2
			act = append(act, ak)
			kw = append(kw, k.Weight)
		}
		if len(act) == 0 {
			continue
		}

		for h := 0; h < 24; h++ {
			lambda := dayTotal * hw[h]
			n := int(math.Round(lambda + math.Sqrt(lambda)*normal(rng)))
			if n < 0 {
				n = 0
			}
			hourStart := dayStart.Add(time.Duration(h) * time.Hour)
			for i := 0; i < n; i++ {
				at := hourStart.Add(time.Duration(rng.Int63n(int64(time.Hour)/int64(time.Second))) * time.Second)
				if at.After(now) {
					continue
				}
				ki := pickWeighted(rng, nil, kw)
				if ki < 0 {
					continue
				}
				ak := act[ki]
				mi := pickWeighted(rng, nil, ak.mw)
				if mi < 0 {
					continue
				}
				modelID := ak.ms[mi]
				mi2 := models[modelID]
				st := demoStyles[ak.def.Style]
				inTok := int64(logNormal(rng, st.InMedian, st.InSigma, st.InMin, st.InMax))
				outTok := int64(logNormal(rng, st.OutMedian, st.OutSigma, st.OutMin, st.OutMax))
				prof, ok := demoProfiles[modelID]
				if !ok {
					prof = demoModelProfile{500, 12, 1}
				}

				// error model
				errP := 0.022 * prof.ErrMult
				incident := d == 17 && mi2.Provider == "anthropic" && h >= 14 && h <= 16
				if incident {
					errP = 0.28
				}
				counter++
				req := DemoRequest{
					RequestID: fmt.Sprintf("req_%08x%08x", rng.Uint32(), counter),
					At:        at, UserID: ak.uid, KeyID: ak.kid, Model: modelID, Provider: mi2.Provider,
					Mode: "routing", Rate: ak.rate,
				}
				if rng.Float64() < 0.2 {
					req.Mode = "direct"
				}
				if rng.Float64() < errP {
					r := rng.Float64()
					req.Out = 0
					req.In = inTok
					switch {
					case incident && r < 0.6:
						req.Status, req.Err, req.LatencyMs = 529, "upstream overloaded (529)", 120+rng.Int63n(500)
					case incident || r < 0.40:
						req.Status, req.Err, req.LatencyMs = 429, "upstream rate limited (429): too many requests", 60+rng.Int63n(300)
					case r < 0.55:
						req.Status, req.Err, req.LatencyMs = 503, "upstream unavailable (503)", 90+rng.Int63n(400)
					case r < 0.72:
						req.Status, req.Err, req.LatencyMs = 504, "upstream timeout after 60s", 60000+rng.Int63n(900)
					case r < 0.87:
						req.Status, req.Err, req.LatencyMs = 500, "upstream internal error (500)", 400+rng.Int63n(1800)
					default:
						req.Status, req.Err, req.LatencyMs = 400, "context length exceeded", 140+rng.Int63n(260)
					}
					out.Requests = append(out.Requests, req)
					continue
				}
				lat := prof.TTFBms*(0.8+0.5*rng.Float64()) + float64(outTok)*prof.MsPerOut*(0.75+0.5*rng.Float64())
				lat += float64(inTok) * 0.012 // prefill grows with context
				req.Status, req.Success = 200, true
				req.LatencyMs = int64(lat)
				req.In, req.Out = inTok, outTok
				req.Basis = round((float64(inTok)*mi2.InPrice+float64(outTok)*mi2.OutPrice)/1000, 6)
				req.Cost = round(req.Basis*mi2.GroupMult*ak.rate, 6)
				out.Requests = append(out.Requests, req)
			}
		}
	}
	sort.Slice(out.Requests, func(i, j int) bool { return out.Requests[i].At.Before(out.Requests[j].At) })
	return out
}
