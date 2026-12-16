package keypool

import (
	"fmt"
	"log"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"gorm.io/gorm"
)

// Options configures a Pool. All fields are optional.
type Options struct {
	Store  Store
	Policy Policy
	Now    func() time.Time // test hook
	Rand   func() float64   // test hook; must return [0,1)
}

// Pool picks upstream keys and tracks their health. Safe for concurrent use.
type Pool struct {
	db     *gorm.DB
	store  Store
	policy Policy
	now    func() time.Time
	rnd    func() float64

	rndMu  sync.Mutex
	rng    *rand.Rand
	warnMu sync.Mutex
	warned map[int64]time.Time
}

var (
	regMu        sync.Mutex
	reg          = map[*gorm.DB]*Pool{}
	defaultStore Store // optional shared Store (Redis) for pools created by For; nil = private MemStore
)

// For returns the process-wide Pool bound to db (created on first use), so the dispatch
// path, the admin API and the health loop observe the same runtime state.
func For(db *gorm.DB) *Pool {
	regMu.Lock()
	defer regMu.Unlock()
	if p, ok := reg[db]; ok {
		return p
	}
	p := New(db, Options{Store: defaultStore})
	reg[db] = p
	return p
}

// Register binds p as the pool For(db) returns (tests inject a clock / random source this way).
func Register(db *gorm.DB, p *Pool) {
	regMu.Lock()
	defer regMu.Unlock()
	reg[db] = p
}

// New builds an independent Pool (tests use this to inject clock/randomness).
func New(db *gorm.DB, o Options) *Pool {
	p := &Pool{db: db, store: o.Store, policy: o.Policy.withDefaults(), now: o.Now, rnd: o.Rand, warned: map[int64]time.Time{}}
	if p.store == nil {
		p.store = NewMemStore()
	}
	if p.now == nil {
		p.now = time.Now
	}
	if p.rnd == nil {
		p.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
		p.rnd = func() float64 {
			p.rndMu.Lock()
			defer p.rndMu.Unlock()
			return p.rng.Float64()
		}
	}
	return p
}

// Selection is the key chosen for one attempt. Secret is the decrypted upstream credential:
// Selection deliberately formats without it.
type Selection struct {
	KeyID      int64 // 0 for the legacy provider.APIKey fallback
	ProviderID int64
	Name       string
	Secret     string
	BaseURL    string // optional per-key endpoint; empty → use provider.BaseURL
}

func (s Selection) String() string {
	if s.KeyID == 0 {
		return fmt.Sprintf("provider#%d/legacy-key", s.ProviderID)
	}
	return fmt.Sprintf("provider#%d/key#%d(%s)", s.ProviderID, s.KeyID, s.Name)
}

// GoString keeps %#v from printing the secret.
func (s Selection) GoString() string { return s.String() }

func (s Selection) scope() string {
	if s.KeyID == 0 {
		return "legacy:" + strconv.FormatInt(s.ProviderID, 10)
	}
	return keyScope(s.KeyID)
}

func keyScope(id int64) string      { return "key:" + strconv.FormatInt(id, 10) }
func providerScope(id int64) string { return "provider:" + strconv.FormatInt(id, 10) }

// SkipReason says why no key could be picked.
type SkipReason string

const (
	SkipNone             SkipReason = ""
	SkipNoKey            SkipReason = "no_key"
	SkipProviderCooldown SkipReason = "provider_cooldown"
	SkipCooldown         SkipReason = "cooldown"
	SkipRateLimit        SkipReason = "rate_limit"
	SkipQuota            SkipReason = "quota"
	SkipInvalid          SkipReason = "invalid"
	SkipTried            SkipReason = "tried" // every remaining key was already attempted by this request
)

// Skip explains an empty pick. Wait is the shortest time after which retrying may succeed (0 = unknown).
type Skip struct {
	Reason SkipReason
	Wait   time.Duration
}

func (p *Pool) today() string { return p.now().Format("2006-01-02") }

// EffectiveUsed is the key's token usage for today: a counter stamped with an earlier day counts
// as zero. Legacy rows without a stamp (written before day tracking existed) are taken at face
// value until the first request of the day stamps them.
func EffectiveUsed(k data.ProviderAPIKey, today string) int64 {
	if k.QuotaDay != "" && k.QuotaDay != today {
		return 0
	}
	return k.UsedQuotaToday
}

// HasUpstreamKey reports whether the provider could serve a request at all (pool key rows
// with credentials, or the legacy provider.APIKey). It ignores runtime cooldowns.
func (p *Pool) HasUpstreamKey(prov data.Provider) bool {
	var n int64
	p.db.Model(&data.ProviderAPIKey{}).Where("provider_id = ? AND key_cipher <> ''", prov.ID).Count(&n)
	if n > 0 {
		var usable int64
		p.db.Model(&data.ProviderAPIKey{}).Where("provider_id = ? AND key_cipher <> '' AND enabled = ?", prov.ID, true).Count(&usable)
		return usable > 0
	}
	return prov.APIKey != ""
}

// Pick chooses a key for one attempt on prov, skipping ids in exclude (keys this request
// already tried). On success the key's RPM slot is consumed.
func (p *Pool) Pick(prov data.Provider, exclude map[int64]bool) (*Selection, Skip) {
	now := p.now()
	if st, ok := p.store.Load(providerScope(prov.ID)); ok {
		if until, cooling := st.CoolingUntil(now); cooling {
			return nil, Skip{Reason: SkipProviderCooldown, Wait: until.Sub(now)}
		}
	}

	var rows []data.ProviderAPIKey
	p.db.Where("provider_id = ? AND key_cipher <> ''", prov.ID).Order("id asc").Find(&rows)
	if len(rows) == 0 {
		return p.pickLegacy(prov, exclude, now)
	}

	today := p.today()
	type cand struct {
		row    data.ProviderAPIKey
		secret string
	}
	var avail []cand
	skip := Skip{Reason: SkipNoKey}
	note := func(r SkipReason, wait time.Duration) {
		// keep the most informative reason: anything beats no_key/tried; shortest wait wins within a reason
		rank := func(x SkipReason) int {
			switch x {
			case SkipNoKey:
				return 0
			case SkipTried:
				return 1
			case SkipInvalid:
				return 2
			case SkipQuota:
				return 3
			default:
				return 4
			}
		}
		if rank(r) > rank(skip.Reason) || (r == skip.Reason && wait > 0 && (skip.Wait == 0 || wait < skip.Wait)) {
			skip = Skip{Reason: r, Wait: wait}
		}
	}
	for _, row := range rows {
		if !row.Enabled {
			continue
		}
		if exclude[row.ID] {
			note(SkipTried, 0)
			continue
		}
		if row.Status == "invalid" {
			note(SkipInvalid, 0)
			continue
		}
		scope := keyScope(row.ID)
		p.seed(scope, row)
		if st, ok := p.store.Load(scope); ok {
			if until, cooling := st.CoolingUntil(now); cooling {
				note(SkipCooldown, until.Sub(now))
				continue
			}
		}
		if row.QuotaDay != today && (row.QuotaDay != "" || row.UsedQuotaToday != 0) {
			if row.QuotaDay != "" { // new day: reset; unstamped legacy rows only get stamped
				row.UsedQuotaToday = 0
			}
			p.db.Model(&data.ProviderAPIKey{}).Where("id = ?", row.ID).
				UpdateColumns(map[string]interface{}{"used_quota_today": row.UsedQuotaToday, "quota_day": today})
			row.QuotaDay = today
		}
		if row.DailyQuota > 0 && EffectiveUsed(row, today) >= row.DailyQuota {
			note(SkipQuota, untilNextDay(now))
			continue
		}
		if row.RateLimitPerMinute > 0 {
			if cnt, frees := p.store.WindowCount(scope, now, time.Minute); cnt >= row.RateLimitPerMinute {
				note(SkipRateLimit, frees.Sub(now))
				continue
			}
		}
		secret, err := data.OpenUpstreamKey(row.KeyCipher)
		if err != nil || secret == "" {
			p.warnOnce(row.ID, err)
			note(SkipInvalid, 0)
			continue
		}
		avail = append(avail, cand{row, secret})
	}

	for len(avail) > 0 {
		tier := avail[0].row.Priority
		for _, c := range avail {
			if c.row.Priority < tier {
				tier = c.row.Priority
			}
		}
		var idx []int
		total := 0
		for i, c := range avail {
			if c.row.Priority == tier {
				idx = append(idx, i)
				if c.row.Weight > 0 {
					total += c.row.Weight
				}
			}
		}
		pick := idx[0]
		if total == 0 {
			pick = idx[int(p.rnd()*float64(len(idx)))%len(idx)]
		} else {
			r := int(p.rnd() * float64(total))
			for _, i := range idx {
				w := avail[i].row.Weight
				if w <= 0 {
					continue
				}
				if r < w {
					pick = i
					break
				}
				r -= w
			}
		}
		c := avail[pick]
		if ok, retry := p.store.Acquire(keyScope(c.row.ID), c.row.RateLimitPerMinute, now, time.Minute); !ok {
			note(SkipRateLimit, retry)
			avail = append(avail[:pick], avail[pick+1:]...)
			continue
		}
		return &Selection{
			KeyID: c.row.ID, ProviderID: prov.ID, Name: c.row.KeyName, Secret: c.secret,
			BaseURL: strings.TrimSpace(c.row.BaseURL),
		}, Skip{}
	}
	return nil, skip
}

func (p *Pool) pickLegacy(prov data.Provider, exclude map[int64]bool, now time.Time) (*Selection, Skip) {
	if prov.APIKey == "" {
		return nil, Skip{Reason: SkipNoKey}
	}
	if exclude[0] {
		return nil, Skip{Reason: SkipTried}
	}
	sel := &Selection{ProviderID: prov.ID, Name: "provider key"}
	if st, ok := p.store.Load(sel.scope()); ok {
		if until, cooling := st.CoolingUntil(now); cooling {
			return nil, Skip{Reason: SkipCooldown, Wait: until.Sub(now)}
		}
	}
	secret, err := data.OpenUpstreamKey(prov.APIKey)
	if err != nil || secret == "" {
		p.warnOnce(-prov.ID, err)
		return nil, Skip{Reason: SkipInvalid}
	}
	sel.Secret = secret
	return sel, Skip{}
}

func (p *Pool) warnOnce(id int64, err error) {
	p.warnMu.Lock()
	defer p.warnMu.Unlock()
	if t, ok := p.warned[id]; ok && p.now().Sub(t) < 10*time.Minute {
		return
	}
	p.warned[id] = p.now()
	log.Printf("keypool: upstream credential #%d cannot be decrypted (wrong AI_PANEL_SECRET_KEY / JWT_SECRET?): %v", id, err)
}

func untilNextDay(now time.Time) time.Duration {
	y, m, d := now.Date()
	next := time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())
	return next.Sub(now)
}

// seed restores persisted cooldown state the first time a key is seen after a restart.
func (p *Pool) seed(scope string, row data.ProviderAPIKey) {
	if _, ok := p.store.Load(scope); ok {
		return
	}
	if row.CooldownUntil == nil && row.ConsecutiveFailures == 0 {
		return
	}
	st := State{Failures: row.ConsecutiveFailures, LastClass: ErrClass(row.LastErrorClass)}
	if row.CooldownUntil != nil {
		st.CooldownUntil = *row.CooldownUntil
	}
	if row.LastErrorAt != nil {
		st.LastErrAt = *row.LastErrorAt
	}
	p.store.Seed(scope, st)
}

// ---------- feedback ----------

// ReportSuccess records a successful upstream exchange: failure counters and the cooldown reset.
func (p *Pool) ReportSuccess(sel *Selection) {
	if sel == nil {
		return
	}
	var had bool
	st := p.store.Apply(sel.scope(), func(s *State) {
		had = s.Failures > 0 || !s.CooldownUntil.IsZero() || s.AuthFailures > 0
		s.Failures, s.AuthFailures, s.CooldownUntil = 0, 0, time.Time{}
		s.Recent = append(s.Recent, true)
	})
	_ = st
	p.providerSuccess(sel.ProviderID)
	if had && sel.KeyID != 0 {
		p.db.Model(&data.ProviderAPIKey{}).Where("id = ?", sel.KeyID).UpdateColumns(map[string]interface{}{
			"consecutive_failures": 0, "cooldown_until": nil,
		})
	}
}

// ReportFailure records a failed attempt, puts the key on cooldown and, after repeated
// 401/403, marks it invalid. It returns the cooldown that was applied.
func (p *Pool) ReportFailure(sel *Selection, f Failure) time.Duration {
	if sel == nil || f.Class == ClassNone {
		return 0
	}
	now := p.now()
	var cool time.Duration
	var invalid bool
	st := p.store.Apply(sel.scope(), func(s *State) {
		s.Failures++
		if f.Class == ClassAuth {
			s.AuthFailures++
		} else {
			s.AuthFailures = 0
		}
		cool = p.policy.cooldownFor(f, s.Failures, s.AuthFailures)
		if cool > 0 {
			s.CooldownUntil = now.Add(cool)
		}
		s.LastClass, s.LastErrAt = f.Class, now
		s.Recent = append(s.Recent, false)
		invalid = f.Class == ClassAuth && s.AuthFailures >= p.policy.AuthInvalidAfter
	})
	if sel.KeyID != 0 {
		upd := map[string]interface{}{
			"consecutive_failures": st.Failures, "last_error_class": string(f.Class), "last_error_at": now,
		}
		if cool > 0 {
			upd["cooldown_until"] = now.Add(cool)
		}
		if invalid {
			upd["status"] = "invalid"
			log.Printf("keypool: key #%d (provider #%d) marked invalid after %d consecutive auth failures", sel.KeyID, sel.ProviderID, st.AuthFailures)
		}
		p.db.Model(&data.ProviderAPIKey{}).Where("id = ?", sel.KeyID).UpdateColumns(upd)
	}
	switch f.Class {
	case ClassServer, ClassTimeout, ClassNetwork:
		p.providerFailure(sel.ProviderID, f.Class)
	}
	return cool
}

func (p *Pool) providerSuccess(providerID int64) {
	reopened := false
	p.store.Apply(providerScope(providerID), func(s *State) {
		reopened = s.Failures >= p.policy.BreakerThreshold
		s.Failures, s.CooldownUntil = 0, time.Time{}
	})
	if reopened {
		p.setProviderHealth(providerID, 1, "")
	}
}

func (p *Pool) providerFailure(providerID int64, class ErrClass) {
	now := p.now()
	opened := false
	p.store.Apply(providerScope(providerID), func(s *State) {
		opened = false // fn may run more than once (optimistic retry in shared stores)
		s.Failures++
		s.LastClass, s.LastErrAt = class, now
		if s.Failures >= p.policy.BreakerThreshold {
			n := s.Failures - p.policy.BreakerThreshold + 1
			s.CooldownUntil = now.Add(backoff(p.policy.BreakerBase, p.policy.BreakerMax, n))
			opened = true
		}
	})
	if opened {
		p.setProviderHealth(providerID, 2, string(class))
	}
}

func (p *Pool) setProviderHealth(providerID int64, status int, errClass string) {
	now := p.now()
	p.db.Model(&data.Provider{}).Where("id = ?", providerID).UpdateColumns(map[string]interface{}{
		"health_status": status, "health_checked_at": now, "health_error": errClass,
	})
}

// AddUsage accounts one served request to the key actually used. Tokens count against the
// daily quota; the per-day counter resets itself when the day changes.
func (p *Pool) AddUsage(sel *Selection, tokens int64) {
	if sel == nil || sel.KeyID == 0 {
		return
	}
	if tokens < 0 {
		tokens = 0
	}
	now := p.now()
	today := p.today()
	p.db.Model(&data.ProviderAPIKey{}).Where("id = ?", sel.KeyID).UpdateColumns(map[string]interface{}{
		"used_quota_today": gorm.Expr("CASE WHEN quota_day = ? THEN used_quota_today + ? ELSE ? END", today, tokens, tokens),
		"quota_day":        today,
		"total_requests":   gorm.Expr("total_requests + 1"),
		"total_tokens":     gorm.Expr("total_tokens + ?", tokens),
		"last_used_at":     now,
	})
}

// ResetStaleQuotas zeroes used_quota_today for every key whose counter belongs to an earlier day.
func (p *Pool) ResetStaleQuotas() {
	today := p.today()
	p.db.Model(&data.ProviderAPIKey{}).Where("used_quota_today <> 0 AND quota_day IS NOT NULL AND quota_day <> '' AND quota_day <> ?", today).
		UpdateColumns(map[string]interface{}{"used_quota_today": 0, "quota_day": today})
}

// ---------- read side (admin UI) ----------

// KeyStatus is the live view of one pool key for the admin API.
type KeyStatus struct {
	State          string     // ready | cooldown | invalid | quota_exhausted | rate_limited | disabled
	CooldownUntil  *time.Time // only while cooling
	LastErrorClass string
	LastErrorAt    *time.Time
	SuccessRate    *float64 // over the last Samples outcomes (nil without data)
	Samples        int
	UsedToday      int64
	RPMUsed        int
}

// Inspect computes the live status of a key row without consuming anything.
func (p *Pool) Inspect(row data.ProviderAPIKey) KeyStatus {
	now := p.now()
	today := p.today()
	scope := keyScope(row.ID)
	p.seed(scope, row)
	ks := KeyStatus{UsedToday: EffectiveUsed(row, today), LastErrorClass: row.LastErrorClass, LastErrorAt: row.LastErrorAt}
	st, known := p.store.Load(scope)
	if known {
		if st.LastClass != ClassNone {
			ks.LastErrorClass = string(st.LastClass)
			t := st.LastErrAt
			ks.LastErrorAt = &t
		}
		if r, n, ok := st.SuccessRate(); ok {
			ks.SuccessRate, ks.Samples = &r, n
		}
	}
	cnt, _ := p.store.WindowCount(scope, now, time.Minute)
	ks.RPMUsed = cnt
	ks.State = "ready"
	switch {
	case !row.Enabled:
		ks.State = "disabled"
	case row.Status == "invalid":
		ks.State = "invalid"
	case known && st.CooldownUntil.After(now):
		u := st.CooldownUntil
		ks.CooldownUntil, ks.State = &u, "cooldown"
	case row.DailyQuota > 0 && ks.UsedToday >= row.DailyQuota:
		ks.State = "quota_exhausted"
	case row.RateLimitPerMinute > 0 && cnt >= row.RateLimitPerMinute:
		ks.State = "rate_limited"
	}
	return ks
}

// ProviderCooldown reports an open provider circuit.
func (p *Pool) ProviderCooldown(providerID int64) (time.Time, bool) {
	st, ok := p.store.Load(providerScope(providerID))
	if !ok {
		return time.Time{}, false
	}
	return st.CoolingUntil(p.now())
}

// Reset forgets the runtime state of a key (used when an admin replaces or re-enables it).
func (p *Pool) Reset(keyID int64) {
	p.store.Apply(keyScope(keyID), func(s *State) {
		s.Failures, s.AuthFailures, s.CooldownUntil, s.LastClass = 0, 0, time.Time{}, ClassNone
	})
}
