// Package modelcaps looks up upstream model token ceilings and fits a client's
// max_tokens into what the real upstream will accept after Panel model mapping.
//
// The embedded table is not the sellable catalog (t_model / EnsureCatalog).
// Runtime prefers t_upstream_model_cap when a Store is installed via SetDefault.
package modelcaps

import (
	"encoding/json"
	"strings"
	"sync"
)

//go:generate python3 sync_caps.py --out caps.json

// Budget is everything the gateway knows when fitting one request's max_tokens.
type Budget struct {
	Requested     int    // client max_tokens (or default); must be > 0 to fit
	CatalogMax    int    // Panel sellable MaxOutputTokens; 0 = unset
	ProviderCode  string // e.g. groq
	UpstreamModel string // mapped upstream id, else public model id
	PromptTokens  int    // estimated prompt size; 0 skips remaining-context fit
}

type fileDoc struct {
	Meta   map[string]any   `json:"_meta"`
	Models map[string]entry `json:"models"`
}

type entry struct {
	MaxOutputTokens int    `json:"max_output_tokens"`
	MaxInputTokens  int    `json:"max_input_tokens"`
	Mode            string `json:"mode"`
	Provider        string `json:"provider"`
}

var (
	loadOnce sync.Once
	byKey    map[string]Cap
	metaRef  string
)

// SourceRef returns the pinned dataset tag recorded in caps.json.
func SourceRef() string {
	ensure()
	return metaRef
}

func ensure() {
	loadOnce.Do(func() {
		byKey = map[string]Cap{}
		var doc fileDoc
		if err := json.Unmarshal(capsJSON, &doc); err != nil {
			return
		}
		if doc.Meta != nil {
			if s, ok := doc.Meta["source_ref"].(string); ok {
				metaRef = s
			}
		}
		for key, e := range doc.Models {
			c := Cap{MaxOut: e.MaxOutputTokens, MaxIn: e.MaxInputTokens}
			if c.MaxOut <= 0 && c.MaxIn <= 0 {
				continue
			}
			lk := strings.ToLower(strings.TrimSpace(key))
			indexCap(lk, c)
			if i := strings.IndexByte(lk, '/'); i > 0 && i+1 < len(lk) {
				bare := lk[i+1:]
				indexCap(bare, c)
				if e.Provider != "" {
					indexCap(strings.ToLower(e.Provider)+"/"+bare, c)
				}
			}
		}
	})
}

func indexCap(key string, c Cap) {
	if key == "" {
		return
	}
	if prev, ok := byKey[key]; ok {
		c.MaxOut = minPositive(c.MaxOut, prev.MaxOut)
		c.MaxIn = minPositive(c.MaxIn, prev.MaxIn)
		if len(c.Features) == 0 {
			c.Features = prev.Features
		}
		if len(c.AllowedParams) == 0 {
			c.AllowedParams = prev.AllowedParams
		}
	}
	byKey[key] = c
}

// Lookup returns the capability row for provider + upstream model id.
// Uses the default Store when set; otherwise the embed table only.
func Lookup(provider, upstreamModel string) (Cap, bool) {
	if st := defaultStore(); st != nil {
		return st.Lookup(provider, upstreamModel)
	}
	ensure()
	return lookupMap(byKey, provider, upstreamModel)
}

// ProviderFallback is a last-resort output ceiling when the table has no row.
func ProviderFallback(provider string) int {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "groq":
		return 16384
	default:
		return 0
	}
}

func minPositive(a, b int) int {
	if a <= 0 {
		return b
	}
	if b <= 0 {
		return a
	}
	if a < b {
		return a
	}
	return b
}

func promptPad(promptTokens int) int {
	if promptTokens <= 0 {
		return 0
	}
	pad := promptTokens / 10
	if pad < 16 {
		pad = 16
	}
	return pad
}

// Fit reduces Requested so it fits catalog max, known upstream ceilings, and
// remaining context (when PromptTokens > 0 and MaxIn is known).
func Fit(b Budget) (n int, changed bool) {
	n = b.Requested
	if n <= 0 {
		return n, false
	}
	c, _ := Lookup(b.ProviderCode, b.UpstreamModel)
	return fit(n, b.CatalogMax, c, ProviderFallback(b.ProviderCode), b.PromptTokens)
}

// Resolve is Fit without a prompt estimate.
func Resolve(provider string, publicMaxOut int, upstreamModel string, requested int) (int, bool) {
	return Fit(Budget{
		Requested:     requested,
		CatalogMax:    publicMaxOut,
		ProviderCode:  provider,
		UpstreamModel: upstreamModel,
	})
}

func fit(requested, catalog int, c Cap, providerMax, promptTokens int) (int, bool) {
	ceiling := catalog
	ceiling = minPositive(ceiling, c.MaxOut)
	ceiling = minPositive(ceiling, providerMax)

	if c.MaxIn > 0 && promptTokens > 0 {
		remain := c.MaxIn - promptTokens - promptPad(promptTokens)
		if remain > 0 {
			ceiling = minPositive(ceiling, remain)
		}
	}

	if ceiling <= 0 || requested <= ceiling {
		return requested, false
	}
	return ceiling, true
}
