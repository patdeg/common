// Package hashchain builds and verifies append-only, SHA-256 linked event
// chains whose records are hashed in a canonical JSON form.
//
// The canonical form is the one Python produces with
//
//	json.dumps(obj, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode("utf-8")
//
// so a chain written by a Python service can be verified by a Go service
// and the other way round. Floats are refused: their text form differs
// between languages, and an audit record has no need for them.
package hashchain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"unicode/utf8"
)

// ErrFloat is returned for a non-integer number.
var ErrFloat = errors.New("hashchain: floats are not allowed")

// Canonical returns the canonical JSON bytes of v. Accepted values: nil,
// bool, string, int, int32, int64, uint32, uint64, json.Number (integer
// text only), *big.Int, map[string]any, []any, map[string]string and
// []string. Values decoded with a json.Decoder that has UseNumber set
// are accepted as they are.
func Canonical(v any) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeValue(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// DecodeJSON decodes JSON text into the generic values Canonical accepts
// (numbers stay json.Number). Duplicate object keys keep the last value,
// as Python's json.loads does.
func DecodeJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("hashchain: trailing data after JSON value")
	}
	return v, nil
}

func writeValue(buf *bytes.Buffer, v any) error {
	switch x := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if x {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case string:
		writeString(buf, x)
	case int:
		fmt.Fprintf(buf, "%d", x)
	case int32:
		fmt.Fprintf(buf, "%d", x)
	case int64:
		fmt.Fprintf(buf, "%d", x)
	case uint32:
		fmt.Fprintf(buf, "%d", x)
	case uint64:
		fmt.Fprintf(buf, "%d", x)
	case *big.Int:
		buf.WriteString(x.String())
	case json.Number:
		s := string(x)
		if strings.ContainsAny(s, ".eE") {
			return ErrFloat
		}
		n, ok := new(big.Int).SetString(s, 10)
		if !ok {
			return fmt.Errorf("hashchain: bad number %q", s)
		}
		buf.WriteString(n.String()) // Python prints int(-0) as 0
	case float32, float64:
		return ErrFloat
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		// Byte order of UTF-8 is code point order, which is Python's str order.
		sort.Strings(keys)
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeString(buf, k)
			buf.WriteByte(':')
			if err := writeValue(buf, x[k]); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	case map[string]string:
		m := make(map[string]any, len(x))
		for k, s := range x {
			m[k] = s
		}
		return writeValue(buf, m)
	case []any:
		buf.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeValue(buf, e); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case []string:
		a := make([]any, len(x))
		for i, s := range x {
			a[i] = s
		}
		return writeValue(buf, a)
	default:
		return fmt.Errorf("hashchain: value of type %T is not allowed", v)
	}
	return nil
}

// writeString escapes like Python's json encoder with ensure_ascii=False:
// only '"', '\\' and the C0 controls are escaped; everything else,
// including U+007F, U+2028 and '<', is written as UTF-8.
func writeString(buf *bytes.Buffer, s string) {
	const hexdigits = "0123456789abcdef"
	buf.WriteByte('"')
	for i := 0; i < len(s); {
		c := s[i]
		if c >= utf8.RuneSelf {
			r, size := utf8.DecodeRuneInString(s[i:])
			if r == utf8.RuneError && size == 1 {
				buf.WriteString("�") // invalid UTF-8 cannot come from a Python str
			} else {
				buf.WriteString(s[i : i+size])
			}
			i += size
			continue
		}
		switch c {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		case '\b':
			buf.WriteString(`\b`)
		case '\f':
			buf.WriteString(`\f`)
		default:
			if c < 0x20 {
				buf.WriteString(`\u00`)
				buf.WriteByte(hexdigits[c>>4])
				buf.WriteByte(hexdigits[c&0xf])
			} else {
				buf.WriteByte(c)
			}
		}
		i++
	}
	buf.WriteByte('"')
}
