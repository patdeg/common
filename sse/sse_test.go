package sse

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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

// noFlush hides the Flusher of an httptest.ResponseRecorder.
type noFlush struct{ http.ResponseWriter }

func TestStartNeedsFlusher(t *testing.T) {
	if _, err := Start(noFlush{httptest.NewRecorder()}, 200); !errors.Is(err, ErrNoFlush) {
		t.Fatalf("got %v", err)
	}
}

func TestFrameErrors(t *testing.T) {
	if _, err := Frame("a\rb", nil); err == nil {
		t.Fatal("carriage return in name accepted")
	}
	if _, err := Frame("x", make(chan int)); err == nil {
		t.Fatal("unmarshalable value accepted")
	}
}

func TestWriterConcurrent(t *testing.T) {
	rec := httptest.NewRecorder()
	w, err := Start(rec, 200) // the recorder is not thread-safe: Writer must lock
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); _ = w.Event("e", map[string]int{"n": 1}) }()
		go func() { defer wg.Done(); _ = w.Ping() }()
	}
	wg.Wait()
	body := rec.Body.String()
	if strings.Count(body, "event: e\ndata: {\"n\":1}\n\n") != 8 || strings.Count(body, ": ping\n\n") != 8 {
		t.Fatalf("interleaved output %q", body)
	}
}

// FuzzFrame checks that no event name or string value can add a line to
// the frame (which would let data inject a new SSE field or event).
func FuzzFrame(f *testing.F) {
	f.Add("delta", "hello")
	f.Add("x", "line\nbreak\r\u2028\u2029")
	f.Add("", "")
	f.Fuzz(func(t *testing.T, name, value string) {
		b, err := Frame(name, map[string]string{"v": value})
		if err != nil {
			if !strings.ContainsAny(name, "\r\n") {
				t.Fatalf("name %q refused: %v", name, err)
			}
			return
		}
		if !bytes.HasPrefix(b, []byte("event: "+name+"\ndata: ")) || !bytes.HasSuffix(b, []byte("\n\n")) {
			t.Fatalf("bad frame %q", b)
		}
		if n := bytes.Count(b, []byte("\n")); n != 3 || bytes.ContainsRune(b, '\r') {
			t.Fatalf("frame has extra line breaks: %q", b)
		}
	})
}
