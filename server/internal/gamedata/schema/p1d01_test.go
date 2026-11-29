package schema

import "testing"

// P1-D01: command-class token buckets (05_technology/01§8.2, ISS-136).
func TestP1D01RateBucketClasses(t *testing.T) {
	tb, ok := repoRegistry(t).Table("govern/anti_cheat_rules")
	if !ok {
		t.Fatal("no govern/anti_cheat_rules")
	}
	file, doc := exampleFor(t, "govern/anti_cheat_rules")
	envelope := doc.(map[string]any)
	row := func(d map[string]any) map[string]any { return d["rows"].([]any)[0].(map[string]any) }

	partial := cloneDoc(envelope)
	row(partial)["rate_buckets"] = []any{
		map[string]any{"command_class": "MOVE", "rate_per_s": int64(20), "burst": int64(30), "action": "DROP"},
		map[string]any{"command_class": "CAST", "rate_per_s": int64(10), "burst": int64(15), "action": "REJECT"},
	}
	if is := tb.ValidateDoc(file, partial); len(is) != 0 {
		t.Errorf("only the classes P1 uses must pass:\n%s", issuesText(is))
	}

	bad := cloneDoc(envelope)
	row(bad)["rate_buckets"] = []any{
		map[string]any{"command_class": "CHAT", "rate_per_s": int64(1), "burst": int64(1), "action": "REJECT"},
	}
	if is := tb.ValidateDoc(file, bad); len(is) == 0 {
		t.Error("undefined command class CHAT accepted")
	}
}
