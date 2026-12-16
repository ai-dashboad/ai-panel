package service

import "testing"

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
	_, e := c.payloadFor(protoAnthropic)
	if e == nil || e.Status != 400 {
		t.Fatalf("want 400, got %+v", e)
	}
}
