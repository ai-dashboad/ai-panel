package service

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// sseEvent is one Server-Sent Event.
type sseEvent struct {
	Event string
	Data  string
}

const maxSSELine = 8 << 20

var errSSELineTooLong = errors.New("sse line too long")

// sseReader parses an SSE byte stream into events.
type sseReader struct{ br *bufio.Reader }

func newSSEReader(r io.Reader) *sseReader {
	return &sseReader{br: bufio.NewReaderSize(r, 64<<10)}
}

// Next returns the next event with data. At end of stream it returns io.EOF
// (a final unterminated event is still delivered first).
func (r *sseReader) Next() (sseEvent, error) {
	var ev sseEvent
	var data []string
	have := false
	for {
		line, err := r.readLine()
		if err != nil {
			if have && len(data) > 0 {
				ev.Data = strings.Join(data, "\n")
				return ev, nil
			}
			return sseEvent{}, err
		}
		if line == "" { // dispatch
			if have && len(data) > 0 {
				ev.Data = strings.Join(data, "\n")
				return ev, nil
			}
			ev, data, have = sseEvent{}, nil, false
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, val, _ := strings.Cut(line, ":")
		val = strings.TrimPrefix(val, " ")
		switch field {
		case "event":
			ev.Event, have = val, true
		case "data":
			data, have = append(data, val), true
		}
	}
}

func (r *sseReader) readLine() (string, error) {
	var sb strings.Builder
	for {
		chunk, isPrefix, err := r.br.ReadLine()
		if err != nil {
			if sb.Len() > 0 && errors.Is(err, io.EOF) {
				return sb.String(), nil
			}
			return "", err
		}
		sb.Write(chunk)
		if sb.Len() > maxSSELine {
			return "", errSSELineTooLong
		}
		if !isPrefix {
			return sb.String(), nil
		}
	}
}

// sseWriter writes events to the client and flushes after every event.
type sseWriter struct {
	w       http.ResponseWriter
	flusher http.Flusher
	wrote   bool
}

func newSSEWriter(w http.ResponseWriter) *sseWriter {
	f, _ := w.(http.Flusher)
	return &sseWriter{w: w, flusher: f}
}

// begin sends the streaming headers. Call once, before the first event.
func (s *sseWriter) begin() {
	h := s.w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	s.w.WriteHeader(http.StatusOK)
	s.wrote = true
	s.flush()
}

func (s *sseWriter) flush() {
	if s.flusher != nil {
		s.flusher.Flush()
	}
}

// send writes one event (name may be empty) and flushes.
func (s *sseWriter) send(name string, data []byte) error {
	var sb strings.Builder
	if name != "" {
		sb.WriteString("event: ")
		sb.WriteString(name)
		sb.WriteString("\n")
	}
	for _, line := range strings.Split(string(data), "\n") {
		sb.WriteString("data: ")
		sb.WriteString(line)
		sb.WriteString("\n")
	}
	sb.WriteString("\n")
	if _, err := io.WriteString(s.w, sb.String()); err != nil {
		return err
	}
	s.flush()
	return nil
}

// idleBody cancels the upstream request when no byte arrives for d.
type idleBody struct {
	rc    io.ReadCloser
	timer *time.Timer
	d     time.Duration
	fired atomic.Bool
}

func newIdleBody(rc io.ReadCloser, d time.Duration, cancel context.CancelFunc) *idleBody {
	b := &idleBody{rc: rc, d: d}
	if d > 0 {
		b.timer = time.AfterFunc(d, func() {
			b.fired.Store(true)
			cancel()
		})
	}
	return b
}

func (b *idleBody) Read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	if n > 0 && b.timer != nil {
		b.timer.Reset(b.d)
	}
	return n, err
}

func (b *idleBody) Close() error {
	if b.timer != nil {
		b.timer.Stop()
	}
	return b.rc.Close()
}

// idleTimedOut reports whether the idle watchdog (not the client) ended the stream.
func (b *idleBody) idleTimedOut() bool { return b.fired.Load() }
