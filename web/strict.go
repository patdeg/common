package web

// StrictHeaders is a fixed, no-exceptions security header set for
// applications that serve every script, style, font and image from their
// own origin (no CDN, no inline code). Unlike SecurityHeadersMiddleware,
// whatever a handler sets for these headers is replaced, so one route
// cannot weaken the policy by accident.

import (
	"net/http"
	"strings"
)

// StrictCSP allows only same-origin resources, no inline script or style,
// no framing, no plugins and no <base>.
const StrictCSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; " +
	"manifest-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; " +
	"frame-ancestors 'none'"

// StrictHeadersConfig configures StrictHeaders.
type StrictHeadersConfig struct {
	// CSP is the Content-Security-Policy; empty means StrictCSP.
	CSP string
	// ReferrerPolicy; empty means "same-origin". ("no-referrer" makes
	// browsers send "Origin: null" on same-origin form posts, which breaks
	// Origin-based CSRF checks.)
	ReferrerPolicy string
	// PermissionsPolicy; empty means camera, microphone, geolocation and
	// interest-cohort off.
	PermissionsPolicy string
	// HSTS is the Strict-Transport-Security value; empty sends none (plain
	// HTTP inside a private network).
	HSTS string
	// NoIndex adds "X-Robots-Tag: noindex, nofollow".
	NoIndex bool
	// StaticPrefix: responses under this path keep the Cache-Control their
	// handler chose (default "no-cache"). Every other response gets
	// "no-store", whatever the handler said. Empty means no static path.
	StaticPrefix string
}

// strictWriter applies the headers just before the status line is written.
type strictWriter struct {
	http.ResponseWriter
	apply func(http.Header)
	done  bool
}

func (s *strictWriter) WriteHeader(code int) {
	if !s.done {
		s.done = true
		s.apply(s.ResponseWriter.Header())
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *strictWriter) Write(b []byte) (int, error) {
	if !s.done {
		s.WriteHeader(http.StatusOK)
	}
	return s.ResponseWriter.Write(b)
}

// Flush keeps streaming responses (server-sent events) working.
func (s *strictWriter) Flush() {
	if !s.done {
		s.WriteHeader(http.StatusOK)
	}
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (s *strictWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// StrictHeaders returns middleware that sets the strict header set on every
// response, including errors written by later middleware.
//
// The wrapped ResponseWriter implements http.Flusher and Unwrap, so
// http.NewResponseController reaches the server's writer (Hijack, write
// deadlines). It does not expose http.Hijacker through a type assertion;
// WebSocket libraries must use http.ResponseController.
func StrictHeaders(cfg StrictHeadersConfig) func(http.Handler) http.Handler {
	fixed := map[string]string{
		"Content-Security-Policy":      orDefault(cfg.CSP, StrictCSP),
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Referrer-Policy":              orDefault(cfg.ReferrerPolicy, "same-origin"),
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Permissions-Policy":           orDefault(cfg.PermissionsPolicy, "camera=(), microphone=(), geolocation=(), interest-cohort=()"),
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			static := cfg.StaticPrefix != "" && strings.HasPrefix(r.URL.Path, cfg.StaticPrefix)
			apply := func(h http.Header) {
				cache := "no-store"
				if static {
					cache = h.Get("Cache-Control")
					if cache == "" {
						cache = "no-cache"
					}
				}
				for _, k := range []string{"Server", "X-Powered-By", "Strict-Transport-Security", "X-Robots-Tag", "Pragma", "Expires"} {
					h.Del(k)
				}
				for k, v := range fixed {
					h.Set(k, v)
				}
				h.Set("Cache-Control", cache)
				if cfg.HSTS != "" {
					h.Set("Strict-Transport-Security", cfg.HSTS)
				}
				if cfg.NoIndex {
					h.Set("X-Robots-Tag", "noindex, nofollow")
				}
			}
			sw := &strictWriter{ResponseWriter: w, apply: apply}
			next.ServeHTTP(sw, r)
			if !sw.done { // the handler wrote nothing: net/http sends 200 after this
				sw.done = true
				apply(w.Header())
			}
		})
	}
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}
