package mockupstream

import (
	"encoding/json"
	"strings"
)

func anthropicStop(stop string) string {
	switch stop {
	case "length":
		return "max_tokens"
	case "tool_calls":
		return "tool_use"
	}
	return "end_turn"
}

func anthropicUsage(u Usage) map[string]any {
	return map[string]any{
		"input_tokens": u.In, "output_tokens": u.Out,
		"cache_creation_input_tokens": u.CacheWrite, "cache_read_input_tokens": u.CacheRead,
	}
}

func anthropicToolID(rep reply) string {
	return strings.Replace(rep.ToolID, "call_", "toolu_", 1)
}

func serveAnthropic(e *emitter, sc scenario, rep reply) {
	if !sc.Stream {
		var content []any
		if rep.ToolName != "" {
			content = []any{map[string]any{"type": "tool_use", "id": anthropicToolID(rep),
				"name": rep.ToolName, "input": jsonObject(rep.args())}}
		} else {
			content = []any{map[string]any{"type": "text", "text": rep.text()}}
		}
		e.jsonBody(map[string]any{
			"id": "msg_mock_1", "type": "message", "role": "assistant", "model": sc.Model,
			"content": content, "stop_reason": anthropicStop(rep.Stop), "stop_sequence": nil,
			"usage": anthropicUsage(rep.Usage),
		})
		return
	}
	ev := func(name string, p map[string]any, delta bool) bool {
		p["type"] = name
		return e.event(name, p, delta)
	}
	e.header()
	startUsage := anthropicUsage(Usage{In: rep.Usage.In, Out: 1, CacheRead: rep.Usage.CacheRead, CacheWrite: rep.Usage.CacheWrite})
	if !ev("message_start", map[string]any{"message": map[string]any{
		"id": "msg_mock_1", "type": "message", "role": "assistant", "model": sc.Model,
		"content": []any{}, "stop_reason": nil, "stop_sequence": nil, "usage": startUsage,
	}}, false) {
		return
	}
	if rep.ToolName != "" {
		ev("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{
			"type": "tool_use", "id": anthropicToolID(rep), "name": rep.ToolName, "input": map[string]any{}}}, false)
		ev("ping", map[string]any{}, false)
		for _, frag := range rep.ToolArgs {
			if !ev("content_block_delta", map[string]any{"index": 0, "delta": map[string]any{"type": "input_json_delta", "partial_json": frag}}, true) {
				return
			}
		}
		ev("content_block_stop", map[string]any{"index": 0}, false)
	} else if len(rep.Chunks) > 0 {
		ev("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{"type": "text", "text": ""}}, false)
		ev("ping", map[string]any{}, false)
		for _, c := range rep.Chunks {
			if !ev("content_block_delta", map[string]any{"index": 0, "delta": map[string]any{"type": "text_delta", "text": c}}, true) {
				return
			}
		}
		ev("content_block_stop", map[string]any{"index": 0}, false)
	}
	ev("message_delta", map[string]any{
		"delta": map[string]any{"stop_reason": anthropicStop(rep.Stop), "stop_sequence": nil},
		"usage": map[string]any{"output_tokens": rep.Usage.Out},
	}, false)
	ev("message_stop", map[string]any{}, false)
}

func jsonObject(s string) any {
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return map[string]any{}
	}
	return v
}
