package data

// AllModels lists every application table model in a stable order.
//
// It is the single source of truth for: the v1 baseline migration, the schema drift check
// (VerifySchema), sequence repair on PostgreSQL (ResetSequences) and the SQLite -> PostgreSQL
// copy tool. The migration bookkeeping table (SchemaMigration) is intentionally NOT listed.
//
// Adding a model here without adding a migration that creates its table makes VerifySchema fail
// at startup on existing databases, which is the point: schema changes must ship as a migration
// (see migrations.go and docs/DATABASE.md).
func AllModels() []interface{} {
	ms := []interface{}{
		&User{},
		&InviteCode{},
		&APIKey{},
		&Provider{},
		&Model{},
		&ModelGroup{},
		&ModelGroupMember{},
		&ModelLabel{},
		&BillingAccount{},
		&BillingRecord{},
		&BalanceHold{},
		&PoolAccount{},
		&QuotaLedger{},
		&AlertConfig{},
		&AlertEvent{},
		&ProviderAPIKey{},
		&ModelMapping{},
		&MCPServer{},
		&Skill{},
		&Prompt{},
		&Session{},
		&SessionTurn{},
		&RoutingConfig{},
		&RequestLog{},
		&PlatformConfig{},
		&ProductSKU{},
		&ExternalOrder{},
		&DeliveryLog{},
		&SubscriptionRequest{},
		&SubscriptionPlan{},
		&PaymentOrder{},
		&PaymentSetting{},
		&SystemSetting{},
		&SysDictType{},
		&SysDictItem{},
		&UpstreamModelCap{},
	}
	// auth feature groups own their model lists (and migrations v2 / v3) in separate files
	ms = append(ms, authCoreModels()...)
	ms = append(ms, authAltModels()...)
	ms = append(ms, supportModels()...)
	return ms
}
