package service

import (
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mockupstream"
)

func TestKeyAllowsModelMatching(t *testing.T) {
	cases := []struct {
		allowed, model string
		want           bool
	}{
		{"", "gpt-4o", true},
		{"[]", "gpt-4o", true},
		{"null", "gpt-4o", true},
		{`["gpt-4o"]`, "gpt-4o", true},
		{`["GPT-4o"]`, "gpt-4o", true},
		{`["gpt-4o"]`, "gpt-4o-mini", false},
		{`["claude-*"]`, "claude-sonnet-4", true},
		{`["claude-*"]`, "gpt-4o", false},
		{`["*"]`, "anything", true},
		{`not json`, "gpt-4o", false}, // fail closed
	}
	for _, c := range cases {
		if got := keyAllowsModel(c.allowed, c.model); got != c.want {
			t.Errorf("keyAllowsModel(%q,%q)=%v want %v", c.allowed, c.model, got, c.want)
		}
	}
}

func TestExpiredKeyRejectedAndModelAllowListEnforced(t *testing.T) {
	for _, client := range allProtos {
		t.Run(string(client), func(t *testing.T) {
			e := newEnv(t)
			mock := e.setup(mockupstream.Config{})
			body := buildReq(client, "m1", "", "hi", false, false)

			if r := e.do(clientPath(client), body, clientHeaders(client)); r.StatusCode != 200 {
				t.Fatalf("baseline %d %s", r.StatusCode, readBody(t, r))
			}

			// model not in the allow-list -> 403 and the upstream is never called
			before := len(mock.Requests())
			e.db.Model(&data.APIKey{}).Where("key_id = ?", "key1").Update("allowed_models", `["other-*"]`)
			r := e.do(clientPath(client), body, clientHeaders(client))
			if r.StatusCode != 403 {
				t.Fatalf("allow-list: status %d want 403: %s", r.StatusCode, readBody(t, r))
			}
			if len(mock.Requests()) != before {
				t.Fatal("upstream was called for a disallowed model")
			}
			e.db.Model(&data.APIKey{}).Where("key_id = ?", "key1").Update("allowed_models", `["m1"]`)
			if r := e.do(clientPath(client), body, clientHeaders(client)); r.StatusCode != 200 {
				t.Fatalf("allowed model: %d %s", r.StatusCode, readBody(t, r))
			}

			// expired key -> 401
			past := time.Now().Add(-time.Minute)
			e.db.Model(&data.APIKey{}).Where("key_id = ?", "key1").Update("expires_at", &past)
			if r := e.do(clientPath(client), body, clientHeaders(client)); r.StatusCode != 401 {
				t.Fatalf("expired: status %d want 401: %s", r.StatusCode, readBody(t, r))
			}
			future := time.Now().Add(time.Hour)
			e.db.Model(&data.APIKey{}).Where("key_id = ?", "key1").Update("expires_at", &future)
			if r := e.do(clientPath(client), body, clientHeaders(client)); r.StatusCode != 200 {
				t.Fatalf("unexpired: %d %s", r.StatusCode, readBody(t, r))
			}
		})
	}
}
