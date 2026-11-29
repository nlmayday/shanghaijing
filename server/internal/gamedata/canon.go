package gamedata

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
)

// canonicalJSON serializes a parsed configuration value per data/README.md
// §7: keys sorted by UTF-8 bytes, no whitespace, only `"`, `\` and
// U+0000–U+001F escaped (as lowercase \u00xx), integers and normalized
// decimals as written.
func canonicalJSON(v any) []byte {
	var b strings.Builder
	writeCanon(&b, v)
	return []byte(b.String())
}

func writeCanon(b *strings.Builder, v any) {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if x {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case int64:
		fmt.Fprintf(b, "%d", x)
	case yamlx.Decimal:
		b.WriteString(string(x))
	case string:
		writeCanonString(b, x)
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			writeCanon(b, e)
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys) // Go string order is byte order
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			writeCanonString(b, k)
			b.WriteByte(':')
			writeCanon(b, x[k])
		}
		b.WriteByte('}')
	default:
		panic(fmt.Sprintf("gamedata: canonicalJSON: unexpected %T", v))
	}
}

func writeCanonString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20:
			fmt.Fprintf(b, "\\u%04x", c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
}

// CanonicalJSON serializes a parsed YAML or JSON tree (yamlx values) per
// data/README.md §7 step 1. Map sources and bake products reuse it
// (data/maps/README.md §4).
func CanonicalJSON(v any) []byte { return canonicalJSON(v) }

// TreeHash is the SHA-256 of a tree's canonical JSON, lowercase hex
// (data/README.md §7 step 2).
func TreeHash(v any) string { return sha256Hex(canonicalJSON(v)) }

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// hashLines hashes "<path>\t<hash>\n" lines sorted by path (data/README.md §7
// steps 3 and 4).
func hashLines(files map[string]string) string {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b strings.Builder
	for _, p := range paths {
		b.WriteString(p)
		b.WriteByte('\t')
		b.WriteString(files[p])
		b.WriteByte('\n')
	}
	return sha256Hex([]byte(b.String()))
}
