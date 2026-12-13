package staticver

import (
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testFS() fstest.MapFS {
	return fstest.MapFS{
		"a.png":    {Data: []byte("PNG")},
		"app.css":  {Data: []byte("body{background:url(/static/a.png)}")},
		"more.css": {Data: []byte("@import '/static/app.css';")},
	}
}

var types = map[string]string{"a.png": "image/png", "app.css": "text/css", "more.css": "text/css"}

func TestBuildRewritesReferences(t *testing.T) {
	s, err := Build(testFS(), "/static/", types, []string{"app.css", "more.css", "absent.css"})
	if err != nil {
		t.Fatal(err)
	}
	png := Version([]byte("PNG"))
	css, _ := s.Body("app.css")
	if string(css) != "body{background:url(/static/a.png?v="+png+")}" {
		t.Fatalf("%s", css)
	}
	if s.Versions()["app.css"] != Version(css) {
		t.Fatal("version of a rewritten file is not the hash of what is served")
	}
	more, _ := s.Body("more.css")
	if !strings.Contains(string(more), "/static/app.css?v="+Version(css)) {
		t.Fatalf("%s", more)
	}
	u, err := s.URL("a.png")
	if err != nil || u != "/static/a.png?v="+png {
		t.Fatal(u, err)
	}
	if _, err := s.URL("nope"); err == nil {
		t.Fatal("unknown name accepted")
	}
}

func TestBuildRefusesUnknownReference(t *testing.T) {
	fs := testFS()
	fs["app.css"] = &fstest.MapFile{Data: []byte("url(/static/missing.png)")}
	if _, err := Build(fs, "/static/", types, []string{"app.css"}); err == nil {
		t.Fatal("missing reference accepted")
	}
	// order matters: more.css before app.css cannot name it
	if _, err := Build(testFS(), "/static/", types, []string{"more.css", "app.css"}); err == nil {
		t.Fatal("forward reference accepted")
	}
}

func TestServe(t *testing.T) {
	s, _ := Build(testFS(), "/static/", types, []string{"app.css"})
	v := s.Versions()["a.png"]
	for _, c := range []struct {
		url, cache string
	}{
		{"/static/a.png?v=" + v, Immutable},
		{"/static/a.png", "no-cache"},
		{"/static/a.png?v=old", "no-cache"},
		{"/static/a.png?v=old&v=" + v, Immutable},
	} {
		rec := httptest.NewRecorder()
		if !s.Serve(rec, httptest.NewRequest("GET", c.url, nil), "a.png") {
			t.Fatal("not served")
		}
		if rec.Header().Get("Cache-Control") != c.cache || rec.Body.String() != "PNG" || rec.Header().Get("Content-Type") != "image/png" {
			t.Errorf("%s: %v %q", c.url, rec.Header(), rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	s.Serve(rec, httptest.NewRequest("HEAD", "/static/a.png", nil), "a.png")
	if rec.Body.Len() != 0 || rec.Header().Get("Content-Length") != "3" {
		t.Fatal("HEAD")
	}
	if s.Serve(httptest.NewRecorder(), httptest.NewRequest("GET", "/static/x", nil), "x") {
		t.Fatal("unknown file served")
	}
}

func TestBuildValidatesInput(t *testing.T) {
	for _, p := range []string{"", "static/", "/static"} {
		if _, err := Build(testFS(), p, types, nil); err == nil {
			t.Errorf("prefix %q accepted", p)
		}
	}
	if _, err := Build(testFS(), "/static/", map[string]string{"absent.js": "text/javascript"}, nil); err == nil {
		t.Fatal("missing file accepted")
	}
	if _, err := Build(testFS(), "/static/", types, []string{"app.css", "app.css"}); err != nil {
		t.Fatalf("duplicate rewrite entry: %v", err)
	}
}
