package sim

import (
	"encoding/json"
	"strings"
	"testing"
)

func sampleReport() Report {
	return Report{
		Command: "cost", ConfigHash: strings.Repeat("a", 64), ConfigVersion: "dev-aaaaaaaaaaaa", Seed: 7,
		Overrides: []string{"param:X-V1/b=2", "param:X-V1/a=1"}, GeneratedAt: "2026-11-28T00:00:00Z",
		Sections: []Section{{Title: "t", Columns: []string{"node", "v"}, Rows: [][]string{{"1", "2"}}}},
		Review:   []string{"格子 x 触及阻塞线"},
	}
}

// The header lists hash, seed and every override (sorted); the generated-at
// line is the only line that may differ between two runs (P0-D11 测试先行).
func TestMarkdownHeaderAndDeterminism(t *testing.T) {
	r := sampleReport()
	md := r.Markdown()
	for _, want := range []string{r.ConfigHash, "种子：7", "param:X-V1/a=1", "param:X-V1/b=2", "| node | v |", "| 1 | 2 |", "交主持人裁决", "格子 x 触及阻塞线"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	if strings.Index(md, "a=1") > strings.Index(md, "b=2") {
		t.Error("overrides not sorted")
	}
	r2 := sampleReport()
	r2.GeneratedAt = "2027-01-01T00:00:00Z"
	if StripGenerated(md) != StripGenerated(r2.Markdown()) {
		t.Error("reports differ beyond the generated-at line")
	}
	if StripGenerated(md) == md {
		t.Error("StripGenerated removed nothing")
	}
}

func TestJSONRoundTrip(t *testing.T) {
	b, err := sampleReport().JSON()
	if err != nil {
		t.Fatal(err)
	}
	var back Report
	if err := json.Unmarshal(b, &back); err != nil || back.Command != "cost" || len(back.Sections) != 1 || back.Seed != 7 {
		t.Fatalf("round trip %+v %v", back, err)
	}
}
