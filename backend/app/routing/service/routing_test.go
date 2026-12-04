package service

import (
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestResolveProviderCandidatesFailover(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	_ = db.AutoMigrate(&data.Provider{}, &data.Model{}, &data.ModelGroup{}, &data.ModelGroupMember{}, &data.RoutingConfig{})
	now := time.Now()
	_ = db.Create(&data.Provider{ProviderCode: "openai", ProviderName: "OpenAI", BaseURL: "https://api.openai.com/v1", Protocol: "openai", Enabled: true, CreatedAt: now, UpdatedAt: now}).Error
	_ = db.Create(&data.Provider{ProviderCode: "deepseek", ProviderName: "DeepSeek", BaseURL: "https://api.deepseek.com", Protocol: "openai", Enabled: true, CreatedAt: now, UpdatedAt: now}).Error
	anth := data.Provider{ProviderCode: "anthropic", ProviderName: "Anthropic", BaseURL: "https://api.anthropic.com", Protocol: "anthropic", Enabled: true, CreatedAt: now, UpdatedAt: now}
	_ = db.Create(&anth).Error
	_ = db.Model(&anth).Update("enabled", false).Error
	_ = db.Create(&data.RoutingConfig{
		ID: 1, Mode: "routing", DefaultProvider: "openai",
		FailoverJSON: `["anthropic","deepseek"]`, UpdatedAt: now,
	}).Error
	model := data.Model{ModelID: "gpt-4o", ProviderCode: "openai", Enabled: true}
	list, mode := ResolveProviderCandidates(db, model)
	if mode != "routing" {
		t.Fatalf("mode=%s", mode)
	}
	if len(list) != 2 {
		t.Fatalf("expected openai+deepseek (anthropic disabled), got %d", len(list))
	}
	if list[0].ProviderCode != "openai" || list[1].ProviderCode != "deepseek" {
		t.Fatalf("order=%v %v", list[0].ProviderCode, list[1].ProviderCode)
	}
}
