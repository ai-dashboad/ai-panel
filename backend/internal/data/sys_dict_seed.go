package data

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"gorm.io/gorm"
)

// EnsureSysDict upserts well-known dictionary types and default items (idempotent).
func EnsureSysDict(db *gorm.DB) error {
	return WithLock(context.Background(), db, "sys-dict-seed", 0, func() error {
		return ensureSysDict(db)
	})
}

func ensureSysDict(db *gorm.DB) error {
	now := time.Now()
	types := []SysDictType{
		{TypeCode: DictModelFeature, Name: "Model features", Remark: "Capability flags used by the gateway gate", Enabled: true},
		{TypeCode: DictParamProfile, Name: "Param profiles", Remark: "Top-level JSON field allowlists for same-protocol passthrough", Enabled: true},
		{TypeCode: DictContextPolicy, Name: "Context policy", Remark: "soft = fit only; fail_closed = 400 when prompt fills the window", Enabled: true},
		{TypeCode: DictModelAlias, Name: "Model aliases", Remark: "Client model name → public catalog model id", Enabled: true},
		{TypeCode: DictGatewayFlag, Name: "Gateway flags", Remark: "Misc gateway knobs (caps source_ref, etc.)", Enabled: true},
	}
	for _, t := range types {
		var existing SysDictType
		err := db.Where("type_code = ?", t.TypeCode).First(&existing).Error
		if err == gorm.ErrRecordNotFound {
			t.CreatedAt, t.UpdatedAt = now, now
			if err := db.Create(&t).Error; err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		// Keep admin renames; only ensure enabled types exist.
	}

	openaiChat, _ := json.Marshal([]string{
		"model", "messages", "stream", "stream_options", "temperature", "top_p", "n",
		"max_tokens", "max_completion_tokens", "stop", "presence_penalty", "frequency_penalty",
		"logit_bias", "user", "tools", "tool_choice", "parallel_tool_calls", "response_format",
		"seed", "logprobs", "top_logprobs",
	})
	anthropicMsgs, _ := json.Marshal([]string{
		"model", "messages", "system", "stream", "max_tokens", "temperature", "top_p", "top_k",
		"stop_sequences", "tools", "tool_choice", "metadata", "thinking",
	})
	responsesProf, _ := json.Marshal([]string{
		"model", "input", "instructions", "stream", "max_output_tokens", "temperature", "top_p",
		"tools", "tool_choice", "parallel_tool_calls", "text", "truncation", "user", "metadata",
	})

	items := []SysDictItem{
		{TypeCode: DictModelFeature, ItemCode: "vision", Label: "Vision", Value: "vision", Sort: 10, Enabled: true},
		{TypeCode: DictModelFeature, ItemCode: "function_calling", Label: "Function calling", Value: "function_calling", Sort: 20, Enabled: true},
		{TypeCode: DictModelFeature, ItemCode: "json_mode", Label: "JSON mode", Value: "json_mode", Sort: 30, Enabled: true},
		{TypeCode: DictModelFeature, ItemCode: "reasoning", Label: "Reasoning", Value: "reasoning", Sort: 40, Enabled: true},

		{TypeCode: DictParamProfile, ItemCode: "openai_chat", Label: "OpenAI chat", Value: string(openaiChat), Sort: 10, Enabled: true},
		{TypeCode: DictParamProfile, ItemCode: "anthropic_messages", Label: "Anthropic messages", Value: string(anthropicMsgs), Sort: 20, Enabled: true},
		{TypeCode: DictParamProfile, ItemCode: "openai_responses", Label: "OpenAI responses", Value: string(responsesProf), Sort: 30, Enabled: true},

		{TypeCode: DictContextPolicy, ItemCode: DictItemContextMode, Label: "Mode", Value: ContextPolicySoft, Sort: 10, Enabled: true,
			Remark: "soft | fail_closed"},
	}

	for _, it := range items {
		var existing SysDictItem
		err := db.Where("type_code = ? AND item_code = ?", it.TypeCode, it.ItemCode).First(&existing).Error
		if err == gorm.ErrRecordNotFound {
			it.CreatedAt, it.UpdatedAt = now, now
			if err := db.Create(&it).Error; err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		// Do not overwrite admin-edited values on boot.
	}
	return nil
}

// DictValue returns the value of an enabled dict item, or "" if missing.
func DictValue(db *gorm.DB, typeCode, itemCode string) string {
	var it SysDictItem
	if err := db.Where("type_code = ? AND item_code = ? AND enabled = ?", typeCode, itemCode, true).
		First(&it).Error; err != nil {
		return ""
	}
	return it.Value
}

// ResolveModelAlias maps a client model name through model_alias dict (item_code → value).
// Returns the original name when no alias matches.
func ResolveModelAlias(db *gorm.DB, clientModel string) (public string, hit bool) {
	clientModel = trimSpace(clientModel)
	if clientModel == "" || db == nil {
		return clientModel, false
	}
	var it SysDictItem
	err := db.Where("type_code = ? AND item_code = ? AND enabled = ?", DictModelAlias, clientModel, true).
		First(&it).Error
	if err != nil || it.Value == "" {
		return clientModel, false
	}
	return trimSpace(it.Value), true
}

func trimSpace(s string) string { return strings.TrimSpace(s) }
