package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fullInput() reportInput {
	return reportInput{
		Hardware: "开发机：16 核 / 64 GB（Docker）",
		Run: runOutput{StartedAt: "2026-12-01T05:00:00Z", DurationS: 600, Bots: 100, Behavior: "hunt", MoveMode: "path",
			ServerBuild: "373bd34ffcca", ConfigHash: "89d704ff", Total: summary{
				Latency: map[string]quantiles{
					classMove:   {Count: 5000, P50Ms: 12, P95Ms: 30, P99Ms: 70, MaxMs: 200},
					classSkill:  {Count: 4000, P50Ms: 40, P95Ms: 80, P99Ms: 140, MaxMs: 300},
					"tick_late": {Count: 90000, P50Ms: 1, P95Ms: 4, P99Ms: 9, MaxMs: 30},
				},
				Counters: map[string]int64{"died": 3}, TickRatePPM: -5800}},
		Server: &serverMetrics{Players: 100, Monsters: 60, Ticks: 12000, Overruns: 0, ErrorLogs: 0,
			Loop: quantiles{Count: 12000, P50Ms: 3, P95Ms: 7, P99Ms: 11, MaxMs: 18}},
	}
}

// The report carries every field the task names: hardware, build, config
// hash, players, monsters, duration, loop time and intent acceptance
// P50/P95/P99 (P1-D13 测试先行 1), and the two P1-G04 verdicts.
func TestReportFields(t *testing.T) {
	r, err := buildReport(fullInput())
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	r.markdown(&b)
	md := b.String()
	for _, want := range []string{
		"开发机：16 核 / 64 GB（Docker）", "373bd34ffcca", "89d704ff", "| 人数 | 100 |", "| 怪物数 | 60 |", "| 持续时间 | 600 秒 |",
		"| 循环耗时 | 3.0 | 7.0 | 11.0 |", "| 移动意图受理 | 12.0 | 30.0 | 70.0 |", "| 技能意图受理 | 40.0 | 80.0 | 140.0 |",
		"单次循环 P99 ≤ 15 毫秒", "达标", "意图受理 P95 ≤ 250 毫秒",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("report lacks %q\n%s", want, md)
		}
	}
}

// A missing required field fails the tool and names the field.
func TestReportMissingField(t *testing.T) {
	cases := map[string]func(*reportInput){
		"硬件":     func(in *reportInput) { in.Hardware = "" },
		"构建版本":   func(in *reportInput) { in.Run.ServerBuild = "" },
		"配置哈希":   func(in *reportInput) { in.Run.ConfigHash = "" },
		"人数":     func(in *reportInput) { in.Run.Bots = 0 },
		"怪物数":    func(in *reportInput) { in.Server.Monsters = 0 },
		"持续时间":   func(in *reportInput) { in.Run.DurationS = 0 },
		"循环耗时":   func(in *reportInput) { in.Server = nil },
		"移动意图受理": func(in *reportInput) { delete(in.Run.Total.Latency, classMove) },
		"技能意图受理": func(in *reportInput) { delete(in.Run.Total.Latency, classSkill) },
	}
	for field, drop := range cases {
		in := fullInput()
		drop(&in)
		_, err := buildReport(in)
		if err == nil || !strings.Contains(err.Error(), field) {
			t.Errorf("without %s: err = %v", field, err)
		}
	}
}

// Over the thresholds, the G04 verdicts say so: no rounding up.
func TestReportVerdicts(t *testing.T) {
	in := fullInput()
	in.Server.Loop.P99Ms = 16
	in.Run.Total.Latency[classSkill] = quantiles{Count: 10, P50Ms: 100, P95Ms: 251, P99Ms: 300}
	in.Server.ErrorLogs = 2
	r, err := buildReport(in)
	if err != nil {
		t.Fatal(err)
	}
	if r.G04Loop || r.G04Accept {
		t.Fatalf("verdicts loop %v accept %v, want both failing", r.G04Loop, r.G04Accept)
	}
}

// The threshold review reads go test -bench output (count 6, several
// packages), takes the median per benchmark and sets it beside the task's
// engineering initial value (ISS-046).
func TestThresholdReview(t *testing.T) {
	bench := `goos: darwin
goarch: arm64
pkg: github.com/nlmayday/shanghaijing/server/internal/world/move
cpu: Apple M4 Pro
BenchmarkMoveValidate-12    	 2000000	       600.0 ns/op	       0 B/op	       0 allocs/op
BenchmarkMoveValidate-12    	 2000000	       500.0 ns/op	       0 B/op	       0 allocs/op
BenchmarkMoveValidate-12    	 2000000	       700.0 ns/op	       0 B/op	       0 allocs/op
pkg: github.com/nlmayday/shanghaijing/server/internal/world/sync
BenchmarkSync200-12    	     300	   4800000 ns/op	  400000 B/op	    1603 allocs/op
BenchmarkSync200-12    	     300	   4600000 ns/op	  400000 B/op	    1603 allocs/op
BenchmarkSync200-12    	     300	   4700000 ns/op	  400000 B/op	    1603 allocs/op
pkg: github.com/nlmayday/shanghaijing/server/internal/rules/combat
BenchmarkResolveHit-12    	 4000000	       270.0 ns/op
`
	file := filepath.Join(t.TempDir(), "bench.txt")
	if err := os.WriteFile(file, []byte(bench), 0o600); err != nil {
		t.Fatal(err)
	}
	rows, err := thresholdReview(file)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]reviewRow{}
	for _, r := range rows {
		got[r.Name] = r
	}
	mv := got["world/move.BenchmarkMoveValidate"]
	if mv.MeasuredNs != 600 || mv.LimitNs != 2000 || mv.Verdict != "达标" {
		t.Errorf("MoveValidate row = %+v", mv)
	}
	sy := got["world/sync.BenchmarkSync200"]
	if sy.MeasuredNs != 4700000 || sy.LimitNs != 5000000 || !strings.Contains(sy.Verdict, "余量小") {
		t.Errorf("Sync200 row = %+v", sy)
	}
	if r, ok := got["world/zone.BenchmarkZoneTickEmpty"]; !ok || r.Verdict != "未实测" {
		t.Errorf("a listed benchmark missing from the run should be 未实测: %+v", r)
	}
	if _, ok := got["rules/combat.BenchmarkResolveHit"]; ok {
		t.Error("benchmarks without a P1 threshold are not reviewed")
	}
}
