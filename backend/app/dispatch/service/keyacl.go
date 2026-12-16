package service

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

// keyAllowsModel reports whether the API key may call modelID. An empty / missing allow-list
// means "all models". Entries match exactly (case-insensitive) or by trailing wildcard ("claude-*").
// Matching is done on the PUBLIC model name the client sent.
func keyAllowsModel(allowedJSON, modelID string) bool {
	allowedJSON = strings.TrimSpace(allowedJSON)
	if allowedJSON == "" || allowedJSON == "null" || allowedJSON == "[]" {
		return true
	}
	var allowed []string
	if err := json.Unmarshal([]byte(allowedJSON), &allowed); err != nil {
		return false // unparsable restriction: fail closed
	}
	if len(allowed) == 0 {
		return true
	}
	m := strings.ToLower(strings.TrimSpace(modelID))
	for _, a := range allowed {
		a = strings.ToLower(strings.TrimSpace(a))
		switch {
		case a == "":
		case a == "*" || a == m:
			return true
		case strings.HasSuffix(a, "*") && strings.HasPrefix(m, strings.TrimSuffix(a, "*")):
			return true
		}
	}
	return false
}

// keyModelAllowed loads the key's allow-list and checks modelID against it.
func (s *ChatService) keyModelAllowed(keyID, modelID string) bool {
	var k data.APIKey
	if err := s.DB.Select("id", "allowed_models").Where("key_id = ?", keyID).First(&k).Error; err != nil {
		return false
	}
	return keyAllowsModel(k.AllowedModelsJSON, modelID)
}

// filterKeyAllowedModels drops catalog rows not on the caller's API-key allow-list.
// Unauthenticated /v1/models calls are unchanged (no key → no extra filter).
func (s *ChatService) filterKeyAllowedModels(r *http.Request, rows []data.Model) []data.Model {
	_, keyID, ok := s.authenticate(r)
	if !ok || keyID == "" {
		return rows
	}
	var k data.APIKey
	if err := s.DB.Select("id", "allowed_models").Where("key_id = ?", keyID).First(&k).Error; err != nil {
		return nil
	}
	out := make([]data.Model, 0, len(rows))
	for _, m := range rows {
		if keyAllowsModel(k.AllowedModelsJSON, m.ModelID) {
			out = append(out, m)
		}
	}
	return out
}
