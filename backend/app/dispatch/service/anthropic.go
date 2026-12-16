package service

import (
	"encoding/json"
	"fmt"
	"strings"
)

// OpenAIChatToAnthropic converts an OpenAI chat/completions body to Anthropic
// /v1/messages (non-stream). Kept as the stable entry point; the heavy lifting
// is done by the canonical converter (system prompts, multi-turn, images,
// tools / tool results, stop sequences).
func OpenAIChatToAnthropic(body []byte) ([]byte, error) {
	c, err := parseChatReq(body)
	if err != nil {
		return nil, err
	}
	return encodeAnthropicReq(c, false), nil
}

// AnthropicToOpenAIChat maps an Anthropic messages response to an OpenAI chat.completion.
func AnthropicToOpenAIChat(body []byte, model string) ([]byte, error) {
	r, err := parseAnthropicResp(body)
	if err != nil {
		return nil, err
	}
	id := r.ID
	if id == "" {
		id = "chatcmpl-anthropic"
	}
	return encodeChatResp(r, model, id), nil
}

// stringifyContent flattens a content value to text (kept for callers/tests).
func stringifyContent(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string, []any:
		return textOfParts(t)
	default:
		return string(marshal(v))
	}
}

// ---------- request: anthropic -> canonical ----------

func parseAnthropicReq(body []byte) (*cReq, error) {
	raw, err := jsonMap(body)
	if err != nil {
		return nil, err
	}
	c := &cReq{Model: str(raw["model"]), System: anthropicSystem(raw["system"])}
	c.Stream, _ = raw["stream"].(bool)
	c.MaxTokens = int(num(raw["max_tokens"]))
	c.Temperature, c.TopP = fptr(raw["temperature"]), fptr(raw["top_p"])
	for _, s := range arr(raw["stop_sequences"]) {
		if x := str(s); x != "" {
			c.Stop = append(c.Stop, x)
		}
	}
	for _, it := range arr(raw["messages"]) {
		m := obj(it)
		if m == nil {
			continue
		}
		role := str(m["role"])
		if role != "user" && role != "assistant" {
			continue
		}
		msg := cMsg{Role: role}
		switch content := m["content"].(type) {
		case string:
			if content != "" {
				msg.Parts = append(msg.Parts, cPart{Kind: "text", Text: content})
			}
		case []any:
			for _, b := range content {
				msg.Parts = append(msg.Parts, anthropicBlockToPart(obj(b))...)
			}
		}
		c.Messages = append(c.Messages, msg)
	}
	for _, it := range arr(raw["tools"]) {
		t := obj(it)
		if t == nil || str(t["name"]) == "" {
			continue
		}
		ct := cTool{Name: str(t["name"]), Description: str(t["description"])}
		if s, ok := t["input_schema"]; ok {
			ct.Schema = marshal(s)
		}
		c.Tools = append(c.Tools, ct)
	}
	if tc := obj(raw["tool_choice"]); tc != nil {
		switch str(tc["type"]) {
		case "auto":
			c.ToolChoice = &cToolChoice{Mode: "auto"}
		case "any":
			c.ToolChoice = &cToolChoice{Mode: "any"}
		case "none":
			c.ToolChoice = &cToolChoice{Mode: "none"}
		case "tool":
			c.ToolChoice = &cToolChoice{Mode: "tool", Name: str(tc["name"])}
		}
	}
	return c, nil
}

func anthropicBlockToPart(b map[string]any) []cPart {
	switch str(b["type"]) {
	case "text":
		return []cPart{{Kind: "text", Text: str(b["text"])}}
	case "image":
		src := obj(b["source"])
		switch str(src["type"]) {
		case "base64":
			return []cPart{{Kind: "image", MediaType: str(src["media_type"]), B64: str(src["data"])}}
		case "url":
			return []cPart{{Kind: "image", URL: str(src["url"])}}
		}
	case "tool_use":
		args := "{}"
		if in := b["input"]; in != nil {
			args = string(marshal(in))
		}
		return []cPart{{Kind: "tool_use", ID: str(b["id"]), Name: str(b["name"]), Args: args}}
	case "tool_result":
		isErr, _ := b["is_error"].(bool)
		return []cPart{{Kind: "tool_result", ForID: str(b["tool_use_id"]), Text: textOfParts(b["content"]), IsError: isErr}}
	case "thinking":
		return []cPart{{Kind: "thinking", Text: str(b["thinking"]), Signature: str(b["signature"])}}
	case "redacted_thinking":
		return []cPart{{Kind: "redacted_thinking", Text: str(b["data"]), Signature: str(b["signature"])}}
	}
	return nil // documents / unknown blocks are dropped
}

// ---------- request: canonical -> anthropic ----------

func encodeAnthropicReq(c *cReq, stream bool) []byte {
	var msgs []map[string]any
	for _, m := range c.Messages {
		blocks := anthropicBlocks(m)
		if len(blocks) == 0 {
			continue
		}
		var content any = blocks
		if len(blocks) == 1 && blocks[0]["type"] == "text" {
			content = blocks[0]["text"]
		}
		// Anthropic wants alternating roles: merge neighbours with the same role.
		if n := len(msgs); n > 0 && msgs[n-1]["role"] == m.Role {
			prev := toBlockList(msgs[n-1]["content"])
			msgs[n-1]["content"] = append(prev, blocks...)
			continue
		}
		msgs = append(msgs, map[string]any{"role": m.Role, "content": content})
	}
	if len(msgs) == 0 {
		msgs = append(msgs, map[string]any{"role": "user", "content": "Hello"})
	}
	maxTokens := c.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	out := map[string]any{"model": c.Model, "max_tokens": maxTokens, "messages": msgs, "stream": stream}
	if c.System != "" {
		out["system"] = c.System
	}
	if c.Temperature != nil {
		out["temperature"] = *c.Temperature
	}
	if c.TopP != nil {
		out["top_p"] = *c.TopP
	}
	if len(c.Stop) > 0 {
		out["stop_sequences"] = c.Stop
	}
	if len(c.Tools) > 0 {
		var tools []any
		for _, t := range c.Tools {
			schema := any(map[string]any{"type": "object", "properties": map[string]any{}})
			if len(t.Schema) > 0 {
				schema = json.RawMessage(t.Schema)
			}
			tool := map[string]any{"name": t.Name, "input_schema": schema}
			if t.Description != "" {
				tool["description"] = t.Description
			}
			tools = append(tools, tool)
		}
		out["tools"] = tools
		if tc := c.ToolChoice; tc != nil {
			switch tc.Mode {
			case "none":
				out["tool_choice"] = map[string]any{"type": "none"}
			case "any":
				out["tool_choice"] = map[string]any{"type": "any"}
			case "tool":
				out["tool_choice"] = map[string]any{"type": "tool", "name": tc.Name}
			default:
				out["tool_choice"] = map[string]any{"type": "auto"}
			}
		}
	}
	return marshal(out)
}

func toBlockList(v any) []map[string]any {
	switch t := v.(type) {
	case []map[string]any:
		return t
	case string:
		return []map[string]any{{"type": "text", "text": t}}
	}
	return nil
}

func anthropicBlocks(m cMsg) []map[string]any {
	var blocks []map[string]any
	// tool_result blocks must come first in a user turn
	for _, p := range partsOfKind(m.Parts, "tool_result") {
		b := map[string]any{"type": "tool_result", "tool_use_id": p.ForID, "content": p.Text}
		if p.IsError {
			b["is_error"] = true
		}
		blocks = append(blocks, b)
	}
	for _, p := range m.Parts {
		switch p.Kind {
		case "text":
			if strings.TrimSpace(p.Text) != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": p.Text})
			}
		case "thinking":
			b := map[string]any{"type": "thinking", "thinking": p.Text}
			if p.Signature != "" {
				b["signature"] = p.Signature
			}
			blocks = append(blocks, b)
		case "redacted_thinking":
			b := map[string]any{"type": "redacted_thinking", "data": p.Text}
			if p.Signature != "" {
				b["signature"] = p.Signature
			}
			blocks = append(blocks, b)
		case "image":
			src := map[string]any{"type": "url", "url": p.URL}
			if p.B64 != "" {
				mt := p.MediaType
				if mt == "" {
					mt = "image/png"
				}
				src = map[string]any{"type": "base64", "media_type": mt, "data": p.B64}
			}
			blocks = append(blocks, map[string]any{"type": "image", "source": src})
		case "tool_use":
			blocks = append(blocks, map[string]any{"type": "tool_use", "id": p.ID, "name": p.Name,
				"input": json.RawMessage(argsJSON(p.Args))})
		}
	}
	return blocks
}

// ---------- response: anthropic <-> canonical ----------

func anthropicUsageOf(u map[string]any) cUsage {
	if u == nil {
		return cUsage{}
	}
	return cUsage{
		In: num(u["input_tokens"]), Out: num(u["output_tokens"]),
		CacheRead: num(u["cache_read_input_tokens"]), CacheWrite: num(u["cache_creation_input_tokens"]),
	}
}

func parseAnthropicResp(body []byte) (*cResp, error) {
	raw, err := jsonMap(body)
	if err != nil {
		return nil, err
	}
	if eo := obj(raw["error"]); eo != nil {
		msg := str(eo["message"])
		if msg == "" {
			msg = "anthropic error"
		}
		return nil, fmt.Errorf("%s", msg)
	}
	r := &cResp{ID: str(raw["id"]), Model: str(raw["model"]), Usage: anthropicUsageOf(obj(raw["usage"]))}
	for _, it := range arr(raw["content"]) {
		b := obj(it)
		switch str(b["type"]) {
		case "text":
			r.Text += str(b["text"])
		case "tool_use":
			r.Tools = append(r.Tools, cToolCall{ID: str(b["id"]), Name: str(b["name"]), Args: inputJSON(b["input"])})
		}
	}
	r.Stop = mapStopAnthropic(str(raw["stop_reason"]))
	return r, nil
}

func encodeAnthropicResp(r *cResp, model, id string) []byte {
	content := []any{}
	if r.Text != "" || len(r.Tools) == 0 {
		content = append(content, map[string]any{"type": "text", "text": r.Text})
	}
	for _, t := range r.Tools {
		content = append(content, map[string]any{"type": "tool_use", "id": t.ID, "name": t.Name,
			"input": json.RawMessage(argsJSON(t.Args))})
	}
	return marshal(map[string]any{
		"id": id, "type": "message", "role": "assistant", "model": model,
		"content": content, "stop_reason": stopToAnthropic(r.Stop), "stop_sequence": nil,
		"usage": anthropicUsageMap(r.Usage),
	})
}

func anthropicUsageMap(u cUsage) map[string]any {
	return map[string]any{
		"input_tokens": u.In, "output_tokens": u.Out,
		"cache_creation_input_tokens": u.CacheWrite, "cache_read_input_tokens": u.CacheRead,
	}
}

// ---------- stream decoder: anthropic SSE -> canonical ----------

type anthropicDecoder struct {
	started, stopped bool
	blockTool        map[int]int // content block index -> tool ordinal
	nTools           int
}

func (d *anthropicDecoder) Complete() bool { return d.stopped }

func (d *anthropicDecoder) Feed(ev sseEvent) []sEvent {
	raw, err := jsonMap([]byte(ev.Data))
	if err != nil {
		return nil
	}
	typ := str(raw["type"])
	if typ == "" {
		typ = ev.Event
	}
	switch typ {
	case "message_start":
		d.started = true
		m := obj(raw["message"])
		return []sEvent{{Kind: evStart, ID: str(m["id"]), Model: str(m["model"]), Usage: anthropicUsageOf(obj(m["usage"]))}}
	case "content_block_start":
		b := obj(raw["content_block"])
		switch str(b["type"]) {
		case "tool_use":
			ord := d.nTools
			d.nTools++
			d.blockTool[int(num(raw["index"]))] = ord
			return []sEvent{{Kind: evToolStart, Idx: ord, ToolID: str(b["id"]), ToolName: str(b["name"])}}
		case "text":
			if t := str(b["text"]); t != "" {
				return []sEvent{{Kind: evText, Text: t}}
			}
		}
	case "content_block_delta":
		dl := obj(raw["delta"])
		switch str(dl["type"]) {
		case "text_delta":
			return []sEvent{{Kind: evText, Text: str(dl["text"])}}
		case "input_json_delta":
			return []sEvent{{Kind: evToolArgs, Idx: d.blockTool[int(num(raw["index"]))], Text: str(dl["partial_json"])}}
		}
	case "message_delta":
		var out []sEvent
		if sr := str(obj(raw["delta"])["stop_reason"]); sr != "" {
			out = append(out, sEvent{Kind: evStop, Stop: mapStopAnthropic(sr)})
		}
		if u := obj(raw["usage"]); u != nil {
			out = append(out, sEvent{Kind: evUsage, Usage: anthropicUsageOf(u)})
		}
		return out
	case "message_stop":
		d.stopped = true
	case "error":
		return []sEvent{{Kind: evError, Err: str(obj(raw["error"])["message"])}}
	}
	return nil
}

// ---------- stream encoder: canonical -> anthropic SSE ----------

type anthropicEncoder struct {
	out       *sseWriter
	o         encOpts
	started   bool
	blockOpen bool
	blockKind string // text | tool
	blockIdx  int
	nextIdx   int
	stop      string
}

func (e *anthropicEncoder) send(name string, payload map[string]any) error {
	payload["type"] = name
	return e.out.send(name, marshal(payload))
}

func (e *anthropicEncoder) ensureStart(u cUsage) error {
	if e.started {
		return nil
	}
	e.started = true
	return e.send("message_start", map[string]any{"message": map[string]any{
		"id": e.o.ID, "type": "message", "role": "assistant", "model": e.o.Model,
		"content": []any{}, "stop_reason": nil, "stop_sequence": nil,
		"usage": map[string]any{"input_tokens": u.In, "output_tokens": 1,
			"cache_creation_input_tokens": u.CacheWrite, "cache_read_input_tokens": u.CacheRead},
	}})
}

func (e *anthropicEncoder) closeBlock() error {
	if !e.blockOpen {
		return nil
	}
	e.blockOpen = false
	return e.send("content_block_stop", map[string]any{"index": e.blockIdx})
}

func (e *anthropicEncoder) openBlock(kind string, block map[string]any) error {
	if err := e.closeBlock(); err != nil {
		return err
	}
	e.blockOpen, e.blockKind, e.blockIdx = true, kind, e.nextIdx
	e.nextIdx++
	return e.send("content_block_start", map[string]any{"index": e.blockIdx, "content_block": block})
}

func (e *anthropicEncoder) Event(ev sEvent) error {
	switch ev.Kind {
	case evStart:
		return e.ensureStart(ev.Usage)
	case evText:
		if err := e.ensureStart(cUsage{}); err != nil {
			return err
		}
		if !e.blockOpen || e.blockKind != "text" {
			if err := e.openBlock("text", map[string]any{"type": "text", "text": ""}); err != nil {
				return err
			}
		}
		return e.send("content_block_delta", map[string]any{"index": e.blockIdx,
			"delta": map[string]any{"type": "text_delta", "text": ev.Text}})
	case evToolStart:
		if err := e.ensureStart(cUsage{}); err != nil {
			return err
		}
		return e.openBlock("tool", map[string]any{"type": "tool_use", "id": ev.ToolID, "name": ev.ToolName, "input": map[string]any{}})
	case evToolArgs:
		if !e.blockOpen || e.blockKind != "tool" {
			return nil
		}
		return e.send("content_block_delta", map[string]any{"index": e.blockIdx,
			"delta": map[string]any{"type": "input_json_delta", "partial_json": ev.Text}})
	case evStop:
		e.stop = ev.Stop
	}
	return nil
}

func (e *anthropicEncoder) Finish(u cUsage) error {
	if err := e.ensureStart(u); err != nil {
		return err
	}
	if err := e.closeBlock(); err != nil {
		return err
	}
	stop := e.stop
	if stop == "" {
		stop = stopEnd
	}
	if err := e.send("message_delta", map[string]any{
		"delta": map[string]any{"stop_reason": stopToAnthropic(stop), "stop_sequence": nil},
		"usage": anthropicUsageMap(u),
	}); err != nil {
		return err
	}
	return e.send("message_stop", map[string]any{})
}

func (e *anthropicEncoder) Abort(msg string) {
	name, data := streamErrorPayload(protoAnthropic, msg)
	_ = e.out.send(name, data)
}

func inputJSON(v any) string {
	if v == nil {
		return "{}"
	}
	return string(marshal(v))
}

// anthropicSystem flattens the system field (string or text blocks; blocks are
// separated by a blank line so they do not run together).
func anthropicSystem(v any) string {
	blocks, ok := v.([]any)
	if !ok {
		return textOfParts(v)
	}
	var parts []string
	for _, b := range blocks {
		if t := str(obj(b)["text"]); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n\n")
}
