package service

// sKind is the kind of a canonical stream event.
type sKind int

const (
	evStart     sKind = iota // stream opened (ID/Model, maybe input usage)
	evText                   // text delta
	evToolStart              // new tool call (Idx, ToolID, ToolName)
	evToolArgs               // tool-call argument fragment (Idx, Text)
	evUsage                  // usage update
	evStop                   // stop reason known (Stop)
	evError                  // upstream reported an error in-band
)

// sEvent is a protocol-neutral stream event produced by a decoder and
// consumed by an encoder.
type sEvent struct {
	Kind      sKind
	ID, Model string
	Text      string
	Idx       int
	ToolID    string
	ToolName  string
	Usage     cUsage
	Stop      string
	UsageOnly bool // chat: chunk carried only usage (choices: [])
	Err       string
}

// streamDecoder turns upstream SSE events into canonical events.
type streamDecoder interface {
	Feed(sseEvent) []sEvent
	// Complete reports whether the upstream signalled a clean end of stream.
	Complete() bool
}

// streamEncoder renders canonical events in the client's wire format.
type streamEncoder interface {
	Event(sEvent) error
	// Finish emits the terminal events after a clean upstream end.
	Finish(u cUsage) error
	// Abort tells the client the stream died (in-band, native shape).
	Abort(msg string)
}

func newDecoder(p pproto) streamDecoder {
	switch p {
	case protoAnthropic:
		return &anthropicDecoder{blockTool: map[int]int{}}
	case protoResponses:
		return &responsesDecoder{tools: map[int]int{}}
	default:
		return &chatDecoder{seen: map[int]bool{}}
	}
}

type encOpts struct {
	ID           string // response id suffix
	Model        string // model name echoed to the client
	IncludeUsage bool   // chat: client asked for stream_options.include_usage
}

func newEncoder(p pproto, out *sseWriter, o encOpts) streamEncoder {
	switch p {
	case protoAnthropic:
		return &anthropicEncoder{out: out, o: o}
	case protoResponses:
		return &responsesEncoder{out: out, o: o}
	default:
		return &chatEncoder{out: out, o: o}
	}
}

// mapStop normalises vendor stop reasons into the canonical vocabulary.
func mapStopAnthropic(s string) string {
	switch s {
	case "max_tokens":
		return stopLength
	case "tool_use":
		return stopTools
	default:
		return stopEnd
	}
}

func mapStopChat(s string) string {
	switch s {
	case "length":
		return stopLength
	case "tool_calls", "function_call":
		return stopTools
	default:
		return stopEnd
	}
}

func stopToAnthropic(s string) string {
	switch s {
	case stopLength:
		return "max_tokens"
	case stopTools:
		return "tool_use"
	default:
		return "end_turn"
	}
}
