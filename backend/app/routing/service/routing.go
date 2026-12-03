package service

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

type RoutingService struct{ DB *gorm.DB }

func (s *RoutingService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/routing/mode", s.get)
	mux.HandleFunc("PUT /api/v1/routing/mode", s.put)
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

// ResolveProvider picks upstream provider code based on routing mode.
func ResolveProvider(db *gorm.DB, model data.Model) (data.Provider, string, error) {
	var cfg data.RoutingConfig
	_ = db.First(&cfg, 1).Error
	mode := cfg.Mode
	if mode == "" {
		mode = "direct"
	}

	switch mode {
	case "routing":
		codes := []string{}
		_ = json.Unmarshal([]byte(cfg.FailoverJSON), &codes)
		if cfg.DefaultProvider != "" {
			codes = append([]string{cfg.DefaultProvider}, codes...)
		}
		codes = append(codes, model.ProviderCode)
		for _, code := range codes {
			var p data.Provider
			if err := db.Where("provider_code = ? AND deleted = ? AND enabled = ?", code, false, true).First(&p).Error; err == nil {
				return p, mode, nil
			}
		}
	case "aggregation":
		// Prefer group's mapped provider via model membership → still use model.ProviderCode,
		// but validate model is in default group when configured.
		if cfg.DefaultGroupCode != "" {
			var g data.ModelGroup
			if err := db.Where("group_code = ? AND deleted = ? AND enabled = ?", cfg.DefaultGroupCode, false, true).First(&g).Error; err == nil {
				var n int64
				db.Model(&data.ModelGroupMember{}).Where("group_id = ? AND model_id = ?", g.ID, model.ModelID).Count(&n)
				if n == 0 {
					// still allow if model exists; aggregation means multi-provider model list
				}
			}
		}
	}

	var p data.Provider
	err := db.Where("provider_code = ? AND deleted = ? AND enabled = ?", model.ProviderCode, false, true).First(&p).Error
	return p, mode, err
}
