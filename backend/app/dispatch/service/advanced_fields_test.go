package service

import (
	"testing"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

func TestChatNAndResponseFormatRoundTrip(t *testing.T) {
	raw := []byte(`{"model":"m","n":3,"response_format":{"type":"json_object"},"messages":[{"role":"user","content":"hi"}]}`)
	c, err := parseChatReq(raw)
	if err != nil || c.N != 3 || string(c.ResponseFormat) == "" {
		t.Fatalf("parse: %+v err=%v", c, err)
	}
	out := mustMap(t, encodeChatReq(c, false))
	if int(num(out["n"])) != 3 {
		t.Fatalf("n missing: %v", out)
	}
	rf := obj(out["response_format"])
	if str(rf["type"]) != "json_object" {
		t.Fatalf("response_format: %v", out["response_format"])
	}
}

func TestNGreaterThanOneRejectedForAnthropicUpstream(t *testing.T) {
	c := &llmCall{client: protoChat, body: []byte(`{"model":"m","n":2,"messages":[{"role":"user","content":"x"}]}`)}
	_, e := c.payloadFor(protoAnthropic, "anthropic")
	if e == nil || e.Status != 400 {
		t.Fatalf("want 400, got %+v", e)
	}
}

func TestClampMaxTokensForGroqProvider(t *testing.T) {
	high := 64000
	c := &llmCall{
		client:  protoAnthropic,
		body:    []byte(`{"model":"claude-sonnet-4-5","max_tokens":64000,"messages":[{"role":"user","content":"x"}]}`),
		model:   data.Model{ModelID: "claude-sonnet-4-5", MaxOutputTokens: &high},
		modelID: "claude-sonnet-4-5",
	}
	out, e := c.payloadFor(protoChat, "groq")
	if e != nil {
		t.Fatalf("payloadFor: %+v", e)
	}
	raw := mustMap(t, out)
	if got := int(num(raw["max_tokens"])); got != 16384 {
		t.Fatalf("want max_tokens=16384 for groq fallback, got %d", got)
	}
}

func TestClampMaxTokensUsesUpstreamCapsTable(t *testing.T) {
	high := 64000
	c := &llmCall{
		client:  protoAnthropic,
		body:    []byte(`{"model":"claude-sonnet-4-5","max_tokens":64000,"messages":[{"role":"user","content":"x"}]}`),
		model:   data.Model{ModelID: "claude-sonnet-4-5", MaxOutputTokens: &high},
		modelID: "claude-sonnet-4-5",
	}
	c.kp.upModel = "qwen/qwen3.8-27b"
	out, e := c.payloadFor(protoChat, "groq")
	if e != nil {
		t.Fatalf("payloadFor: %+v", e)
	}
	raw := mustMap(t, out)
	if got := int(num(raw["max_tokens"])); got != 16384 {
		t.Fatalf("want max_tokens=16384 from upstream caps, got %d", got)
	}
}
