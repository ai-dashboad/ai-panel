package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ---------- request: chat -> canonical ----------

func parseChatReq(body []byte) (*cReq, error) {
	raw, err := jsonMap(body)
	if err != nil {
		return nil, err
	}
	c := &cReq{Model: str(raw["model"])}
	c.Stream, _ = raw["stream"].(bool)
	c.Temperature, c.TopP = fptr(raw["temperature"]), fptr(raw["top_p"])
	if n := num(raw["max_completion_tokens"]); n > 0 {
		c.MaxTokens = int(n)
	} else if n := num(raw["max_tokens"]); n > 0 {
		c.MaxTokens = int(n)
	}
	switch st := raw["stop"].(type) {
	case string:
		c.Stop = []string{st}
	case []any:
		for _, s := range st {
			if x := str(s); x != "" {
				c.Stop = append(c.Stop, x)
			}
		}
	}
	var sys []string
	for _, it := range arr(raw["messages"]) {
		m := obj(it)
		if m == nil {
			continue
		}
		switch str(m["role"]) {
		case "system", "developer":
			if t := textOfParts(m["content"]); t != "" {
				sys = append(sys, t)
			}
		case "user":
			c.Messages = append(c.Messages, cMsg{Role: "user", Parts: chatContentParts(m["content"])})
		case "assistant":
			parts := chatContentParts(m["content"])
			for _, tc := range arr(m["tool_calls"]) {
				t := obj(tc)
				fn := obj(t["function"])
				parts = append(parts, cPart{Kind: "tool_use", ID: str(t["id"]), Name: str(fn["name"]), Args: str(fn["arguments"])})
			}
			c.Messages = append(c.Messages, cMsg{Role: "assistant", Parts: parts})
		case "tool":
			c.Messages = append(c.Messages, cMsg{Role: "user", Parts: []cPart{
				{Kind: "tool_result", ForID: str(m["tool_call_id"]), Text: textOfParts(m["content"])}}})
		}
	}
	c.System = strings.Join(sys, "\n\n")
	for _, it := range arr(raw["tools"]) {
		t := obj(it)
		fn := obj(t["function"])
		if str(t["type"]) != "function" || fn == nil {
			continue
		}
		ct := cTool{Name: str(fn["name"]), Description: str(fn["description"])}
		if p, ok := fn["parameters"]; ok {
			ct.Schema = marshal(p)
		}
		c.Tools = append(c.Tools, ct)
	}
	switch tc := raw["tool_choice"].(type) {
	case string:
		switch tc {
		case "none":
			c.ToolChoice = &cToolChoice{Mode: "none"}
		case "required":
			c.ToolChoice = &cToolChoice{Mode: "any"}
		case "auto":
			c.ToolChoice = &cToolChoice{Mode: "auto"}
		}
	case map[string]any:
		if n := str(obj(tc["function"])["name"]); n != "" {
			c.ToolChoice = &cToolChoice{Mode: "tool", Name: n}
		}
	}
	if n := int(num(raw["n"])); n > 0 {
		c.N = n
	}
	if rf := raw["response_format"]; rf != nil {
		c.ResponseFormat = marshal(rf)
	}
	return c, nil
}

func chatContentParts(v any) []cPart {
	switch t := v.(type) {
	case string:
		if t == "" {
			return nil
		}
		return []cPart{{Kind: "text", Text: t}}
	case []any:
		var out []cPart
		for _, it := range t {
			m := obj(it)
			switch str(m["type"]) {
			case "text":
				out = append(out, cPart{Kind: "text", Text: str(m["text"])})
			case "image_url":
				u := ""
				if s, ok := m["image_url"].(string); ok {
					u = s
				} else {
					u = str(obj(m["image_url"])["url"])
				}
				if u != "" {
					out = append(out, imageFromURL(u))
				}
			}
		}
		return out
	}
	return nil
}

// ---------- request: canonical -> chat ----------

func encodeChatReq(c *cReq, stream bool) []byte {
	var msgs []any
	if c.System != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": c.System})
	}
	for _, m := range c.Messages {
		switch m.Role {
		case "assistant":
			msg := map[string]any{"role": "assistant"}
			text := joinText(m.Parts)
			// Preserve Anthropic thinking as visible text when crossing to chat (no native field).
			for _, p := range m.Parts {
				if p.Kind == "thinking" && strings.TrimSpace(p.Text) != "" {
					if text != "" {
						text = "[thinking]\n" + p.Text + "\n[/thinking]\n" + text
					} else {
						text = "[thinking]\n" + p.Text + "\n[/thinking]"
					}
				}
			}
			var calls []any
			for _, p := range partsOfKind(m.Parts, "tool_use") {
				calls = append(calls, map[string]any{"id": p.ID, "type": "function",
					"function": map[string]any{"name": p.Name, "arguments": argsJSON(p.Args)}})
			}
			if text != "" || len(calls) == 0 {
				msg["content"] = text
			} else {
				msg["content"] = nil
			}
			if len(calls) > 0 {
				msg["tool_calls"] = calls
			}
			msgs = append(msgs, msg)
		default:
			// tool results first (they must directly follow the assistant tool_calls)
			for _, p := range partsOfKind(m.Parts, "tool_result") {
				content := p.Text
				if p.IsError && content != "" {
					content = "Error: " + content
				}
				msgs = append(msgs, map[string]any{"role": "tool", "tool_call_id": p.ForID, "content": content})
			}
			var content []any
			hasImage := false
			for _, p := range m.Parts {
				switch p.Kind {
				case "text":
					content = append(content, map[string]any{"type": "text", "text": p.Text})
				case "image":
					hasImage = true
					content = append(content, map[string]any{"type": "image_url", "image_url": map[string]any{"url": p.imageURL()}})
				}
			}
			switch {
			case len(content) == 0:
			case !hasImage:
				msgs = append(msgs, map[string]any{"role": "user", "content": joinText(m.Parts)})
			default:
				msgs = append(msgs, map[string]any{"role": "user", "content": content})
			}
		}
	}
	out := map[string]any{"model": c.Model, "messages": msgs, "stream": stream}
	if stream {
		out["stream_options"] = map[string]any{"include_usage": true}
	}
	if c.MaxTokens > 0 {
		out["max_tokens"] = c.MaxTokens
	}
	if c.Temperature != nil {
		out["temperature"] = *c.Temperature
	}
	if c.TopP != nil {
		out["top_p"] = *c.TopP
	}
	if len(c.Stop) > 0 {
		out["stop"] = c.Stop
	}
	if len(c.Tools) > 0 {
		var tools []any
		for _, t := range c.Tools {
			fn := map[string]any{"name": t.Name}
			if t.Description != "" {
				fn["description"] = t.Description
			}
			if len(t.Schema) > 0 {
				fn["parameters"] = json.RawMessage(t.Schema)
			}
			tools = append(tools, map[string]any{"type": "function", "function": fn})
		}
		out["tools"] = tools
	}
	if tc := c.ToolChoice; tc != nil && len(c.Tools) > 0 {
		switch tc.Mode {
		case "none":
			out["tool_choice"] = "none"
		case "any":
			out["tool_choice"] = "required"
		case "tool":
			out["tool_choice"] = map[string]any{"type": "function", "function": map[string]any{"name": tc.Name}}
		default:
			out["tool_choice"] = "auto"
		}
	}
	if c.N > 1 {
		out["n"] = c.N
	}
	if len(c.ResponseFormat) > 0 {
		out["response_format"] = json.RawMessage(c.ResponseFormat)
	}
	return marshal(out)
}

// injectIncludeUsage sets stream_options.include_usage=true on a raw chat body,
// preserving every other field. It reports whether the client had asked for usage.
func injectIncludeUsage(body []byte) (out []byte, clientWanted bool, err error) {
	raw, err := jsonMap(body)
	if err != nil {
		return nil, false, err
	}
	so := obj(raw["stream_options"])
	if so == nil {
		so = map[string]any{}
	}
	clientWanted, _ = so["include_usage"].(bool)
	so["include_usage"] = true
	raw["stream_options"] = so
	return marshal(raw), clientWanted, nil
}

// ---------- response: chat <-> canonical ----------

func chatUsageOf(u map[string]any) cUsage {
	if u == nil {
		return cUsage{}
	}
	prompt, out := num(u["prompt_tokens"]), num(u["completion_tokens"])
	cached := num(obj(u["prompt_tokens_details"])["cached_tokens"])
	if prompt == 0 && out == 0 {
		prompt, out = num(u["input_tokens"]), num(u["output_tokens"]) // tolerant of compat vendors
	}
	if cached > prompt {
		cached = prompt
	}
	return cUsage{In: prompt - cached, Out: out, CacheRead: cached}
}

func parseChatResp(body []byte) (*cResp, error) {
	raw, err := jsonMap(body)
	if err != nil {
		return nil, err
	}
	if eo := obj(raw["error"]); eo != nil {
		return nil, fmt.Errorf("%s", str(eo["message"]))
	}
	choices := arr(raw["choices"])
	if len(choices) == 0 {
		return nil, fmt.Errorf("chat response has no choices")
	}
	ch := obj(choices[0])
	msg := obj(ch["message"])
	r := &cResp{ID: str(raw["id"]), Model: str(raw["model"]), Usage: chatUsageOf(obj(raw["usage"]))}
	r.Text = textOfParts(msg["content"])
	for _, tc := range arr(msg["tool_calls"]) {
		t := obj(tc)
		fn := obj(t["function"])
		r.Tools = append(r.Tools, cToolCall{ID: str(t["id"]), Name: str(fn["name"]), Args: str(fn["arguments"])})
	}
	r.Stop = mapStopChat(str(ch["finish_reason"]))
	if len(r.Tools) > 0 && r.Stop == stopEnd {
		r.Stop = stopTools
	}
	return r, nil
}

func chatUsageMap(u cUsage) map[string]any {
	m := map[string]any{
		"prompt_tokens": u.Prompt(), "completion_tokens": u.Out, "total_tokens": u.Prompt() + u.Out,
	}
	if u.CacheRead > 0 {
		m["prompt_tokens_details"] = map[string]any{"cached_tokens": u.CacheRead}
	}
	return m
}

func encodeChatResp(r *cResp, model, id string) []byte {
	msg := map[string]any{"role": "assistant", "content": r.Text}
	if len(r.Tools) > 0 {
		var calls []any
		for _, t := range r.Tools {
			calls = append(calls, map[string]any{"id": t.ID, "type": "function",
				"function": map[string]any{"name": t.Name, "arguments": t.Args}})
		}
		msg["tool_calls"] = calls
		if r.Text == "" {
			msg["content"] = nil
		}
	}
	return marshal(map[string]any{
		"id": id, "object": "chat.completion", "created": time.Now().Unix(), "model": model,
		"choices": []any{map[string]any{"index": 0, "message": msg, "finish_reason": r.Stop}},
		"usage":   chatUsageMap(r.Usage),
	})
}

// ---------- stream decoder: chat SSE -> canonical ----------

type chatDecoder struct {
	started, done, finished bool
	seen                    map[int]bool
}

func (d *chatDecoder) Complete() bool { return d.done || d.finished }

func (d *chatDecoder) Feed(ev sseEvent) []sEvent {
	data := strings.TrimSpace(ev.Data)
	if data == "[DONE]" {
		d.done = true
		return nil
	}
	raw, err := jsonMap([]byte(data))
	if err != nil {
		return nil
	}
	if eo := obj(raw["error"]); eo != nil {
		return []sEvent{{Kind: evError, Err: str(eo["message"])}}
	}
	var out []sEvent
	if !d.started {
		d.started = true
		out = append(out, sEvent{Kind: evStart, ID: str(raw["id"]), Model: str(raw["model"])})
	}
	choices := arr(raw["choices"])
	if len(choices) > 0 {
		ch := obj(choices[0])
		delta := obj(ch["delta"])
		if t := str(delta["content"]); t != "" {
			out = append(out, sEvent{Kind: evText, Text: t})
		}
		for _, tc := range arr(delta["tool_calls"]) {
			t := obj(tc)
			idx := int(num(t["index"]))
			fn := obj(t["function"])
			if !d.seen[idx] {
				d.seen[idx] = true
				out = append(out, sEvent{Kind: evToolStart, Idx: idx, ToolID: str(t["id"]), ToolName: str(fn["name"])})
			}
			if a := str(fn["arguments"]); a != "" {
				out = append(out, sEvent{Kind: evToolArgs, Idx: idx, Text: a})
			}
		}
		if fr := str(ch["finish_reason"]); fr != "" {
			d.finished = true
			out = append(out, sEvent{Kind: evStop, Stop: mapStopChat(fr)})
		}
	}
	if u := obj(raw["usage"]); u != nil {
		out = append(out, sEvent{Kind: evUsage, Usage: chatUsageOf(u), UsageOnly: len(choices) == 0})
	}
	return out
}

// ---------- stream encoder: canonical -> chat SSE ----------

type chatEncoder struct {
	out      *sseWriter
	o        encOpts
	started  bool
	stopSent bool
}

func (e *chatEncoder) chunk(delta map[string]any, finish any) error {
	return e.out.send("", marshal(map[string]any{
		"id": e.o.ID, "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": e.o.Model,
		"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}},
	}))
}

func (e *chatEncoder) ensureStart() error {
	if e.started {
		return nil
	}
	e.started = true
	return e.chunk(map[string]any{"role": "assistant", "content": ""}, nil)
}

func (e *chatEncoder) Event(ev sEvent) error {
	switch ev.Kind {
	case evStart:
		return e.ensureStart()
	case evText:
		if err := e.ensureStart(); err != nil {
			return err
		}
		return e.chunk(map[string]any{"content": ev.Text}, nil)
	case evToolStart:
		if err := e.ensureStart(); err != nil {
			return err
		}
		return e.chunk(map[string]any{"tool_calls": []any{map[string]any{
			"index": ev.Idx, "id": ev.ToolID, "type": "function",
			"function": map[string]any{"name": ev.ToolName, "arguments": ""}}}}, nil)
	case evToolArgs:
		if err := e.ensureStart(); err != nil {
			return err
		}
		return e.chunk(map[string]any{"tool_calls": []any{map[string]any{
			"index": ev.Idx, "function": map[string]any{"arguments": ev.Text}}}}, nil)
	case evStop:
		if err := e.ensureStart(); err != nil {
			return err
		}
		e.stopSent = true
		return e.chunk(map[string]any{}, ev.Stop)
	}
	return nil
}

func (e *chatEncoder) Finish(u cUsage) error {
	if err := e.ensureStart(); err != nil {
		return err
	}
	if !e.stopSent {
		if err := e.chunk(map[string]any{}, stopEnd); err != nil {
			return err
		}
	}
	if e.o.IncludeUsage {
		if err := e.out.send("", marshal(map[string]any{
			"id": e.o.ID, "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": e.o.Model,
			"choices": []any{}, "usage": chatUsageMap(u),
		})); err != nil {
			return err
		}
	}
	return e.out.send("", []byte("[DONE]"))
}

func (e *chatEncoder) Abort(msg string) {
	_, data := streamErrorPayload(protoChat, msg)
	_ = e.out.send("", data)
}
