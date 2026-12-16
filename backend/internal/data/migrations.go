package data

import "gorm.io/gorm"

// builtinMigrations is the ordered list of schema migrations. Rules:
//
//  1. Append only. Never edit, reorder or delete a shipped migration; versions are permanent.
//  2. Every schema change (new table/column/index, type change) ships as a NEW migration.
//     Changing a model struct without one makes VerifySchema fail at startup on existing
//     databases (fresh databases still work because v1 AutoMigrates the current models).
//  3. A migration must be idempotent. Prefer explicit DDL (tx.Migrator(), tx.Exec) for anything
//     beyond adding tables/columns; destructive steps (DROP, type narrowing) need review.
func builtinMigrations() []Migration {
	return []Migration{
		{Version: 1, Name: "baseline: all application tables", Up: migrateV1Baseline},
		{Version: 2, Name: "auth core: login events, account recovery tokens, TOTP, backup codes", Up: migrateV2AuthCore},
		{Version: 3, Name: "auth alt: passkeys, QR login, OAuth identities", Up: migrateV3AuthAlt},
		{Version: 4, Name: "support: contact identities, bind codes, notification prefs and log", Up: migrateV4Support},
		{Version: 5, Name: "user: force-change flag for admin resets", Up: migrateV5UserMustChange},
		{Version: 6, Name: "subscription: plan catalog for approve-time quota credit", Up: migrateV6SubscriptionPlan},
		{Version: 7, Name: "sys dict + upstream model caps + provider key base_url", Up: migrateV7SysDictAndCaps},
		{Version: 8, Name: "support: Discord↔Chatwoot channel thread map", Up: migrateV8SupportThread},
		{Version: 9, Name: "system: operator settings (SMTP, public URL, OAuth, Turnstile, login throttle)", Up: migrateV9SystemSettings},
		{Version: 10, Name: "user: token_version for session revoke + invite codes", Up: migrateV10AuthSessionInvite},
	}
}

// migrateV10AuthSessionInvite adds t_user.token_version and t_invite_code for registration invites.
func migrateV10AuthSessionInvite(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&User{}); err != nil {
		return err
	}
	return tx.AutoMigrate(&InviteCode{})
}

// migrateV9SystemSettings adds t_system_setting for console-editable operator config.
func migrateV9SystemSettings(tx *gorm.DB) error {
	return tx.AutoMigrate(&SystemSetting{})
}

// migrateV5UserMustChange adds t_user.must_change_password (NOT NULL DEFAULT false; additive).
func migrateV5UserMustChange(tx *gorm.DB) error { return tx.AutoMigrate(&User{}) }

// migrateV6SubscriptionPlan adds t_subscription_plan and optional plan_code on requests.
func migrateV6SubscriptionPlan(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&SubscriptionPlan{}, &SubscriptionRequest{}); err != nil {
		return err
	}
	return nil
}

// migrateV7SysDictAndCaps adds maintainable system dictionaries, upstream capability
// rows, and optional per-key BaseURL for multi-endpoint key pools.
func migrateV7SysDictAndCaps(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&SysDictType{}, &SysDictItem{}, &UpstreamModelCap{}, &ProviderAPIKey{}); err != nil {
		return err
	}
	return nil
}

// migrateV8SupportThread adds Discord↔Chatwoot thread mapping for the in-process relay.
func migrateV8SupportThread(tx *gorm.DB) error {
	return tx.AutoMigrate(&SupportChannelThread{})
}

// LatestMigrationVersion is the highest version this binary knows.
func LatestMigrationVersion() int {
	ms := builtinMigrations()
	return ms[len(ms)-1].Version
}

// migrateV1Baseline creates every application table. On a database that already has them (a
// production DB created by the old "AutoMigrate on every boot" code) it only adds missing
// columns/indexes, exactly what the old startup did, so adoption is lossless.
func migrateV1Baseline(tx *gorm.DB) error {
	return tx.AutoMigrate(AllModels()...)
}
