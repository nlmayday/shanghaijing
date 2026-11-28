package yamlx

import (
	"strings"
	"testing"
)

func TestParseValues(t *testing.T) {
	v, err := Parse([]byte(`
table: realm_nodes
rows:
  - id: n1
    node_id: 1
    range_m: 12.50
    big: -42
    flag: true
    gone: null
    when: "2026-11-27T00:00:00Z"
    text: |
      two
      lines
`))
	if err != nil {
		t.Fatal(err)
	}
	doc := v.(map[string]any)
	row := doc["rows"].([]any)[0].(map[string]any)
	checks := map[string]any{"id": "n1", "node_id": int64(1), "range_m": Decimal("12.5"), "big": int64(-42), "flag": true, "gone": nil, "when": "2026-11-27T00:00:00Z", "text": "two\nlines\n"}
	for k, want := range checks {
		if row[k] != want {
			t.Errorf("%s = %#v (%T), want %#v", k, row[k], row[k], want)
		}
	}
}

func TestDecimalNormalization(t *testing.T) {
	cases := map[string]Decimal{"3.0": "3", "12.50": "12.5", "0.25": "0.25", "-1.500": "-1.5", "10.0": "10"}
	for in, want := range cases {
		v, err := Parse([]byte("x: " + in + "\n"))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		got := v.(map[string]any)["x"]
		if got != want {
			t.Errorf("%s -> %#v, want %#v", in, got, want)
		}
	}
}

func TestRejected(t *testing.T) {
	cases := map[string]string{
		"anchor":         "a: &x 1\nb: 2\n",
		"alias":          "a: &x 1\nb: *x\n",
		"merge key":      "base: &b {x: 1}\nother:\n  <<: *b\n",
		"tag":            "a: !!str 1\n",
		"duplicate key":  "a: 1\na: 2\n",
		"two documents":  "a: 1\n---\nb: 2\n",
		"hex integer":    "a: 0x1f\n",
		"infinity":       "a: .inf\n",
		"non-string key": "1: a\n",
		"bom":            "\ufeffa: 1\n",
	}
	for name, src := range cases {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("%s: accepted %q", name, src)
		}
	}
}

func TestErrorHasLine(t *testing.T) {
	_, err := Parse([]byte("a: 1\nb:\n  c: &x 2\n"))
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("error %v does not name line 3", err)
	}
}

func TestEmptyDocument(t *testing.T) {
	v, err := Parse([]byte("# only a comment\n"))
	if err != nil || v != nil {
		t.Fatalf("Parse(comment only) = %v, %v", v, err)
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte("table: x\nrows:\n  - id: a\n    v: 1.5\n"))
	f.Add([]byte("a: &x [1, 2]\nb: *x\n"))
	f.Add([]byte("{a: [b, {c: d}]}"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Parse(data) // must not panic
	})
}
