package service

import (
	"encoding/json"
	"fmt"
	"time"
)

// OpenAIChatToAnthropic converts an OpenAI chat/completions body to Anthropic /v1/messages.
func OpenAIChatToAnthropic(body []byte) ([]byte, error) {
	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	model, _ := raw["model"].(string)
	msgs, _ := raw["messages"].([]interface{})
	maxTokens := 4096
	if v, ok := raw["max_tokens"].(float64); ok && v > 0 {
		maxTokens = int(v)
	} else if v, ok := raw["max_completion_tokens"].(float64); ok && v > 0 {
		maxTokens = int(v)
	}

	var systemParts []string
	outMsgs := make([]map[string]interface{}, 0, len(msgs))
	for _, item := range msgs {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		role, _ := m["role"].(string)
		content := stringifyContent(m["content"])
		if role == "system" {
			if content != "" {
				systemParts = append(systemParts, content)
			}
			continue
		}
		if role == "assistant" || role == "user" {
			outMsgs = append(outMsgs, map[string]interface{}{"role": role, "content": content})
		}
	}
	if len(outMsgs) == 0 {
		outMsgs = append(outMsgs, map[string]interface{}{"role": "user", "content": "Hello"})
	}

	req := map[string]interface{}{
		"model":      model,
		"max_tokens": maxTokens,
		"messages":   outMsgs,
		"stream":     false,
	}
	if len(systemParts) > 0 {
		sys := ""
		for i, p := range systemParts {
			if i > 0 {
				sys += "\n\n"
			}
			sys += p
		}
		req["system"] = sys
	}
	if t, ok := raw["temperature"].(float64); ok {
		req["temperature"] = t
	}
	if t, ok := raw["top_p"].(float64); ok {
		req["top_p"] = t
	}
	return json.Marshal(req)
}

func stringifyContent(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case []interface{}:
		var out string
		for _, part := range t {
			if m, ok := part.(map[string]interface{}); ok {
				if m["type"] == "text" {
					if s, ok := m["text"].(string); ok {
						out += s
					}
				}
			} else if s, ok := part.(string); ok {
				out += s
			}
		}
		return out
	default:
		if v == nil {
			return ""
		}
		b, _ := json.Marshal(v)
		return string(b)
	}
}

// AnthropicToOpenAIChat maps Anthropic messages response to OpenAI chat.completion.
func AnthropicToOpenAIChat(body []byte, model string) ([]byte, error) {
	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	if errObj, ok := raw["error"].(map[string]interface{}); ok {
		msg, _ := errObj["message"].(string)
		if msg == "" {
			msg = "anthropic error"
		}
		return nil, fmt.Errorf("%s", msg)
	}

	content := ""
	if arr, ok := raw["content"].([]interface{}); ok {
		for _, part := range arr {
			if m, ok := part.(map[string]interface{}); ok && m["type"] == "text" {
				if t, ok := m["text"].(string); ok {
					content += t
				}
			}
		}
	}
	finish := "stop"
	if s, ok := raw["stop_reason"].(string); ok {
		switch s {
		case "end_turn", "stop_sequence":
			finish = "stop"
		case "max_tokens":
			finish = "length"
		case "tool_use":
			finish = "tool_calls"
		default:
			finish = s
		}
	}
	id, _ := raw["id"].(string)
	if id == "" {
		id = "chatcmpl-anthropic"
	}
	usageIn, usageOut := int64(0), int64(0)
	if u, ok := raw["usage"].(map[string]interface{}); ok {
		usageIn = asInt64(u["input_tokens"])
		usageOut = asInt64(u["output_tokens"])
	}
	out := map[string]interface{}{
		"id": id, "object": "chat.completion", "created": time.Now().Unix(), "model": model,
		"choices": []map[string]interface{}{{
			"index": 0,
			"message": map[string]interface{}{
				"role": "assistant", "content": content,
			},
			"finish_reason": finish,
		}},
		"usage": map[string]interface{}{
			"prompt_tokens": usageIn, "completion_tokens": usageOut, "total_tokens": usageIn + usageOut,
		},
	}
	return json.Marshal(out)
}
