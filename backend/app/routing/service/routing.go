package service

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

type RoutingService struct{ DB *gorm.DB }

func (s *RoutingService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/routing/mode", mw.UserOnly(s.get))
	mux.HandleFunc("PUT /api/v1/routing/mode", mw.AdminOnly(s.DB, s.put))
}

type modeReq struct {
	Mode             string   `json:"mode"`
	DefaultProvider  string   `json:"defaultProvider"`
	DefaultGroupCode string   `json:"defaultGroupCode"`
	Failover         []string `json:"failover"`
}

func (s *RoutingService) ensure() data.RoutingConfig {
	var row data.RoutingConfig
	if err := s.DB.First(&row, 1).Error; err != nil {
		row = data.RoutingConfig{
			ID: 1, Mode: "direct", DefaultProvider: "openai", DefaultGroupCode: "openai-main",
			FailoverJSON: `["openai","anthropic","deepseek"]`, UpdatedAt: time.Now(),
		}
		_ = s.DB.Create(&row).Error
	}
	return row
}

func (s *RoutingService) get(w http.ResponseWriter, r *http.Request) {
	row := s.ensure()
	response.WriteOK(w, modeDTO(row))
}

func (s *RoutingService) put(w http.ResponseWriter, r *http.Request) {
	var req modeReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "direct" && mode != "routing" && mode != "aggregation" {
		response.WriteFail(w, 200, bizerr.ParamError, "mode must be direct|routing|aggregation")
		return
	}
	row := s.ensure()
	row.Mode = mode
	if req.DefaultProvider != "" {
		row.DefaultProvider = req.DefaultProvider
	}
	if req.DefaultGroupCode != "" {
		row.DefaultGroupCode = req.DefaultGroupCode
	}
	if req.Failover != nil {
		b, _ := json.Marshal(req.Failover)
		row.FailoverJSON = string(b)
	}
	row.UpdatedAt = time.Now()
	_ = s.DB.Save(&row).Error
	response.WriteOK(w, modeDTO(row))
}

func modeDTO(row data.RoutingConfig) map[string]interface{} {
	var failover []string
	_ = json.Unmarshal([]byte(row.FailoverJSON), &failover)
	if failover == nil {
		failover = []string{}
	}
	return map[string]interface{}{
		"mode": row.Mode, "defaultProvider": row.DefaultProvider,
		"defaultGroupCode": row.DefaultGroupCode, "failover": failover,
		"updatedAt": row.UpdatedAt,
	}
}

// ResolveProvider picks the first available upstream provider for the model.
func ResolveProvider(db *gorm.DB, model data.Model) (data.Provider, string, error) {
	list, mode := ResolveProviderCandidates(db, model)
	if len(list) == 0 {
		return data.Provider{}, mode, gorm.ErrRecordNotFound
	}
	return list[0], mode, nil
}

// ResolveProviderCandidates returns ordered providers for failover attempts.
func ResolveProviderCandidates(db *gorm.DB, model data.Model) ([]data.Provider, string) {
	var cfg data.RoutingConfig
	_ = db.First(&cfg, 1).Error
	mode := cfg.Mode
	if mode == "" {
		mode = "direct"
	}

	codes := []string{}
	seen := map[string]bool{}
	add := func(code string) {
		code = strings.TrimSpace(code)
		if code == "" || seen[code] {
			return
		}
		seen[code] = true
		codes = append(codes, code)
	}

	switch mode {
	case "routing":
		add(cfg.DefaultProvider)
		var failover []string
		_ = json.Unmarshal([]byte(cfg.FailoverJSON), &failover)
		for _, c := range failover {
			add(c)
		}
		add(model.ProviderCode)
	case "aggregation":
		// Prefer providers of models in the default group, then model provider, then failover.
		if cfg.DefaultGroupCode != "" {
			var g data.ModelGroup
			if err := db.Where("group_code = ? AND deleted = ? AND enabled = ?", cfg.DefaultGroupCode, false, true).First(&g).Error; err == nil {
				var members []data.ModelGroupMember
				db.Where("group_id = ?", g.ID).Find(&members)
				for _, m := range members {
					var sibling data.Model
					if err := db.Where("model_id = ? AND deleted = ? AND enabled = ?", m.ModelID, false, true).First(&sibling).Error; err == nil {
						add(sibling.ProviderCode)
					}
				}
			}
		}
		add(model.ProviderCode)
		var failover []string
		_ = json.Unmarshal([]byte(cfg.FailoverJSON), &failover)
		for _, c := range failover {
			add(c)
		}
		add(cfg.DefaultProvider)
	default: // direct
		add(model.ProviderCode)
	}

	out := make([]data.Provider, 0, len(codes))
	for _, code := range codes {
		var p data.Provider
		if err := db.Where("provider_code = ? AND deleted = ? AND enabled = ?", code, false, true).First(&p).Error; err == nil {
			if p.Protocol == "" {
				if code == "anthropic" {
					p.Protocol = "anthropic"
				} else {
					p.Protocol = "openai"
				}
			}
			out = append(out, p)
		}
	}
	return out, mode
}
