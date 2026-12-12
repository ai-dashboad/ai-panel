package mockupstream

const mockCreated = 1700000000

func chatUsage(u Usage) map[string]any {
	return map[string]any{
		"prompt_tokens": u.In + u.CacheRead, "completion_tokens": u.Out,
		"total_tokens":          u.In + u.CacheRead + u.Out,
		"prompt_tokens_details": map[string]any{"cached_tokens": u.CacheRead},
	}
}

func chatChunk(model string, delta map[string]any, finish any) map[string]any {
	return map[string]any{
		"id": "chatcmpl-mock-1", "object": "chat.completion.chunk", "created": mockCreated, "model": model,
		"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}},
	}
}

func serveChat(e *emitter, sc scenario, rep reply) {
	if !sc.Stream {
		msg := map[string]any{"role": "assistant", "content": rep.text()}
		if rep.ToolName != "" {
			msg["content"] = nil
			msg["tool_calls"] = []any{map[string]any{"id": rep.ToolID, "type": "function",
				"function": map[string]any{"name": rep.ToolName, "arguments": rep.args()}}}
		}
		e.jsonBody(map[string]any{
			"id": "chatcmpl-mock-1", "object": "chat.completion", "created": mockCreated, "model": sc.Model,
			"choices": []any{map[string]any{"index": 0, "message": msg, "finish_reason": rep.Stop}},
			"usage":   chatUsage(rep.Usage),
		})
		return
	}
	e.header()
	if !e.event("", chatChunk(sc.Model, map[string]any{"role": "assistant", "content": ""}, nil), false) {
		return
	}
	for _, c := range rep.Chunks {
		if !e.event("", chatChunk(sc.Model, map[string]any{"content": c}, nil), true) {
			return
		}
	}
	if rep.ToolName != "" {
		first := map[string]any{"index": 0, "id": rep.ToolID, "type": "function",
			"function": map[string]any{"name": rep.ToolName, "arguments": ""}}
		if !e.event("", chatChunk(sc.Model, map[string]any{"tool_calls": []any{first}}, nil), false) {
			return
		}
		for _, frag := range rep.ToolArgs {
			tc := map[string]any{"index": 0, "function": map[string]any{"arguments": frag}}
			if !e.event("", chatChunk(sc.Model, map[string]any{"tool_calls": []any{tc}}, nil), true) {
				return
			}
		}
	}
	if !e.event("", chatChunk(sc.Model, map[string]any{}, rep.Stop), false) {
		return
	}
	if sc.IncludeUsage {
		last := map[string]any{
			"id": "chatcmpl-mock-1", "object": "chat.completion.chunk", "created": mockCreated, "model": sc.Model,
			"choices": []any{}, "usage": chatUsage(rep.Usage),
		}
		if !e.event("", last, false) {
			return
		}
	}
	e.event("", "[DONE]", false)
}

// ---- OpenAI Responses ----

func respUsage(u Usage) map[string]any {
	return map[string]any{
		"input_tokens": u.In + u.CacheRead, "output_tokens": u.Out, "total_tokens": u.In + u.CacheRead + u.Out,
		"input_tokens_details":  map[string]any{"cached_tokens": u.CacheRead},
		"output_tokens_details": map[string]any{"reasoning_tokens": 0},
	}
}

func respOutput(rep reply) []any {
	if rep.ToolName != "" {
		return []any{map[string]any{"type": "function_call", "id": "fc_mock_1", "call_id": rep.ToolID,
			"name": rep.ToolName, "arguments": rep.args(), "status": "completed"}}
	}
	return []any{map[string]any{"type": "message", "id": "msg_mock_1", "status": "completed", "role": "assistant",
		"content": []any{map[string]any{"type": "output_text", "text": rep.text(), "annotations": []any{}}}}}
}

func respObject(sc scenario, rep reply, status string, withOutput bool) map[string]any {
	o := map[string]any{
		"id": "resp_mock_1", "object": "response", "created_at": mockCreated, "status": status,
		"model": sc.Model, "output": []any{},
	}
	if withOutput {
		o["output"] = respOutput(rep)
		o["usage"] = respUsage(rep.Usage)
		if rep.Stop == "length" {
			o["status"] = "incomplete"
			o["incomplete_details"] = map[string]any{"reason": "max_output_tokens"}
		}
	}
	return o
}

func serveResponses(e *emitter, sc scenario, rep reply) {
	if !sc.Stream {
		e.jsonBody(respObject(sc, rep, "completed", true))
		return
	}
	ev := func(name string, p map[string]any, delta bool) bool {
		p["type"] = name
		p["sequence_number"] = e.nextSeq()
		return e.event(name, p, delta)
	}
	e.header()
	if !ev("response.created", map[string]any{"response": respObject(sc, rep, "in_progress", false)}, false) ||
		!ev("response.in_progress", map[string]any{"response": respObject(sc, rep, "in_progress", false)}, false) {
		return
	}
	if rep.ToolName != "" {
		item := map[string]any{"type": "function_call", "id": "fc_mock_1", "call_id": rep.ToolID,
			"name": rep.ToolName, "arguments": "", "status": "in_progress"}
		if !ev("response.output_item.added", map[string]any{"output_index": 0, "item": item}, false) {
			return
		}
		for _, frag := range rep.ToolArgs {
			if !ev("response.function_call_arguments.delta", map[string]any{"item_id": "fc_mock_1", "output_index": 0, "delta": frag}, true) {
				return
			}
		}
		ev("response.function_call_arguments.done", map[string]any{"item_id": "fc_mock_1", "output_index": 0, "arguments": rep.args()}, false)
		ev("response.output_item.done", map[string]any{"output_index": 0, "item": respOutput(rep)[0]}, false)
	} else {
		item := map[string]any{"type": "message", "id": "msg_mock_1", "status": "in_progress", "role": "assistant", "content": []any{}}
		part := map[string]any{"type": "output_text", "text": "", "annotations": []any{}}
		if !ev("response.output_item.added", map[string]any{"output_index": 0, "item": item}, false) ||
			!ev("response.content_part.added", map[string]any{"item_id": "msg_mock_1", "output_index": 0, "content_index": 0, "part": part}, false) {
			return
		}
		for _, c := range rep.Chunks {
			if !ev("response.output_text.delta", map[string]any{"item_id": "msg_mock_1", "output_index": 0, "content_index": 0, "delta": c}, true) {
				return
			}
		}
		ev("response.output_text.done", map[string]any{"item_id": "msg_mock_1", "output_index": 0, "content_index": 0, "text": rep.text()}, false)
		ev("response.content_part.done", map[string]any{"item_id": "msg_mock_1", "output_index": 0, "content_index": 0,
			"part": map[string]any{"type": "output_text", "text": rep.text(), "annotations": []any{}}}, false)
		ev("response.output_item.done", map[string]any{"output_index": 0, "item": respOutput(rep)[0]}, false)
	}
	final := "response.completed"
	if rep.Stop == "length" {
		final = "response.incomplete"
	}
	ev(final, map[string]any{"response": respObject(sc, rep, "completed", true)}, false)
}
