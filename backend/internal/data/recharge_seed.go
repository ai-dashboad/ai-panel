package data

import (
	"time"

	"gorm.io/gorm"
)

const RechargePlatform = "ai-panel-recharge"

// EnsureRechargeCatalog seeds GPT/Codex/Grok style membership SKUs (first-party, not a third-party provider).
func EnsureRechargeCatalog(db *gorm.DB) error {
	now := time.Now()
	var n int64
	db.Model(&PlatformConfig{}).Where("platform = ?", RechargePlatform).Count(&n)
	if n == 0 {
		_ = db.Create(&PlatformConfig{
			Platform: RechargePlatform, Name: "AI Panel 代充",
			WebhookURL:       "https://ai.dtok.io/api/v1/webhooks/recharge",
			DeliveryTemplate: "您的代充订单 {{order_id}} 已办理完成。\n商品：{{sku_name}}\n如有问题请联系管理员。",
			AutoCreateUser:   false, AutoDelivery: false, Enabled: true,
			CreatedAt: now, UpdatedAt: now,
		}).Error
	}

	skus := []ProductSKU{
		{Platform: RechargePlatform, SKU: "gpt-plus-month", Name: "Plus 会员", Description: "官方 $20 档；支持年付；含 Codex 基础配额", Category: "gpt_membership", PriceCNY: 149, OfficialUSD: 20, Badge: "热销 · 1x", SortOrder: 10, QuotaType: "subscription", ValidityDays: 30},
		{Platform: RechargePlatform, SKU: "gpt-plus-year", Name: "Plus 年付", Description: "Plus 会员年付优惠档", Category: "gpt_membership", PriceCNY: 1650, OfficialUSD: 240, Badge: "年付", SortOrder: 15, QuotaType: "subscription", ValidityDays: 365},
		{Platform: RechargePlatform, SKU: "gpt-pro-100", Name: "Pro 100", Description: "10x 配额；高频对话与 Codex 开发主力档", Category: "gpt_membership", PriceCNY: 729, OfficialUSD: 100, Badge: "10x 配额", SortOrder: 20, QuotaType: "subscription", ValidityDays: 30},
		{Platform: RechargePlatform, SKU: "gpt-pro-200", Name: "Pro 200", Description: "20x 配额；重度 Codex 编程与连续工程任务", Category: "gpt_membership", PriceCNY: 1399, OfficialUSD: 200, Badge: "20x 配额", SortOrder: 30, QuotaType: "subscription", ValidityDays: 30},
		{Platform: RechargePlatform, SKU: "gpt-pro-500", Name: "Pro 500", Description: "50x 配额；旗舰满配额度与极速通道", Category: "gpt_membership", PriceCNY: 3699, OfficialUSD: 500, Badge: "50x 配额", SortOrder: 40, QuotaType: "subscription", ValidityDays: 30},
		{Platform: RechargePlatform, SKU: "codex-pack-250", Name: "Codex 额度 250", Description: "Codex 补充额度包 250", Category: "codex_pack", PriceCNY: 99, OfficialUSD: 0, Badge: "额度包", SortOrder: 50, QuotaType: "credits", ValidityDays: 90},
		{Platform: RechargePlatform, SKU: "codex-pack-500", Name: "Codex 额度 500", Description: "Codex 补充额度包 500", Category: "codex_pack", PriceCNY: 188, OfficialUSD: 0, Badge: "额度包", SortOrder: 60, QuotaType: "credits", ValidityDays: 90},
		{Platform: RechargePlatform, SKU: "codex-pack-1000", Name: "Codex 额度 1000", Description: "Codex 补充额度包 1000", Category: "codex_pack", PriceCNY: 350, OfficialUSD: 0, Badge: "额度包", SortOrder: 70, QuotaType: "credits", ValidityDays: 90},
		{Platform: RechargePlatform, SKU: "grok-half", Name: "xAI Grok 半价档", Description: "Grok 代充半价入口档", Category: "grok", PriceCNY: 135, OfficialUSD: 0, Badge: "半价", SortOrder: 80, QuotaType: "subscription", ValidityDays: 30},
		{Platform: RechargePlatform, SKU: "grok-standard", Name: "xAI Grok 常规档", Description: "Grok 代充常规档起", Category: "grok", PriceCNY: 265, OfficialUSD: 0, Badge: "常规", SortOrder: 90, QuotaType: "subscription", ValidityDays: 30},
		{Platform: RechargePlatform, SKU: "finished-account", Name: "成品号 / 核验 / 开票", Description: "成品号、账号核验与开票等增值保障", Category: "finished_account", PriceCNY: 30, OfficialUSD: 0, Badge: "增值", SortOrder: 100, QuotaType: "service", ValidityDays: 30},
	}
	for _, s := range skus {
		var existing ProductSKU
		if err := db.Where("platform = ? AND sku = ?", s.Platform, s.SKU).First(&existing).Error; err != nil {
			s.Enabled = true
			s.CreatedAt, s.UpdatedAt = now, now
			if err := db.Create(&s).Error; err != nil {
				return err
			}
			continue
		}
		_ = db.Model(&existing).Updates(map[string]interface{}{
			"name": s.Name, "description": s.Description, "category": s.Category,
			"price_cny": s.PriceCNY, "official_usd": s.OfficialUSD, "badge": s.Badge,
			"sort_order": s.SortOrder, "quota_type": s.QuotaType, "validity_days": s.ValidityDays,
			"enabled": true, "updated_at": now,
		}).Error
	}
	return nil
}
