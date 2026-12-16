package modelcaps

import (
	"strings"
	"sync"
	"time"
)

// CapRow is one DB (or other) capability row fed into a caching Store.
type CapRow struct {
	ProviderCode      string
	ModelID           string
	MaxIn             int
	MaxOut            int
	FeaturesJSON      string
	AllowedParamsJSON string
}

// CapLoader returns enabled upstream cap rows (usually from t_upstream_model_cap).
type CapLoader func() []CapRow

// Store looks up upstream caps. Loader rows override embed when present.
type Store interface {
	Lookup(provider, upstreamModel string) (Cap, bool)
	Invalidate()
}

type cachedStore struct {
	load CapLoader

	mu     sync.RWMutex
	byKey  map[string]Cap
	loaded time.Time
	ttl    time.Duration
}

// NewCachedStore prefers CapLoader rows over the embed table. load may be nil (embed only).
func NewCachedStore(load CapLoader) Store {
	return &cachedStore{load: load, ttl: 30 * time.Second}
}

func (s *cachedStore) Invalidate() {
	s.mu.Lock()
	s.byKey = nil
	s.loaded = time.Time{}
	s.mu.Unlock()
}

func (s *cachedStore) refresh() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byKey != nil && time.Since(s.loaded) < s.ttl {
		return
	}
	m := map[string]Cap{}
	ensure()
	for k, c := range byKey {
		m[k] = c
	}
	if s.load != nil {
		for _, r := range s.load() {
			c := Cap{
				MaxOut:        r.MaxOut,
				MaxIn:         r.MaxIn,
				Features:      parseStringList(r.FeaturesJSON),
				AllowedParams: parseStringList(r.AllowedParamsJSON),
			}
			pc := strings.ToLower(strings.TrimSpace(r.ProviderCode))
			mid := strings.ToLower(strings.TrimSpace(r.ModelID))
			if pc == "" || mid == "" {
				continue
			}
			m[pc+"/"+mid] = c
			if _, ok := m[mid]; !ok {
				m[mid] = c
			}
		}
	}
	s.byKey = m
	s.loaded = time.Now()
}

func (s *cachedStore) Lookup(provider, upstreamModel string) (Cap, bool) {
	s.refresh()
	s.mu.RLock()
	defer s.mu.RUnlock()
	return lookupMap(s.byKey, provider, upstreamModel)
}

func lookupMap(m map[string]Cap, provider, upstreamModel string) (Cap, bool) {
	if m == nil {
		return Cap{}, false
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	model := strings.TrimSpace(upstreamModel)
	if model == "" {
		return Cap{}, false
	}
	ml := strings.ToLower(model)
	candidates := make([]string, 0, 6)
	if provider != "" {
		candidates = append(candidates, provider+"/"+ml)
	}
	candidates = append(candidates, ml)
	if i := strings.IndexByte(ml, '/'); i > 0 {
		rest := ml[i+1:]
		if provider != "" {
			candidates = append(candidates, provider+"/"+rest)
		}
		candidates = append(candidates, rest)
	}
	for _, k := range candidates {
		if c, ok := m[k]; ok {
			return c, true
		}
	}
	return Cap{}, false
}

var (
	defaultMu sync.RWMutex
	defaultSt Store
)

// SetDefault installs the process-wide Store used by Lookup/Fit.
func SetDefault(st Store) {
	defaultMu.Lock()
	defaultSt = st
	defaultMu.Unlock()
}

func defaultStore() Store {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultSt
}
