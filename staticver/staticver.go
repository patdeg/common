// Package staticver serves a fixed set of static files under versioned
// URLs, so a deploy never meets a stale browser or CDN copy.
//
// Every reference names a version: <prefix><name>?v=<first 12 hex of the
// SHA-256 of the bytes served>. A request with the current version may be
// cached for a year ("public, max-age=31536000, immutable"); without it,
// or with an old version, the file is still served but must be revalidated
// ("no-cache"). A new file is a new URL, so no purge is needed.
//
// Some files (a stylesheet, a web app manifest) name other static files.
// Their references (<prefix><name>) are rewritten to the versioned URLs
// first, and their own version is the hash of the rewritten bytes. They
// are processed in the order given, so a rewritten file may name one
// rewritten before it.
//
// File names are flat: a reference is <prefix> followed by letters,
// digits, '.', '_' or '-', so a name with a '/' can be served but is
// never found in a rewritten file. Sources must name files without a
// "?v=" query; the version is added here.
package staticver

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"regexp"
	"strconv"
)

// Immutable is the Cache-Control value of a request with the current version.
const Immutable = "public, max-age=31536000, immutable"

// Set is a built, read-only set of files. Safe for concurrent use.
type Set struct {
	prefix   string
	bodies   map[string][]byte
	versions map[string]string
	types    map[string]string
}

var refRE = regexp.MustCompile(`([A-Za-z0-9._-]+)`)

// Version returns the first 12 hex characters of SHA-256(body).
func Version(body []byte) string {
	s := sha256.Sum256(body)
	return hex.EncodeToString(s[:])[:12]
}

// Build reads every file of types (name -> Content-Type) from fsys.
// prefix is the URL path the files are served under, such as "/static/";
// it must start and end with '/'.
// rewrite lists the files whose references are rewritten, in order; a name
// in rewrite that is not in types is skipped. A reference to a file that is
// not served (or not yet versioned) is an error.
func Build(fsys fs.FS, prefix string, types map[string]string, rewrite []string) (*Set, error) {
	if len(prefix) < 1 || prefix[0] != '/' || prefix[len(prefix)-1] != '/' {
		return nil, errors.New("staticver: prefix must start and end with '/'")
	}
	s := &Set{prefix: prefix, bodies: map[string][]byte{}, versions: map[string]string{}, types: map[string]string{}}
	isRewrite := map[string]bool{}
	for _, n := range rewrite {
		isRewrite[n] = true
	}
	for name, ct := range types {
		s.types[name] = ct
		if isRewrite[name] {
			continue
		}
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("staticver: %w", err)
		}
		s.bodies[name] = b
		s.versions[name] = Version(b)
	}
	ref := regexp.MustCompile(regexp.QuoteMeta(prefix) + refRE.String())
	for _, name := range rewrite {
		if _, ok := types[name]; !ok {
			continue
		}
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("staticver: %w", err)
		}
		var missing string
		out := ref.ReplaceAllFunc(b, func(m []byte) []byte {
			n := string(m[len(prefix):])
			v, ok := s.versions[n]
			if !ok {
				if missing == "" {
					missing = n
				}
				return m
			}
			return []byte(prefix + n + "?v=" + v)
		})
		if missing != "" {
			return nil, fmt.Errorf("staticver: %s references %q, which is not served", name, missing)
		}
		s.bodies[name] = out
		s.versions[name] = Version(out)
	}
	return s, nil
}

// URL returns the versioned URL of a served file.
func (s *Set) URL(name string) (string, error) {
	v, ok := s.versions[name]
	if !ok {
		return "", fmt.Errorf("staticver: %q is not served", name)
	}
	return s.prefix + name + "?v=" + v, nil
}

// Versions returns a copy of name -> version.
func (s *Set) Versions() map[string]string {
	out := make(map[string]string, len(s.versions))
	for k, v := range s.versions {
		out[k] = v
	}
	return out
}

// Body returns the served bytes of a file.
func (s *Set) Body(name string) ([]byte, bool) {
	b, ok := s.bodies[name]
	return b, ok
}

// Serve writes the file name with its Content-Type and the Cache-Control
// rule above. It returns false, writing nothing, when name is not served.
func (s *Set) Serve(w http.ResponseWriter, r *http.Request, name string) bool {
	body, ok := s.bodies[name]
	if !ok {
		return false
	}
	cache := "no-cache"
	// The last ?v= wins, as in most Python frameworks.
	if vs := r.URL.Query()["v"]; len(vs) > 0 && vs[len(vs)-1] == s.versions[name] {
		cache = Immutable
	}
	h := w.Header()
	h.Set("Content-Type", s.types[name])
	h.Set("Content-Length", strconv.Itoa(len(body)))
	h.Set("Cache-Control", cache)
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	return true
}
