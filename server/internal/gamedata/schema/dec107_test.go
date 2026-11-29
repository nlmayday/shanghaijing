package schema

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// DEC-2026-107①④: suffixes _per_s, _hz, _bytes (and the speed suffix
// _mm_per_s of skills.projectile_speed_mm_per_s); ratios use _bps; the P1-S02
// parameter-set keys move to the new types; projectile skills must give
// their speed.

func TestDEC107SuffixLint(t *testing.T) {
	ref := func(def string) map[string]any {
		return map[string]any{"$ref": "../_common/types.schema.yaml#/$defs/" + def}
	}
	cases := []struct {
		field, def string
		ok         bool
	}{
		{"rate_per_s", "per_s", true},
		{"rate_per_s", "s", false},
		{"tick_hz", "hz", true},
		{"tick_hz", "count", false},
		{"ws_max_frame_bytes", "bytes", true},
		{"ws_max_frame_bytes", "count", false},
		{"projectile_speed_mm_per_s", "mm_s", true},
		{"projectile_speed_mm_per_s", "per_s", false},
	}
	for _, c := range cases {
		got := lintSchema(map[string]any{"properties": map[string]any{c.field: ref(c.def)}})
		if (len(got) == 0) != c.ok {
			t.Errorf("%s with %s: ok=%v, want %v (%v)", c.field, c.def, len(got) == 0, c.ok, got)
		}
	}
}

func TestDEC107SuffixType(t *testing.T) {
	for name, want := range map[string]string{
		"ws_max_msgs_per_s": "_per_s", "tick_hz": "_hz", "ws_max_frame_bytes": "_bytes",
		"projectile_speed_mm_per_s": "_mm_per_s", "spectate_delay_s": "_s",
	} {
		if got := SuffixType(name); got != want {
			t.Errorf("SuffixType(%s) = %q, want %q", name, got, want)
		}
	}
}

func TestDEC107ParamSetKeys(t *testing.T) {
	reg := repoRegistry(t)
	net, _ := reg.ParamSet("WORLD-NET-V1")
	if net == nil {
		t.Fatal("WORLD-NET-V1 has no schema")
	}
	keys := strings.Join(net.Keys, " ")
	if !strings.Contains(keys, "net.reconnect_jitter_bps") || strings.Contains(keys, "net.reconnect_jitter_ratio") {
		t.Errorf("WORLD-NET-V1 keys %v: want net.reconnect_jitter_bps instead of net.reconnect_jitter_ratio", net.Keys)
	}
	cases := []struct{ domain, id, key, good, bad string }{
		{"world", "WORLD-NET-V1", "net.ws_max_msgs_per_s", "_per_s", "_s"},
		{"world", "WORLD-NET-V1", "net.ws_max_frame_bytes", "_bytes", "_count"},
		{"world", "WORLD-NET-V1", "net.reconnect_jitter_bps", "_bps", "_ratio_fp"},
		{"world", "WORLD-RUNTIME-V1", "world_runtime.tick_hz", "_hz", "_count"},
	}
	for _, c := range cases {
		file, doc := paramExample(t, c.domain, c.id)
		entry, _ := paramsOf(doc)[c.key].(map[string]any)
		if entry == nil || entry["type"] != c.good {
			t.Errorf("%s example: %s = %v, want type %s", c.id, c.key, entry, c.good)
			continue
		}
		if is := reg.ValidateParamSet(file, doc); len(is) != 0 {
			t.Errorf("%s example rejected:\n%s", c.id, issuesText(is))
		}
		broken := cloneDoc(doc)
		paramsOf(broken)[c.key].(map[string]any)["type"] = c.bad
		if is := reg.ValidateParamSet(file, broken); len(is) == 0 {
			t.Errorf("%s: %s with type %s accepted", c.id, c.key, c.bad)
		}
	}
}

func TestDEC107CommonParamTypes(t *testing.T) {
	reg := repoRegistry(t)
	file, doc := paramExample(t, "world", "WORLD-NET-V1")
	for _, typ := range []string{"_per_s", "_hz", "_bytes"} {
		d := cloneDoc(doc)
		paramsOf(d)["extra.key"] = map[string]any{"type": typ, "value": int64(1)}
		if is := reg.ValidateDocument(ParamSetDocument, file, d); len(is) != 0 {
			t.Errorf("common param_set schema rejects type %s:\n%s", typ, issuesText(is))
		}
	}
}

func TestDEC107RateBucketUsesPerS(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(repoSchemaDir, "govern", "anti_cheat_rules.schema.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "rate_per_s: {$ref: ../_common/types.schema.yaml#/$defs/per_s") {
		t.Error("anti_cheat_rules.rate_buckets[].rate_per_s must use the per_s type")
	}
}

func TestDEC107ProjectileSpeed(t *testing.T) {
	tb, ok := repoRegistry(t).Table("skill/skills")
	if !ok {
		t.Fatal("no skill/skills")
	}
	if !tb.HasColumn("projectile_speed_mm_per_s") {
		t.Fatal("skill/skills has no projectile_speed_mm_per_s")
	}
	cases := []struct {
		collision string
		speed     any
		ok        bool
	}{
		{"PROJECTILE", int64(12000), true},
		{"PROJECTILE", nil, false},
		{"NONE", nil, true},
		{"NONE", int64(12000), false},
		{"STOP_AT_WALL", nil, true},
	}
	for _, c := range cases {
		row := map[string]any{"collision": c.collision}
		if c.speed != nil {
			row["projectile_speed_mm_per_s"] = c.speed
		}
		got := tb.WhenViolations(row)
		if (len(got) == 0) != c.ok {
			t.Errorf("collision %s, speed %v: violations %v, want ok=%v", c.collision, c.speed, got, c.ok)
		}
	}
}
