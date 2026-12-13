package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStrictHeaders(t *testing.T) {
	h := StrictHeaders(StrictHeadersConfig{StaticPrefix: "/static/", HSTS: "max-age=31536000", NoIndex: true})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=60")
			w.Header().Set("Content-Security-Policy", "default-src *")
			w.Header().Set("Server", "x")
			if r.URL.Path == "/static/none" {
				w.Header().Del("Cache-Control")
			}
			_, _ = w.Write([]byte("ok"))
		}))
	cases := map[string]string{"/page": "no-store", "/static/a.css": "public, max-age=60", "/static/none": "no-cache"}
	for path, cache := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		got := rec.Header()
		if got.Get("Cache-Control") != cache {
			t.Errorf("%s: cache %q", path, got.Get("Cache-Control"))
		}
		if got.Get("Content-Security-Policy") != StrictCSP || got.Get("Server") != "" ||
			got.Get("X-Frame-Options") != "DENY" || got.Get("Strict-Transport-Security") != "max-age=31536000" ||
			got.Get("X-Robots-Tag") != "noindex, nofollow" || got.Get("Referrer-Policy") != "same-origin" {
			t.Errorf("%s: %v", path, got)
		}
	}
}

func TestStrictHeadersWithoutHSTSAndExplicitStatus(t *testing.T) {
	h := StrictHeaders(StrictHeadersConfig{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/static/x", nil))
	if rec.Code != http.StatusTeapot || rec.Header().Get("Strict-Transport-Security") != "" ||
		rec.Header().Get("X-Robots-Tag") != "" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
}

func TestStrictHeadersFlush(t *testing.T) {
	h := StrictHeaders(StrictHeadersConfig{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NewResponseController(w).Flush()
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if !rec.Flushed || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("flush lost the headers")
	}
}

func TestStrictHeadersEmptyHandler(t *testing.T) {
	h := StrictHeaders(StrictHeadersConfig{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Header().Get("Content-Security-Policy") != StrictCSP || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("headers missing when the handler writes nothing: %v", rec.Header())
	}
}
