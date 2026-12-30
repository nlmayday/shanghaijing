package main

import (
	"bytes"
	"strings"
	"testing"
)

// Unit tests of the P2 load report (make load-p2, P2-D11): abnormal exits,
// error code distribution, asset command latency quantiles, stalls.

func p2Run() runOutput {
	return runOutput{StartedAt: "2026-12-31T00:00:00Z", DurationS: 7200, Bots: 100, Behavior: "loot", ServerBuild: "abc",
		ConfigHash: "cfg", Abnormal: 2,
		Total: summary{Errors: 4, Latency: map[string]quantiles{
			classAsset:             {Count: 50, P50Ms: 30, P95Ms: 80, P99Ms: 120, MaxMs: 300},
			classAsset + ".pickup": {Count: 40, P50Ms: 25, P95Ms: 70, P99Ms: 100, MaxMs: 200},
		}, Counters: map[string]int64{"stall": 3, "error.asset_unanswered": 4, "asset_code.LOOT_ALREADY_PICKED": 7,
			"refused.SKILL_ON_COOLDOWN": 9, "asset.pickup.SUCCESS": 33, "cast.started": 1000}},
		PerBot: []botResult{{Account: "bot_x_1", Exit: "重连失败：boom"}, {Account: "bot_x_2", Exit: "断开"}, {Account: "bot_x_3"}}}
}

func TestRenderP2Report(t *testing.T) {
	r := buildP2Report(p2Run())
	if r.Abnormal != 2 || r.Stalls != 3 || r.AssetLatency[classAsset].P99Ms != 120 {
		t.Fatalf("report %+v", r)
	}
	if r.ErrorCodes["asset_unanswered"] != 4 || r.ErrorCodes["LOOT_ALREADY_PICKED"] != 7 || r.ErrorCodes["SKILL_ON_COOLDOWN"] != 9 {
		t.Fatalf("codes %v", r.ErrorCodes)
	}
	if _, ok := r.ErrorCodes["cast.started"]; ok {
		t.Fatal("a plain counter listed as an error code")
	}
	md := renderP2Report(r)
	for _, want := range []string{"异常退出：2", "卡死：3", "| asset | 50 | 30 | 80 | 120 | 300 |", "| asset.pickup |",
		"LOOT_ALREADY_PICKED", "bot_x_1", "重连失败：boom", "abc"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
}

func TestRunAcceptsLootBehavior(t *testing.T) {
	var errOut bytes.Buffer
	f, err := parseRun([]string{"-base", "http://127.0.0.1:1", "-behavior", "loot", "-stall", "45s"}, &errOut, func(string) string { return "" })
	if err != nil {
		t.Fatalf("loot refused: %v", err)
	}
	if f.stallAfter.Seconds() != 45 {
		t.Fatalf("stall window %v", f.stallAfter)
	}
}

func TestRunPaceFlag(t *testing.T) {
	var errOut bytes.Buffer
	get := func(string) string { return "" }
	if f, err := parseRun([]string{"-base", "http://127.0.0.1:1", "-behavior", "loot", "-pace", "standard"}, &errOut, get); err != nil || f.pace != paceStandard {
		t.Fatalf("pace standard: %v %v", f.pace, err)
	}
	if _, err := parseRun([]string{"-base", "http://127.0.0.1:1", "-pace", "standard"}, &errOut, get); err == nil {
		t.Fatal("standard pace accepted outside loot")
	}
	if _, err := parseRun([]string{"-base", "http://127.0.0.1:1", "-behavior", "loot", "-pace", "slow"}, &errOut, get); err == nil {
		t.Fatal("unknown pace accepted")
	}
}
