package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

// errUpstreamInBand marks an error event the upstream sent inside a 200 stream.
type errUpstreamInBand struct{ msg string }

func (e *errUpstreamInBand) Error() string { return e.msg }

type heldEvent struct {
	raw sseEvent
	evs []sEvent
}

// streamRun is the per-attempt streaming state.
type streamRun struct {
	c        *llmCall
	same     bool
	out      *sseWriter
	enc      streamEncoder
	tracked  cUsage
	outChars int
}

// doStream forwards an upstream SSE response incrementally.
//
// Phase 1 (nothing written to the client yet): read until the first canonical
// event. Any failure here is retryable on the next candidate.
// Phase 2 (committed): events are flushed as they arrive; failures can no
// longer fail over, so we abort the stream in-band and settle what was consumed.
func (c *llmCall) doStream(resp *http.Response, cancel context.CancelFunc, p data.Provider, up pproto, key string) (outcome, *cErr) {
	body := newIdleBody(resp.Body, c.s.timeouts().StreamIdle, cancel)
	defer body.Close()
	if ct := resp.Header.Get("Content-Type"); strings.Contains(ct, "application/json") {
		return outRetry, newErr(http.StatusBadGateway, "upstream did not return an event stream")
	}
	rd := newSSEReader(body)
	dec := newDecoder(up)

	var pre []heldEvent
	for {
		raw, err := rd.Next()
		if err != nil {
			if c.r.Context().Err() != nil {
				c.status = 499
				c.note("client disconnected before first byte")
				return outDone, nil
			}
			msg := "upstream stream ended before the first event"
			if body.idleTimedOut() {
				msg = "upstream stream idle timeout before the first event"
			} else if !errors.Is(err, io.EOF) {
				msg += ": " + strings.ReplaceAll(err.Error(), key, "***")
			}
			return outRetry, &cErr{Status: http.StatusBadGateway, Kind: "api_error", Message: msg}
		}
		evs := dec.Feed(raw)
		for _, ev := range evs {
			if ev.Kind == evError {
				return outRetry, newErr(http.StatusBadGateway, "upstream error before first byte: "+truncate(ev.Err, 200))
			}
		}
		pre = append(pre, heldEvent{raw, evs})
		if len(evs) > 0 {
			break
		}
	}

	// ---- commit: from here on we own the client connection ----
	out := newSSEWriter(c.w)
	out.begin()
	c.status = http.StatusOK
	run := &streamRun{c: c, same: up == c.client, out: out}
	run.enc = newEncoder(c.client, out, encOpts{
		ID: clientObjectID(c.client, shortID(c.requestID)), Model: c.modelID, IncludeUsage: c.wantsUsage,
	})

	var termErr error
	for _, h := range pre {
		if termErr = run.handle(h.raw, h.evs); termErr != nil {
			break
		}
	}
	var readErr error
	if termErr == nil {
		for {
			raw, err := rd.Next()
			if err != nil {
				readErr = err
				break
			}
			if termErr = run.handle(raw, dec.Feed(raw)); termErr != nil {
				break
			}
		}
	}
	c.finishStream(run, dec, p, body, termErr, readErr)
	return outDone, nil
}

// handle accounts for one upstream SSE event and forwards it.
func (r *streamRun) handle(raw sseEvent, evs []sEvent) error {
	usageOnly := len(evs) > 0
	for _, ev := range evs {
		switch ev.Kind {
		case evStart, evUsage:
			r.tracked.merge(ev.Usage)
		case evText:
			r.outChars += len(ev.Text)
		case evToolStart:
			r.outChars += len(ev.ToolName)
		case evToolArgs:
			r.outChars += len(ev.Text)
		case evError:
			return &errUpstreamInBand{msg: ev.Err}
		}
		if ev.Kind != evUsage || !ev.UsageOnly {
			usageOnly = false
		}
	}
	if r.same {
		// we injected include_usage upstream; hide the extra chunk if the client did not ask for it
		if usageOnly && r.c.client == protoChat && !r.c.wantsUsage {
			return nil
		}
		return r.out.send(raw.Event, []byte(r.c.echoStr(raw.Data))) // echoStr: public model name under a mapping
	}
	for _, ev := range evs {
		if err := r.enc.Event(ev); err != nil {
			return err
		}
	}
	return nil
}

// finishStream closes the client stream and settles billing exactly once.
func (c *llmCall) finishStream(run *streamRun, dec streamDecoder, p data.Provider, body *idleBody, termErr, readErr error) {
	clientGone := c.r.Context().Err() != nil && !body.idleTimedOut()
	var inBand *errUpstreamInBand
	clean := termErr == nil && errors.Is(readErr, io.EOF) && dec.Complete()

	u := c.finalUsage(run.tracked, run.outChars, clean)
	switch {
	case clean:
		if run.same {
			if cd, ok := dec.(*chatDecoder); ok && !cd.done {
				_ = run.out.send("", []byte("[DONE]")) // upstream skipped the sentinel; clients expect it
			}
		} else if err := run.enc.Finish(u); err != nil {
			clientGone = true
			c.note("client disconnected while finishing stream")
		}
		c.success = !clientGone
	case clientGone || (termErr != nil && !errors.As(termErr, &inBand)):
		c.note("client_disconnected_mid_stream; billed_consumed_tokens")
	default:
		msg := "upstream stream interrupted"
		switch {
		case errors.As(termErr, &inBand):
			msg = "upstream error: " + truncate(inBand.msg, 200)
		case body.idleTimedOut():
			msg = "upstream stream idle timeout"
		case readErr != nil && !errors.Is(readErr, io.EOF):
			msg = "upstream stream interrupted: " + truncate(readErr.Error(), 120)
		case errors.Is(readErr, io.EOF):
			msg = "upstream stream ended without a terminal event"
		}
		run.enc.Abort("upstream stream interrupted")
		c.errMsg = msg
		c.note("billed_consumed_tokens")
	}
	c.settle(p, u)
}
