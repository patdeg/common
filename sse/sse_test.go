package sse

import (
	"net/http/httptest"
	"testing"
)

func TestFrame(t *testing.T) {
	b, err := Frame("delta", map[string]any{"text": "a<b>&\"é"})
	if err != nil {
		t.Fatal(err)
	}
	want := "event: delta\ndata: {\"text\":\"a<b>&\\\"é\"}\n\n"
	if string(b) != want {
		t.Fatalf("%q", b)
	}
	if _, err := Frame("a\nb", nil); err == nil {
		t.Fatal("line break in name accepted")
	}
}

func TestWriter(t *testing.T) {
	rec := httptest.NewRecorder()
	w, err := Start(rec, 200)
	if err != nil {
		t.Fatal(err)
	}
	type done struct {
		ID      string  `json:"message_id"`
		Replace *string `json:"replace_text"`
	}
	if err := w.Event("done", done{ID: "msg_1"}); err != nil {
		t.Fatal(err)
	}
	if err := w.Ping(); err != nil {
		t.Fatal(err)
	}
	if got := rec.Body.String(); got != "event: done\ndata: {\"message_id\":\"msg_1\",\"replace_text\":null}\n\n: ping\n\n" {
		t.Fatalf("%q", got)
	}
	h := rec.Header()
	if h.Get("Content-Type") != "text/event-stream; charset=utf-8" || h.Get("Cache-Control") != "no-store" || h.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("headers %v", h)
	}
	if !rec.Flushed {
		t.Fatal("not flushed")
	}
}
