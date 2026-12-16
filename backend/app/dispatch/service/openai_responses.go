package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ---------- request: responses -> canonical ----------

func parseResponsesReq(body []byte) (*cReq, error) {
	raw, err := jsonMap(body)
	if err != nil {
		return nil, err
	}
	c := &cReq{Model: str(raw["model"]), System: str(raw["instructions"])}
	c.Stream, _ = raw["stream"].(bool)
	c.MaxTokens = int(num(raw["max_output_tokens"]))
	c.Temperature, c.TopP = fptr(raw["temperature"]), fptr(raw["top_p"])

	addMsg := func(role string, parts ...cPart) {
		if n := len(c.Messages); n > 0 && c.Messages[n-1].Role == role && role == "assistant" {
			c.Messages[n-1].Parts = append(c.Messages[n-1].Parts, parts...)
			return
		}
		c.Messages = append(c.Messages, cMsg{Role: role, Parts: parts})
	}
	switch in := raw["input"].(type) {
	case string:
		addMsg("user", cPart{Kind: "text", Text: in})
	case []any:
		var sys []string
		for _, it := range in {
			m := obj(it)
			switch str(m["type"]) {
			case "function_call":
				addMsg("assistant", cPart{Kind: "tool_use", ID: str(m["call_id"]), Name: str(m["name"]), Args: str(m["arguments"])})
			case "function_call_output":
				out := m["output"]
				text, ok := out.(string)
				if !ok {
					text = textOfParts(out)
				}
				addMsg("user", cPart{Kind: "tool_result", ForID: str(m["call_id"]), Text: text})
			default: // "message" or implicit role/content item
				role := str(m["role"])
				parts := responsesContentParts(m["content"])
				switch role {
				case "system", "developer":
					if t := joinText(parts); t != "" {
						sys = append(sys, t)
					}
				case "assistant":
					addMsg("assistant", parts...)
				case "user":
					addMsg("user", parts...)
				}
			}
		}
		if len(sys) > 0 {
			if c.System != "" {
				sys = append([]string{c.System}, sys...)
			}
			c.System = strings.Join(sys, "\n\n")
		}
	}
	for _, it := range arr(raw["tools"]) {
		t := obj(it)
		if str(t["type"]) != "function" || str(t["name"]) == "" {
			continue
		}
		ct := cTool{Name: str(t["name"]), Description: str(t["description"])}
		if p, ok := t["parameters"]; ok {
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
		if n := str(tc["name"]); n != "" {
			c.ToolChoice = &cToolChoice{Mode: "tool", Name: n}
		}
	}
	return c, nil
}

func responsesContentParts(v any) []cPart {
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
			case "input_text", "output_text", "text":
				out = append(out, cPart{Kind: "text", Text: str(m["text"])})
			case "input_image":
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

// ---------- request: canonical -> responses ----------

func encodeResponsesReq(c *cReq, stream bool) []byte {
	var input []any
	for _, m := range c.Messages {
		if m.Role == "assistant" {
			if t := joinText(m.Parts); t != "" {
				input = append(input, map[string]any{"role": "assistant",
					"content": []any{map[string]any{"type": "output_text", "text": t}}})
			}
			for _, p := range m.Parts {
				if p.Kind == "thinking" && strings.TrimSpace(p.Text) != "" {
					input = append(input, map[string]any{"role": "assistant",
						"content": []any{map[string]any{"type": "output_text", "text": "[thinking]\n" + p.Text + "\n[/thinking]"}}})
				}
			}
			for _, p := range partsOfKind(m.Parts, "tool_use") {
				input = append(input, map[string]any{"type": "function_call", "call_id": p.ID,
					"name": p.Name, "arguments": argsJSON(p.Args)})
			}
			continue
		}
		for _, p := range partsOfKind(m.Parts, "tool_result") {
			input = append(input, map[string]any{"type": "function_call_output", "call_id": p.ForID, "output": p.Text})
		}
		var content []any
		for _, p := range m.Parts {
			switch p.Kind {
			case "text":
				content = append(content, map[string]any{"type": "input_text", "text": p.Text})
			case "image":
				content = append(content, map[string]any{"type": "input_image", "image_url": p.imageURL()})
			}
		}
		if len(content) > 0 {
			input = append(input, map[string]any{"role": "user", "content": content})
		}
	}
	if len(input) == 0 {
		input = append(input, map[string]any{"role": "user", "content": []any{map[string]any{"type": "input_text", "text": "Hello"}}})
	}
	out := map[string]any{"model": c.Model, "input": input, "stream": stream, "store": false}
	if c.System != "" {
		out["instructions"] = c.System
	}
	if c.MaxTokens > 0 {
		out["max_output_tokens"] = c.MaxTokens
	}
	if c.Temperature != nil {
		out["temperature"] = *c.Temperature
	}
	if c.TopP != nil {
		out["top_p"] = *c.TopP
	}
	if len(c.Tools) > 0 {
		var tools []any
		for _, t := range c.Tools {
			tool := map[string]any{"type": "function", "name": t.Name}
			if t.Description != "" {
				tool["description"] = t.Description
			}
			if len(t.Schema) > 0 {
				tool["parameters"] = json.RawMessage(t.Schema)
			}
			tools = append(tools, tool)
		}
		out["tools"] = tools
		if tc := c.ToolChoice; tc != nil {
			switch tc.Mode {
			case "none":
				out["tool_choice"] = "none"
			case "any":
				out["tool_choice"] = "required"
			case "tool":
				out["tool_choice"] = map[string]any{"type": "function", "name": tc.Name}
			default:
				out["tool_choice"] = "auto"
			}
		}
	}
	if len(c.ResponseFormat) > 0 {
		// Responses API uses text.format; pass through OpenAI chat-shaped response_format when present.
		out["text"] = map[string]any{"format": json.RawMessage(c.ResponseFormat)}
	}
	return marshal(out)
}

// ---------- response: responses <-> canonical ----------

func responsesUsageOf(u map[string]any) cUsage {
	if u == nil {
		return cUsage{}
	}
	in, out := num(u["input_tokens"]), num(u["output_tokens"])
	cached := num(obj(u["input_tokens_details"])["cached_tokens"])
	if cached > in {
		cached = in
	}
	return cUsage{In: in - cached, Out: out, CacheRead: cached}
}

func responsesStop(resp map[string]any, sawTool bool) string {
	if str(resp["status"]) == "incomplete" && str(obj(resp["incomplete_details"])["reason"]) == "max_output_tokens" {
		return stopLength
	}
	if sawTool {
		return stopTools
	}
	return stopEnd
}

func parseResponsesResp(body []byte) (*cResp, error) {
	raw, err := jsonMap(body)
	if err != nil {
		return nil, err
	}
	if eo := obj(raw["error"]); eo != nil {
		return nil, fmt.Errorf("%s", str(eo["message"]))
	}
	r := &cResp{ID: str(raw["id"]), Model: str(raw["model"]), Usage: responsesUsageOf(obj(raw["usage"]))}
	for _, it := range arr(raw["output"]) {
		item := obj(it)
		switch str(item["type"]) {
		case "message":
			for _, p := range arr(item["content"]) {
				if pm := obj(p); str(pm["type"]) == "output_text" {
					r.Text += str(pm["text"])
				}
			}
		case "function_call":
			r.Tools = append(r.Tools, cToolCall{ID: str(item["call_id"]), Name: str(item["name"]), Args: str(item["arguments"])})
		}
	}
	r.Stop = responsesStop(raw, len(r.Tools) > 0)
	return r, nil
}

func responsesUsageMap(u cUsage) map[string]any {
	return map[string]any{
		"input_tokens": u.Prompt(), "output_tokens": u.Out, "total_tokens": u.Prompt() + u.Out,
		"input_tokens_details":  map[string]any{"cached_tokens": u.CacheRead},
		"output_tokens_details": map[string]any{"reasoning_tokens": 0},
	}
}

func responsesOutput(text string, tools []cToolCall, itemPrefix string) []any {
	out := []any{}
	if text != "" || len(tools) == 0 {
		out = append(out, map[string]any{"type": "message", "id": "msg_" + itemPrefix, "status": "completed", "role": "assistant",
			"content": []any{map[string]any{"type": "output_text", "text": text, "annotations": []any{}}}})
	}
	for i, t := range tools {
		out = append(out, map[string]any{"type": "function_call", "id": fmt.Sprintf("fc_%s_%d", itemPrefix, i),
			"call_id": t.ID, "name": t.Name, "arguments": t.Args, "status": "completed"})
	}
	return out
}

func responsesObject(id, model, status string, output []any, u *cUsage, stop string) map[string]any {
	o := map[string]any{"id": id, "object": "response", "created_at": time.Now().Unix(),
		"status": status, "model": model, "output": output}
	if u != nil {
		o["usage"] = responsesUsageMap(*u)
	}
	if stop == stopLength {
		o["status"] = "incomplete"
		o["incomplete_details"] = map[string]any{"reason": "max_output_tokens"}
	}
	return o
}

func encodeResponsesResp(r *cResp, model, id string) []byte {
	u := r.Usage
	return marshal(responsesObject(id, model, "completed", responsesOutput(r.Text, r.Tools, id), &u, r.Stop))
}

// ---------- stream decoder: responses SSE -> canonical ----------

type responsesDecoder struct {
	started, complete bool
	tools             map[int]int // output_index -> tool ordinal
	nTools            int
}

func (d *responsesDecoder) Complete() bool { return d.complete }

func (d *responsesDecoder) Feed(ev sseEvent) []sEvent {
	raw, err := jsonMap([]byte(ev.Data))
	if err != nil {
		return nil
	}
	typ := str(raw["type"])
	if typ == "" {
		typ = ev.Event
	}
	var out []sEvent
	ensure := func(resp map[string]any) {
		if !d.started {
			d.started = true
			out = append(out, sEvent{Kind: evStart, ID: str(resp["id"]), Model: str(resp["model"])})
		}
	}
	switch typ {
	case "response.created":
		ensure(obj(raw["response"]))
	case "response.output_item.added":
		ensure(nil)
		if item := obj(raw["item"]); str(item["type"]) == "function_call" {
			ord := d.nTools
			d.nTools++
			d.tools[int(num(raw["output_index"]))] = ord
			out = append(out, sEvent{Kind: evToolStart, Idx: ord, ToolID: str(item["call_id"]), ToolName: str(item["name"])})
		}
	case "response.output_text.delta":
		ensure(nil)
		if t := str(raw["delta"]); t != "" {
			out = append(out, sEvent{Kind: evText, Text: t})
		}
	case "response.function_call_arguments.delta":
		ensure(nil)
		out = append(out, sEvent{Kind: evToolArgs, Idx: d.tools[int(num(raw["output_index"]))], Text: str(raw["delta"])})
	case "response.completed", "response.incomplete":
		resp := obj(raw["response"])
		ensure(resp)
		d.complete = true
		if resp != nil && typ == "response.incomplete" && str(resp["status"]) == "" {
			resp["status"] = "incomplete"
		}
		out = append(out,
			sEvent{Kind: evUsage, Usage: responsesUsageOf(obj(resp["usage"]))},
			sEvent{Kind: evStop, Stop: responsesStop(resp, d.nTools > 0)})
	case "response.failed":
		msg := str(obj(obj(raw["response"])["error"])["message"])
		out = append(out, sEvent{Kind: evError, Err: msg})
	case "error":
		out = append(out, sEvent{Kind: evError, Err: str(raw["message"])})
	}
	return out
}

// ---------- stream encoder: canonical -> responses SSE ----------

type responsesEncoder struct {
	out      *sseWriter
	o        encOpts
	seq      int
	started  bool
	outIdx   int
	textOpen bool
	text     strings.Builder
	cur      *respTool
	output   []any
	stop     string
}

type respTool struct {
	itemID, callID, name string
	args                 strings.Builder
	outIdx               int
}

func (e *responsesEncoder) send(name string, p map[string]any) error {
	p["type"] = name
	p["sequence_number"] = e.seq
	e.seq++
	return e.out.send(name, marshal(p))
}

func (e *responsesEncoder) ensureStart() error {
	if e.started {
		return nil
	}
	e.started = true
	resp := responsesObject(e.o.ID, e.o.Model, "in_progress", []any{}, nil, "")
	if err := e.send("response.created", map[string]any{"response": resp}); err != nil {
		return err
	}
	return e.send("response.in_progress", map[string]any{"response": resp})
}

func (e *responsesEncoder) textItemID() string { return fmt.Sprintf("msg_%s_%d", e.o.ID, e.outIdx) }

func (e *responsesEncoder) openText() error {
	e.textOpen = true
	e.text.Reset()
	if err := e.send("response.output_item.added", map[string]any{"output_index": e.outIdx,
		"item": map[string]any{"type": "message", "id": e.textItemID(), "status": "in_progress", "role": "assistant", "content": []any{}}}); err != nil {
		return err
	}
	return e.send("response.content_part.added", map[string]any{"item_id": e.textItemID(), "output_index": e.outIdx, "content_index": 0,
		"part": map[string]any{"type": "output_text", "text": "", "annotations": []any{}}})
}

func (e *responsesEncoder) closeText() error {
	if !e.textOpen {
		return nil
	}
	e.textOpen = false
	text := e.text.String()
	part := map[string]any{"type": "output_text", "text": text, "annotations": []any{}}
	item := map[string]any{"type": "message", "id": e.textItemID(), "status": "completed", "role": "assistant", "content": []any{part}}
	for _, step := range []func() error{
		func() error {
			return e.send("response.output_text.done", map[string]any{"item_id": e.textItemID(), "output_index": e.outIdx, "content_index": 0, "text": text})
		},
		func() error {
			return e.send("response.content_part.done", map[string]any{"item_id": e.textItemID(), "output_index": e.outIdx, "content_index": 0, "part": part})
		},
		func() error {
			return e.send("response.output_item.done", map[string]any{"output_index": e.outIdx, "item": item})
		},
	} {
		if err := step(); err != nil {
			return err
		}
	}
	e.output = append(e.output, item)
	e.outIdx++
	return nil
}

func (e *responsesEncoder) closeTool() error {
	t := e.cur
	if t == nil {
		return nil
	}
	e.cur = nil
	args := t.args.String()
	item := map[string]any{"type": "function_call", "id": t.itemID, "call_id": t.callID, "name": t.name, "arguments": args, "status": "completed"}
	if err := e.send("response.function_call_arguments.done", map[string]any{"item_id": t.itemID, "output_index": t.outIdx, "arguments": args}); err != nil {
		return err
	}
	if err := e.send("response.output_item.done", map[string]any{"output_index": t.outIdx, "item": item}); err != nil {
		return err
	}
	e.output = append(e.output, item)
	e.outIdx++
	return nil
}

func (e *responsesEncoder) Event(ev sEvent) error {
	switch ev.Kind {
	case evStart:
		return e.ensureStart()
	case evText:
		if err := e.ensureStart(); err != nil {
			return err
		}
		if err := e.closeTool(); err != nil {
			return err
		}
		if !e.textOpen {
			if err := e.openText(); err != nil {
				return err
			}
		}
		e.text.WriteString(ev.Text)
		return e.send("response.output_text.delta", map[string]any{"item_id": e.textItemID(), "output_index": e.outIdx, "content_index": 0, "delta": ev.Text})
	case evToolStart:
		if err := e.ensureStart(); err != nil {
			return err
		}
		if err := e.closeText(); err != nil {
			return err
		}
		if err := e.closeTool(); err != nil {
			return err
		}
		e.cur = &respTool{itemID: fmt.Sprintf("fc_%s_%d", e.o.ID, e.outIdx), callID: ev.ToolID, name: ev.ToolName, outIdx: e.outIdx}
		return e.send("response.output_item.added", map[string]any{"output_index": e.outIdx,
			"item": map[string]any{"type": "function_call", "id": e.cur.itemID, "call_id": ev.ToolID, "name": ev.ToolName, "arguments": "", "status": "in_progress"}})
	case evToolArgs:
		if e.cur == nil {
			return nil
		}
		e.cur.args.WriteString(ev.Text)
		return e.send("response.function_call_arguments.delta", map[string]any{"item_id": e.cur.itemID, "output_index": e.cur.outIdx, "delta": ev.Text})
	case evStop:
		e.stop = ev.Stop
	}
	return nil
}

func (e *responsesEncoder) Finish(u cUsage) error {
	if err := e.ensureStart(); err != nil {
		return err
	}
	if err := e.closeText(); err != nil {
		return err
	}
	if err := e.closeTool(); err != nil {
		return err
	}
	output := e.output
	if output == nil {
		output = []any{}
	}
	name := "response.completed"
	if e.stop == stopLength {
		name = "response.incomplete"
	}
	return e.send(name, map[string]any{"response": responsesObject(e.o.ID, e.o.Model, "completed", output, &u, e.stop)})
}

func (e *responsesEncoder) Abort(msg string) {
	name, data := streamErrorPayload(protoResponses, msg)
	var m map[string]any
	_ = json.Unmarshal(data, &m)
	_ = e.send(name, m)
}
