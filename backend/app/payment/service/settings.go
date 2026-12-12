package service

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MaskedSecret is returned instead of stored secrets and, when sent back, means "keep old value".
const MaskedSecret = "********"

const settingGlobal = "global"

// Defaults for GlobalSettings.
const (
	defaultCnyPerUsd = 7.2
	defaultMinCny    = 1.0
	defaultMaxCny    = 10000.0
	defaultTTLMin    = 30
)

// GlobalSettings are provider-independent payment options.
type GlobalSettings struct {
	CnyPerUsd       float64 `json:"cnyPerUsd"`
	MinAmountCny    float64 `json:"minAmountCny"`
	MaxAmountCny    float64 `json:"maxAmountCny"`
	OrderTTLMinutes int     `json:"orderTtlMinutes"`
	// PublicBaseURL overrides the externally reachable origin used for webhooks / return URLs.
	PublicBaseURL string `json:"publicBaseUrl"`
}

func (g *GlobalSettings) applyDefaults() {
	if g.CnyPerUsd <= 0 {
		g.CnyPerUsd = defaultCnyPerUsd
	}
	if g.MinAmountCny <= 0 {
		g.MinAmountCny = defaultMinCny
	}
	if g.MaxAmountCny <= 0 {
		g.MaxAmountCny = defaultMaxCny
	}
	if g.OrderTTLMinutes <= 0 {
		g.OrderTTLMinutes = defaultTTLMin
	}
}

func (g GlobalSettings) validate() error {
	if g.CnyPerUsd < 0.1 || g.CnyPerUsd > 1000 || math.IsNaN(g.CnyPerUsd) {
		return errors.New("cnyPerUsd must be between 0.1 and 1000")
	}
	if g.MinAmountCny < 0.01 || g.MaxAmountCny < g.MinAmountCny || math.IsNaN(g.MinAmountCny) || math.IsNaN(g.MaxAmountCny) {
		return errors.New("invalid min/max amount")
	}
	if g.OrderTTLMinutes < 5 || g.OrderTTLMinutes > 1440 {
		return errors.New("orderTtlMinutes must be between 5 and 1440")
	}
	u := strings.TrimSpace(g.PublicBaseURL)
	if u != "" && !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return errors.New("publicBaseUrl must start with http:// or https://")
	}
	return nil
}

// ProviderSettings is the stored config of one provider.
type ProviderSettings struct {
	Enabled bool              `json:"enabled"`
	Fields  map[string]string `json:"fields"`
}

// registry of all adapters.
func allSpecs() map[string]Spec {
	return map[string]Spec{
		ProviderStripe: stripeSpec(),
		ProviderEpay:   epaySpec(),
		ProviderAlipay: alipaySpec(),
		ProviderWechat: wechatSpec(),
		ProviderUSDT:   usdtSpec(),
	}
}

func specFor(code string) (Spec, bool) {
	s, ok := allSpecs()[code]
	return s, ok
}

// effectiveConfig merges stored fields with spec defaults.
func effectiveConfig(spec Spec, ps ProviderSettings) Config {
	cfg := Config{}
	for _, f := range spec.Fields {
		v := strings.TrimSpace(ps.Fields[f.Key])
		if v == "" {
			v = f.Default
		}
		cfg[f.Key] = v
	}
	return cfg
}

// configured reports whether all required fields are present.
func configured(spec Spec, cfg Config) bool {
	if spec.Code == ProviderUSDT {
		return usdtConfigured(cfg)
	}
	for _, f := range spec.Fields {
		if f.Required && strings.TrimSpace(cfg[f.Key]) == "" {
			return false
		}
	}
	return true
}

func loadSetting(db *gorm.DB, key string, out interface{}) {
	var row data.PaymentSetting
	if err := db.Where("setting_key = ?", key).Limit(1).Find(&row).Error; err != nil || row.ID == 0 {
		return
	}
	_ = json.Unmarshal([]byte(row.Value), out)
}

func saveSetting(db *gorm.DB, key string, v interface{}) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	row := data.PaymentSetting{Key: key, Value: string(b), UpdatedAt: time.Now()}
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "setting_key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
	}).Create(&row).Error
}

func loadGlobal(db *gorm.DB) GlobalSettings {
	var g GlobalSettings
	loadSetting(db, settingGlobal, &g)
	g.applyDefaults()
	return g
}

func loadProvider(db *gorm.DB, code string) ProviderSettings {
	var ps ProviderSettings
	loadSetting(db, code, &ps)
	if ps.Fields == nil {
		ps.Fields = map[string]string{}
	}
	// Secret values are encrypted at rest (see secrets.go); callers always see plaintext.
	ps.Fields = decryptProviderFields(code, ps.Fields)
	return ps
}

// saveProvider persists a provider config, encrypting its secret fields when a key is configured.
func saveProvider(db *gorm.DB, code string, ps ProviderSettings) error {
	enc, err := encryptProviderFields(code, ps.Fields)
	if err != nil {
		return err
	}
	return saveSetting(db, code, ProviderSettings{Enabled: ps.Enabled, Fields: enc})
}

// ---- admin view / update ----

type fieldView struct {
	FieldSpec
	Value string `json:"value"`
}

type providerView struct {
	Code       string      `json:"code"`
	Enabled    bool        `json:"enabled"`
	Configured bool        `json:"configured"`
	Kind       string      `json:"kind"`
	Fields     []fieldView `json:"fields"`
}

type settingsView struct {
	Global    GlobalSettings `json:"global"`
	Providers []providerView `json:"providers"`
}

func adminSettingsView(db *gorm.DB) settingsView {
	out := settingsView{Global: loadGlobal(db)}
	for _, code := range ProviderCodes {
		spec, _ := specFor(code)
		ps := loadProvider(db, code)
		cfg := effectiveConfig(spec, ps)
		pv := providerView{Code: code, Enabled: ps.Enabled, Configured: configured(spec, cfg), Kind: spec.Kind(cfg)}
		for _, f := range spec.Fields {
			val := ps.Fields[f.Key]
			if f.Secret && val != "" {
				val = MaskedSecret
			}
			pv.Fields = append(pv.Fields, fieldView{FieldSpec: f, Value: val})
		}
		out.Providers = append(out.Providers, pv)
	}
	return out
}

type settingsUpdate struct {
	Global    *GlobalSettings             `json:"global"`
	Providers map[string]ProviderSettings `json:"providers"`
}

func applySettingsUpdate(db *gorm.DB, up settingsUpdate) error {
	if up.Global != nil {
		g := *up.Global
		g.PublicBaseURL = strings.TrimRight(strings.TrimSpace(g.PublicBaseURL), "/")
		g.applyDefaults()
		if err := g.validate(); err != nil {
			return err
		}
		if err := saveSetting(db, settingGlobal, g); err != nil {
			return err
		}
	}
	for code, in := range up.Providers {
		spec, ok := specFor(code)
		if !ok {
			return errors.New("unknown provider: " + code)
		}
		old := loadProvider(db, code)
		next := ProviderSettings{Enabled: in.Enabled, Fields: map[string]string{}}
		for _, f := range spec.Fields {
			v, present := in.Fields[f.Key]
			if !present {
				next.Fields[f.Key] = old.Fields[f.Key]
				continue
			}
			v = strings.TrimSpace(v)
			if f.Secret && v == MaskedSecret {
				v = old.Fields[f.Key]
			} else if f.Secret && isEncryptedSecret(v) {
				return errors.New("invalid value for " + f.Key)
			}
			if len(v) > 8192 {
				return errors.New("field too long: " + f.Key)
			}
			if len(f.Options) > 0 && v != "" {
				okOpt := false
				for _, o := range f.Options {
					if o == v {
						okOpt = true
					}
				}
				if !okOpt {
					return errors.New("invalid value for " + f.Key)
				}
			}
			next.Fields[f.Key] = v
		}
		if err := saveProvider(db, code, next); err != nil {
			return err
		}
	}
	return nil
}
