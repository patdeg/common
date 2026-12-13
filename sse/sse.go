// Package sse writes server-sent events (text/event-stream).
//
// Each event is framed as
//
//	event: <name>
//	data: <compact JSON>
//	<blank line>
//
// and a keep-alive is the comment line ": ping". JSON is compact and does
// not escape '<', '>' or '&' (the stream is not HTML). It parses to the
// same values as Python's json.dumps(v, separators=(",", ":"),
// ensure_ascii=False); the bytes can differ only where Go escapes U+2028
// and U+2029, and in key order (struct field order, or sorted for maps).
// A client must compare parsed values, never event bytes.
package sse

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
)

// Writer sends events on one response. It is safe for concurrent use, so a
// keep-alive goroutine can share it with the producer.
type Writer struct {
	mu      sync.Mutex
	w       http.ResponseWriter
	flusher http.Flusher
}

// ErrNoFlush means the ResponseWriter cannot flush, so events would be
// buffered and the stream would look stalled.
var ErrNoFlush = errors.New("sse: response writer cannot flush")

// Start sets the stream headers (Content-Type, Cache-Control: no-store,
// X-Accel-Buffering: no), writes the status and returns a Writer.
func Start(w http.ResponseWriter, status int) (*Writer, error) {
	f, ok := w.(http.Flusher)
	if !ok {
		return nil, ErrNoFlush
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	h.Del("Content-Length")
	w.WriteHeader(status)
	f.Flush()
	return &Writer{w: w, flusher: f}, nil
}

// Marshal returns compact JSON without HTML escaping.
func Marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// Frame returns the bytes of one event.
func Frame(name string, v any) ([]byte, error) {
	if strings.ContainsAny(name, "\r\n") {
		return nil, errors.New("sse: event name contains a line break")
	}
	data, err := Marshal(v)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(name)+len(data)+16)
	out = append(out, "event: "...)
	out = append(out, name...)
	out = append(out, "\ndata: "...)
	out = append(out, data...)
	out = append(out, "\n\n"...)
	return out, nil
}

// Event writes and flushes one event.
func (s *Writer) Event(name string, v any) error {
	b, err := Frame(name, v)
	if err != nil {
		return err
	}
	return s.write(b)
}

// Ping writes the keep-alive comment ": ping".
func (s *Writer) Ping() error { return s.write([]byte(": ping\n\n")) }

func (s *Writer) write(b []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.w.Write(b); err != nil {
		return err
	}
	s.flusher.Flush()
	return nil
}
