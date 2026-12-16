package service

import (
	"bytes"
	"encoding/json"
	"strings"
)

// pproto is a wire protocol spoken by a client or an upstream.
type pproto string

const (
	protoChat      pproto = "chat"      // OpenAI POST /v1/chat/completions
	protoAnthropic pproto = "anthropic" // Anthropic POST /v1/messages
	protoResponses pproto = "responses" // OpenAI POST /v1/responses
)

// Canonical stop reasons (OpenAI chat vocabulary).
const (
	stopEnd    = "stop"
	stopLength = "length"
	stopTools  = "tool_calls"
)

// cUsage is protocol-neutral usage. In is the NON-cached input; cache tokens are
// kept apart (Anthropic semantics). Use Prompt() for the OpenAI-style total.
type cUsage struct {
	In, Out, CacheRead, CacheWrite int64
}

func (u cUsage) Prompt() int64 { return u.In + u.CacheRead + u.CacheWrite }
func (u cUsage) zero() bool    { return u.In == 0 && u.Out == 0 && u.CacheRead == 0 && u.CacheWrite == 0 }

// merge overlays non-zero fields of o ("last non-zero wins": Anthropic reports
// cumulative output tokens in message_delta).
func (u *cUsage) merge(o cUsage) {
	if o.In > 0 {
		u.In = o.In
	}
	if o.Out > 0 {
		u.Out = o.Out
	}
	if o.CacheRead > 0 {
		u.CacheRead = o.CacheRead
	}
	if o.CacheWrite > 0 {
		u.CacheWrite = o.CacheWrite
	}
}

// cPart is one piece of a message.
type cPart struct {
	Kind      string // text | image | tool_use | tool_result | thinking | redacted_thinking
	Text      string // text, tool_result content, or thinking text
	MediaType string // image
	B64       string // image: base64 payload
	URL       string // image: remote URL
	ID        string // tool_use id
	Name      string // tool_use name
	Args      string // tool_use arguments (JSON text)
	ForID     string // tool_result: id of the tool_use it answers
	Signature string // Anthropic thinking signature (opaque)
	IsError   bool
}

type cMsg struct {
	Role  string // user | assistant
	Parts []cPart
}

type cTool struct {
	Name, Description string
	Schema            json.RawMessage
}

type cToolChoice struct {
	Mode string // auto | none | any | tool
	Name string
}

// cReq is the canonical request used for cross-protocol conversion.
type cReq struct {
	Model          string
	System         string
	Messages       []cMsg
	Tools          []cTool
	ToolChoice     *cToolChoice
	MaxTokens      int
	Temperature    *float64
	TopP           *float64
	Stop           []string
	Stream         bool
	N              int             // OpenAI chat n; 0/1 = single candidate
	ResponseFormat json.RawMessage // OpenAI response_format object (raw)
}

type cToolCall struct{ ID, Name, Args string }

// cResp is the canonical non-stream response.
type cResp struct {
	ID, Model string
	Text      string
	Tools     []cToolCall
	Stop      string
	Usage     cUsage
}

// ---- small helpers shared by all protocol files ----

func jsonMap(b []byte) (map[string]any, error) {
	var m map[string]any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	return m, nil
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any) int64 {
	switch t := v.(type) {
	case json.Number:
		i, err := t.Int64()
		if err != nil {
			f, _ := t.Float64()
			return int64(f)
		}
		return i
	case float64:
		return int64(t)
	case int64:
		return t
	case int:
		return int64(t)
	}
	return 0
}

func fptr(v any) *float64 {
	switch t := v.(type) {
	case json.Number:
		f, err := t.Float64()
		if err == nil {
			return &f
		}
	case float64:
		return &t
	}
	return nil
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func arr(v any) []any {
	a, _ := v.([]any)
	return a
}

func marshal(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// textOfParts concatenates text parts of a string / []parts value.
func textOfParts(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		var sb strings.Builder
		for _, p := range t {
			switch pt := p.(type) {
			case string:
				sb.WriteString(pt)
			case map[string]any:
				if s, ok := pt["text"].(string); ok {
					sb.WriteString(s)
				}
			}
		}
		return sb.String()
	}
	return ""
}

// imageFromURL turns an http(s) or data: URL into an image part.
func imageFromURL(u string) cPart {
	if strings.HasPrefix(u, "data:") {
		if i := strings.Index(u, ";base64,"); i > 0 {
			return cPart{Kind: "image", MediaType: u[len("data:"):i], B64: u[i+len(";base64,"):]}
		}
	}
	return cPart{Kind: "image", URL: u}
}

// imageURL renders an image part as an OpenAI-style URL (data: URL for base64).
func (p cPart) imageURL() string {
	if p.URL != "" {
		return p.URL
	}
	mt := p.MediaType
	if mt == "" {
		mt = "image/png"
	}
	return "data:" + mt + ";base64," + p.B64
}

// argsJSON returns tool arguments as valid JSON text ("{}" when empty/invalid).
func argsJSON(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || !json.Valid([]byte(s)) {
		return "{}"
	}
	return s
}

// partsOfKind filters parts.
func partsOfKind(ps []cPart, kind string) []cPart {
	var out []cPart
	for _, p := range ps {
		if p.Kind == kind {
			out = append(out, p)
		}
	}
	return out
}

func joinText(ps []cPart) string {
	var sb strings.Builder
	for _, p := range ps {
		if p.Kind == "text" {
			sb.WriteString(p.Text)
		}
	}
	return sb.String()
}
