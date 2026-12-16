package service

import (
	"encoding/json"
	"strings"
	"testing"
)

func mustMap(t *testing.T, b []byte) map[string]any {
	t.Helper()
	m, err := jsonMap(b)
	if err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return m
}

const chatRich = `{
 "model":"m","max_tokens":77,"temperature":0.3,"stop":["END"],
 "messages":[
  {"role":"system","content":"S1"},
  {"role":"developer","content":"S2"},
  {"role":"user","content":[{"type":"text","text":"look"},
     {"type":"image_url","image_url":{"url":"data:image/png;base64,AAAA"}},
     {"type":"image_url","image_url":{"url":"https://x.test/a.jpg"}}]},
  {"role":"assistant","content":"calling","tool_calls":[{"id":"c1","type":"function","function":{"name":"f","arguments":"{\"a\":1}"}}]},
  {"role":"tool","tool_call_id":"c1","content":"res1"},
  {"role":"user","content":"thanks"}
 ],
 "tools":[{"type":"function","function":{"name":"f","description":"d","parameters":{"type":"object"}}}],
 "tool_choice":"required"}`

func TestChatToAnthropicRequest(t *testing.T) {
	out, err := OpenAIChatToAnthropic([]byte(chatRich))
	if err != nil {
		t.Fatal(err)
	}
	m := mustMap(t, out)
	if m["system"] != "S1\n\nS2" || num(m["max_tokens"]) != 77 || m["stream"] != false {
		t.Fatalf("top-level wrong: %s", out)
	}
	if seq := arr(m["stop_sequences"]); len(seq) != 1 || seq[0] != "END" {
		t.Fatalf("stop_sequences: %s", out)
	}
	msgs := arr(m["messages"])
	// user(image,image,text) / assistant(text,tool_use) / user(tool_result, text) -> alternating
	if len(msgs) != 3 {
		t.Fatalf("want 3 alternating messages, got %d: %s", len(msgs), out)
	}
	u1 := arr(obj(msgs[0])["content"])
	img1, img2 := obj(obj(u1[1])["source"]), obj(obj(u1[2])["source"])
	if str(img1["type"]) != "base64" || str(img1["media_type"]) != "image/png" || str(img1["data"]) != "AAAA" {
		t.Fatalf("base64 image: %v", img1)
	}
	if str(img2["type"]) != "url" || str(img2["url"]) != "https://x.test/a.jpg" {
		t.Fatalf("url image: %v", img2)
	}
	a := arr(obj(msgs[1])["content"])
	tu := obj(a[1])
	if str(tu["type"]) != "tool_use" || str(tu["id"]) != "c1" || num(obj(tu["input"])["a"]) != 1 {
		t.Fatalf("tool_use must carry parsed JSON input: %v", tu)
	}
	u2 := arr(obj(msgs[2])["content"])
	if str(obj(u2[0])["type"]) != "tool_result" || str(obj(u2[0])["tool_use_id"]) != "c1" || str(obj(u2[1])["type"]) != "text" {
		t.Fatalf("tool_result must come first: %v", u2)
	}
	if tc := obj(m["tool_choice"]); str(tc["type"]) != "any" {
		t.Fatalf("tool_choice: %v", tc)
	}
	tools := arr(m["tools"])
	if str(obj(tools[0])["name"]) != "f" || obj(obj(tools[0])["input_schema"])["type"] != "object" {
		t.Fatalf("tools: %v", tools)
	}
}

const anthRich = `{
 "model":"m","max_tokens":50,"system":[{"type":"text","text":"A"},{"type":"text","text":"B"}],
 "messages":[
  {"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/jpeg","data":"QkJC"}},{"type":"text","text":"what"}]},
  {"role":"assistant","content":[{"type":"thinking","thinking":"hmm","signature":"s"},{"type":"tool_use","id":"tu1","name":"f","input":{"k":"v"}}]},
  {"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":[{"type":"text","text":"ok"}]}]}
 ],
 "tools":[{"name":"f","description":"d","input_schema":{"type":"object"}}],
 "tool_choice":{"type":"tool","name":"f"},"stop_sequences":["X"]}`

func TestAnthropicToChatAndResponsesRequest(t *testing.T) {
	c, err := parseAnthropicReq([]byte(anthRich))
	if err != nil {
		t.Fatal(err)
	}
	m := mustMap(t, encodeChatReq(c, true))
	if m["stream"] != true || obj(m["stream_options"])["include_usage"] != true {
		t.Fatalf("stream flags: %v", m)
	}
	msgs := arr(m["messages"])
	if obj(msgs[0])["role"] != "system" || obj(msgs[0])["content"] != "A\n\nB" {
		t.Fatalf("system: %v", msgs[0])
	}
	img := obj(arr(obj(msgs[1])["content"])[0])
	if str(obj(img["image_url"])["url"]) != "data:image/jpeg;base64,QkJC" {
		t.Fatalf("image: %v", img)
	}
	asst := obj(msgs[2])
	call := obj(arr(asst["tool_calls"])[0])
	if str(call["id"]) != "tu1" || str(obj(call["function"])["arguments"]) != `{"k":"v"}` {
		t.Fatalf("tool_calls: %v", asst)
	}
	// Thinking is preserved as bracketed text when crossing to chat (no native field).
	if content, _ := asst["content"].(string); !strings.Contains(content, "[thinking]") || !strings.Contains(content, "hmm") {
		t.Fatalf("thinking block must be preserved as text, content=%v", asst["content"])
	}
	tool := obj(msgs[3])
	if tool["role"] != "tool" || tool["tool_call_id"] != "tu1" || tool["content"] != "ok" {
		t.Fatalf("tool result: %v", tool)
	}
	if tc := obj(m["tool_choice"]); str(obj(tc["function"])["name"]) != "f" {
		t.Fatalf("tool_choice: %v", m["tool_choice"])
	}
	if stop := arr(m["stop"]); len(stop) != 1 || stop[0] != "X" {
		t.Fatalf("stop: %v", m["stop"])
	}

	r := mustMap(t, encodeResponsesReq(c, false))
	if r["instructions"] != "A\n\nB" || num(r["max_output_tokens"]) != 50 {
		t.Fatalf("responses top-level: %v", r)
	}
	types := []string{}
	for _, it := range arr(r["input"]) {
		im := obj(it)
		if ty := str(im["type"]); ty != "" {
			types = append(types, ty)
		} else {
			types = append(types, str(im["role"]))
		}
	}
	if strings.Join(types, ",") != "user,assistant,function_call,function_call_output" {
		t.Fatalf("input items: %v", types)
	}
	if obj(r["tool_choice"])["name"] != "f" {
		t.Fatalf("tool_choice: %v", r["tool_choice"])
	}
}

func TestResponsesRequestRoundTripToChat(t *testing.T) {
	body := `{"model":"m","instructions":"I","input":[
	  {"role":"developer","content":"D"},
	  {"role":"user","content":[{"type":"input_text","text":"hi"},{"type":"input_image","image_url":"https://x/y.png"}]},
	  {"type":"function_call","call_id":"c9","name":"f","arguments":"{}"},
	  {"type":"function_call_output","call_id":"c9","output":"done"}],
	  "tools":[{"type":"function","name":"f","parameters":{"type":"object"}},{"type":"web_search"}],
	  "tool_choice":"required","max_output_tokens":9}`
	c, err := parseResponsesReq([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if c.System != "I\n\nD" || c.MaxTokens != 9 || len(c.Tools) != 1 || c.ToolChoice.Mode != "any" {
		t.Fatalf("%+v", c)
	}
	m := mustMap(t, encodeChatReq(c, false))
	if m["tool_choice"] != "required" || num(m["max_tokens"]) != 9 {
		t.Fatalf("%v", m)
	}
	msgs := arr(m["messages"])
	roles := []string{}
	for _, x := range msgs {
		roles = append(roles, str(obj(x)["role"]))
	}
	if strings.Join(roles, ",") != "system,user,assistant,tool" {
		t.Fatalf("roles=%v", roles)
	}
}

func TestResponseConversionKeepsToolsAndUsage(t *testing.T) {
	anth := `{"id":"msg_1","type":"message","role":"assistant","model":"c","content":[{"type":"text","text":"hi"},{"type":"tool_use","id":"tu","name":"f","input":{"a":1}}],"stop_reason":"tool_use","usage":{"input_tokens":3,"output_tokens":4,"cache_read_input_tokens":10,"cache_creation_input_tokens":2}}`
	r, err := parseAnthropicResp([]byte(anth))
	if err != nil {
		t.Fatal(err)
	}
	if r.Stop != stopTools || r.Usage != (cUsage{In: 3, Out: 4, CacheRead: 10, CacheWrite: 2}) {
		t.Fatalf("%+v", r)
	}
	chat := mustMap(t, encodeChatResp(r, "m", "chatcmpl-1"))
	ch := obj(arr(chat["choices"])[0])
	if ch["finish_reason"] != "tool_calls" {
		t.Fatalf("%v", ch)
	}
	u := obj(chat["usage"])
	if num(u["prompt_tokens"]) != 15 || num(u["completion_tokens"]) != 4 || num(obj(u["prompt_tokens_details"])["cached_tokens"]) != 10 {
		t.Fatalf("usage: %v", u)
	}
	call := obj(arr(obj(ch["message"])["tool_calls"])[0])
	if str(obj(call["function"])["arguments"]) != `{"a":1}` {
		t.Fatalf("%v", call)
	}
	resp := mustMap(t, encodeResponsesResp(r, "m", "resp_1"))
	if len(arr(resp["output"])) != 2 || num(obj(resp["usage"])["input_tokens"]) != 15 {
		t.Fatalf("%v", resp)
	}
}

func TestUpstreamErrorParsing(t *testing.T) {
	e := parseUpstreamError(401, []byte(`{"error":{"message":"bad key sk-secret-1","type":"x","code":"invalid_api_key"}}`), "sk-secret-1")
	if strings.Contains(e.Message, "sk-secret-1") || e.Code != "invalid_api_key" {
		t.Fatalf("%+v", e)
	}
	e = parseUpstreamError(529, []byte(`{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`), "")
	if e.Message != "Overloaded" || e.Kind != "overloaded_error" {
		t.Fatalf("%+v", e)
	}
	e = parseUpstreamError(502, []byte("<html>bad gateway</html>"), "")
	if !strings.Contains(e.Message, "bad gateway") {
		t.Fatalf("%+v", e)
	}
	var out map[string]any
	_ = json.Unmarshal(errorBody(protoAnthropic, newErr(429, "slow")), &out)
	if out["type"] != "error" || obj(out["error"])["type"] != "rate_limit_error" {
		t.Fatalf("%v", out)
	}
	_ = json.Unmarshal(errorBody(protoChat, newErr(429, "slow")), &out)
	if obj(out["error"])["code"] != "rate_limit_exceeded" {
		t.Fatalf("%v", out)
	}
}

func TestClassify(t *testing.T) {
	retry := []int{401, 403, 408, 429, 500, 502, 503, 504, 529}
	noRetry := []int{400, 404, 409, 413, 422}
	for _, s := range retry {
		if !classify(s) {
			t.Errorf("%d should fail over", s)
		}
	}
	for _, s := range noRetry {
		if classify(s) {
			t.Errorf("%d must not fail over", s)
		}
	}
}

func TestSSEReader(t *testing.T) {
	in := ": comment\r\nevent: a\r\ndata: 1\r\ndata: 2\r\n\r\ndata: [DONE]\n\n\n\ndata: tail"
	rd := newSSEReader(strings.NewReader(in))
	var got []sseEvent
	for {
		ev, err := rd.Next()
		if err != nil {
			break
		}
		got = append(got, ev)
	}
	if len(got) != 3 || got[0] != (sseEvent{"a", "1\n2"}) || got[1].Data != "[DONE]" || got[2].Data != "tail" {
		t.Fatalf("%+v", got)
	}
}
