package service

import (
	"encoding/json"
	"testing"
)

func TestOpenAIChatToAnthropic(t *testing.T) {
	in := []byte(`{"model":"claude-sonnet-4","messages":[{"role":"system","content":"Be brief"},{"role":"user","content":"Hi"}],"max_tokens":100,"temperature":0.2}`)
	out, err := OpenAIChatToAnthropic(in)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]interface{}
	if err := json.Unmarshal(out, &raw); err != nil {
		t.Fatal(err)
	}
	if raw["model"] != "claude-sonnet-4" {
		t.Fatalf("model=%v", raw["model"])
	}
	if raw["system"] != "Be brief" {
		t.Fatalf("system=%v", raw["system"])
	}
	msgs, _ := raw["messages"].([]interface{})
	if len(msgs) != 1 {
		t.Fatalf("messages len=%d", len(msgs))
	}
	if raw["stream"] != false {
		t.Fatalf("stream should be false")
	}
}

func TestAnthropicToOpenAIChat(t *testing.T) {
	in := []byte(`{"id":"msg_1","type":"message","role":"assistant","content":[{"type":"text","text":"Hello"}],"stop_reason":"end_turn","usage":{"input_tokens":3,"output_tokens":5}}`)
	out, err := AnthropicToOpenAIChat(in, "claude-sonnet-4")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]interface{}
	_ = json.Unmarshal(out, &raw)
	if raw["object"] != "chat.completion" {
		t.Fatalf("object=%v", raw["object"])
	}
	usage := raw["usage"].(map[string]interface{})
	if asInt64(usage["prompt_tokens"]) != 3 || asInt64(usage["completion_tokens"]) != 5 {
		t.Fatalf("usage=%v", usage)
	}
	choices := raw["choices"].([]interface{})
	msg := choices[0].(map[string]interface{})["message"].(map[string]interface{})
	if msg["content"] != "Hello" {
		t.Fatalf("content=%v", msg["content"])
	}
}
