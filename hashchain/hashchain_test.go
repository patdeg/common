package hashchain

import (
	"encoding/json"
	"errors"
	"math/big"
	"testing"
)

func TestCanonicalMatchesPython(t *testing.T) {
	// Expected strings were produced with
	// json.dumps(v, sort_keys=True, separators=(",", ":"), ensure_ascii=False)
	cases := []struct {
		in   string
		want string
	}{
		{`{"b":1,"a":[true,false,null],"c":{"z":"","y":-0}}`, `{"a":[true,false,null],"b":1,"c":{"y":0,"z":""}}`},
		{`{"s":"quote\" back\\ nl\n cr\r tab\t bs\b ff\f"}`, `{"s":"quote\" back\\ nl\n cr\r tab\t bs\b ff\f"}`},
		{`{"s":"\u0001\u001f\u007f"}`, "{\"s\":\"\\u0001\\u001f\u007f\"}"},
		{`{"s":"<&>   é 😀"}`, "{\"s\":\"<&>   é 😀\"}"},
		{`{"é":1,"z":2,"Z":3,"a":4}`, `{"Z":3,"a":4,"z":2,"é":1}`},
		{`{"n":123456789012345678901234567890}`, `{"n":123456789012345678901234567890}`},
		{`{"k":1,"k":2}`, `{"k":2}`},
	}
	for _, c := range cases {
		v, err := DecodeJSON([]byte(c.in))
		if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		got, err := Canonical(v)
		if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		if string(got) != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

func TestCanonicalRefusesFloats(t *testing.T) {
	for _, in := range []string{`{"x":1.0}`, `{"x":1e3}`, `[2E1]`} {
		v, _ := DecodeJSON([]byte(in))
		if _, err := Canonical(v); !errors.Is(err, ErrFloat) {
			t.Errorf("%s: %v", in, err)
		}
	}
	if _, err := Canonical(1.5); !errors.Is(err, ErrFloat) {
		t.Error("float64 accepted")
	}
	if _, err := Canonical(struct{}{}); err == nil {
		t.Error("struct accepted")
	}
}

func TestCanonicalNativeTypes(t *testing.T) {
	got, err := Canonical(map[string]any{
		"i": 1, "i64": int64(-2), "u": uint64(3), "b": big.NewInt(4),
		"ss": []string{"x"}, "ms": map[string]string{"k": "v"}, "n": json.Number("5"),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"b":4,"i":1,"i64":-2,"ms":{"k":"v"},"n":5,"ss":["x"],"u":3}`
	if string(got) != want {
		t.Fatal(string(got))
	}
}

func TestGenesis(t *testing.T) {
	// sha256(b"p:" + b"c")
	if Genesis("p:", "c") != HashHex([]byte("p:c")) {
		t.Fatal("genesis")
	}
}

func chain(t *testing.T, n int) ([]Entry, string) {
	t.Helper()
	prev := Genesis("test:", "c1")
	var out []Entry
	for i := 1; i <= n; i++ {
		rec := map[string]any{"seq": i, "prev_hash": prev, "x": "y"}
		h, err := HashRecord(rec)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, Entry{Seq: int64(i), PrevHash: prev, Hash: h, Record: rec})
		prev = h
	}
	return out, prev
}

func run(entries []Entry, head *Head) Result {
	v := NewVerifier("c1", Genesis("test:", "c1"))
	for _, e := range entries {
		v.Add(e)
	}
	return v.Finish(head)
}

func TestVerify(t *testing.T) {
	es, last := chain(t, 3)
	if r := run(es, &Head{3, last}); !r.OK || r.Count != 3 || r.Line() != "OK c1 3 "+last {
		t.Fatalf("%+v", r)
	}
	if r := run(nil, nil); !r.OK || r.Count != 0 {
		t.Fatalf("empty %+v", r)
	}
	cases := []struct {
		name   string
		mutate func([]Entry) ([]Entry, *Head)
		line   string
	}{
		{"gap", func(e []Entry) ([]Entry, *Head) { return []Entry{e[0], e[2]}, nil }, "FAIL c1 seq=2 sequence gap"},
		{"prev", func(e []Entry) ([]Entry, *Head) { e[1].PrevHash = "x"; return e, nil }, "FAIL c1 seq=2 prev_hash mismatch"},
		{"hash", func(e []Entry) ([]Entry, *Head) {
			e[2].Record = map[string]any{"seq": 3, "prev_hash": e[2].PrevHash, "x": "tampered"}
			return e, nil
		}, "FAIL c1 seq=3 hash mismatch"},
		{"unreadable", func(e []Entry) ([]Entry, *Head) { e[0].Err = errors.New("bad json"); return e, nil }, "FAIL c1 seq=1 unreadable event"},
		{"wrong chain", func(e []Entry) ([]Entry, *Head) { e[0].Err = ErrWrongChain; return e, nil }, "FAIL c1 seq=1 wrong chain"},
		{"head missing", func(e []Entry) ([]Entry, *Head) { return e, nil }, "FAIL c1 seq=3 head missing"},
		{"head mismatch", func(e []Entry) ([]Entry, *Head) { return e, &Head{2, "x"} }, "FAIL c1 seq=2 head does not match"},
	}
	for _, c := range cases {
		es, _ := chain(t, 3)
		entries, head := c.mutate(es)
		if r := run(entries, head); r.OK || r.Line() != c.line {
			t.Errorf("%s: %s", c.name, r.Line())
		}
	}
}
