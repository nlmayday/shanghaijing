package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo"
)

const stone = "spirit_stone"

// ISS-396①: natural output is only what a wild kill produced (the
// producing ledger row is a kill settlement); every source class has its
// own row with the reason it is grouped so; STARTER is a system grant; AUTO
// counts as natural only with a kill root; no "其他" bucket; an unknown class
// is a discrepancy.
func TestSourcesCountedApart(t *testing.T) {
	s := SummarizeSources([]ItemOutput{
		{Source: "NATURAL", Kind: "STACK", KillRoot: true, Events: 3, Pieces: 10},
		{Source: "NATURAL", Kind: "STACK", KillRoot: true, TestAccount: true, Events: 1, Pieces: 4},
		{Source: "NATURAL", Kind: "EQUIPMENT", Events: 1, Pieces: 3},
		{Source: "AUTO", Kind: "STACK", KillRoot: true, Events: 1, Pieces: 2},
		{Source: "AUTO", Kind: "STACK", Events: 1, Pieces: 1},
		{Source: "QUEST", Kind: "EQUIPMENT", Events: 1, Pieces: 1},
		{Source: "STORE", Kind: "STACK", Events: 2, Pieces: 6},
		{Source: "GM", Kind: "STACK", Events: 1, Pieces: 99},
		{Source: "TEST", Kind: "EQUIPMENT", TestAccount: true, Events: 1, Pieces: 1},
		{Source: "STARTER", Kind: "EQUIPMENT", Events: 5, Pieces: 5},
		{Source: "WEIRD", Kind: "STACK", Events: 1, Pieces: 7},
	})
	if s.NaturalPieces != 12 {
		t.Errorf("natural output %d, want 12 (kill-rooted NATURAL and AUTO of non-test accounts)", s.NaturalPieces)
	}
	if s.NaturalTestAccountPieces != 4 {
		t.Errorf("natural pieces of test accounts %d, want 4", s.NaturalTestAccountPieces)
	}
	want := map[string]int64{GroupNatural: 16, GroupNaturalNonKill: 3, GroupAutoNonKill: 1, GroupQuest: 1, GroupStore: 6,
		GroupTest: 100, GroupSystemGrant: 5, GroupUnclassified: 7}
	got := map[string]int64{}
	for _, r := range s.Rows {
		got[r.Group] += r.Pieces
		if r.Reason == "" {
			t.Errorf("row %+v has no reason", r)
		}
		if r.Group == "其他" {
			t.Errorf("row %+v is in a catch-all bucket", r)
		}
	}
	for g, n := range want {
		if got[g] != n {
			t.Errorf("group %s: %d pieces, want %d (rows %+v)", g, got[g], n, s.Rows)
		}
	}
	fs := SourceFindings(s, SummarizeCurrency([]WalletFlow{
		{Currency: stone, BusinessType: "X", Source: "ODD", Direction: "CREDIT", Count: 1, Amount: 5},
	}))
	if got := subjects(fs, CatUnclassifiedSource); !slices.Equal(got, []string{"item source WEIRD", "wallet source ODD"}) {
		t.Errorf("unclassified findings %v, want WEIRD and ODD", got)
	}
}

// Stone created and recovered are summed by business type; the proceeds of
// a sale to an NPC (VENDOR_SALE) are no new stone, GM/TEST grants are test,
// reversals net against their own class.
func TestCurrencyByBusinessType(t *testing.T) {
	s := SummarizeCurrency([]WalletFlow{
		{Currency: stone, BusinessType: "KILL_SETTLEMENT", Source: "NATURAL", Direction: "CREDIT", Count: 3, Amount: 100},
		{Currency: stone, BusinessType: "QUEST_REWARD", Source: "QUEST", Direction: "CREDIT", Count: 1, Amount: 50},
		{Currency: stone, BusinessType: "SHOP_SELL", Source: "VENDOR_SALE", Origin: "NATURAL", Direction: "CREDIT", Count: 1, Amount: 30},
		{Currency: stone, BusinessType: "SHOP_BUY", Source: "SINK", SinkSubclass: "NPC_SHOP", Direction: "DEBIT", Count: 2, Amount: 20},
		{Currency: stone, BusinessType: "REVERSAL", Source: "SINK", SinkSubclass: "NPC_SHOP", Direction: "CREDIT", Reversal: true, Count: 1, Amount: 5},
		{Currency: stone, BusinessType: "SHOP_BUYBACK", Source: "VENDOR_SALE", Origin: "NATURAL", Direction: "DEBIT", Reversal: true, Count: 1, Amount: 10},
		{Currency: stone, BusinessType: "GM_GRANT", Source: "GM", Direction: "CREDIT", Count: 1, Amount: 1000},
		{Currency: stone, BusinessType: "KILL_SETTLEMENT", Source: "NATURAL", Direction: "CREDIT", TestAccount: true, Count: 1, Amount: 7},
	})
	tot := s.Totals[stone]
	for k, want := range map[FlowKind]int64{KindNew: 150, KindRecycle: 15, KindVendorSale: 20, KindTest: 1000} {
		if tot[k] != want {
			t.Errorf("%s total %d, want %d (totals %+v)", k, tot[k], want, tot)
		}
	}
	if s.TestAccountTotals[stone][KindNew] != 7 {
		t.Errorf("test-account new %d, want 7", s.TestAccountTotals[stone][KindNew])
	}
	var kill, sell bool
	for _, r := range s.Rows {
		if r.BusinessType == "KILL_SETTLEMENT" && r.Kind == KindNew && r.Net == 100 {
			kill = true
		}
		if r.BusinessType == "SHOP_SELL" && r.Kind == KindNew {
			t.Errorf("NPC sale proceeds counted as new: %+v", r)
		}
		if r.BusinessType == "SHOP_SELL" && r.Kind == KindVendorSale && r.Net == 30 {
			sell = true
		}
	}
	if !kill || !sell {
		t.Errorf("rows by business type missing kill=%v sell=%v: %+v", kill, sell, s.Rows)
	}
}

// The report carries the build, the configuration hash and the time range.
func TestReportHeader(t *testing.T) {
	since := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	r := Report{
		Header: Header{
			Build:         buildinfo.Info{Commit: "abc123def456", BuiltAt: "2026-12-30T00:00:00Z", ConfigHash: strings.Repeat("e", 64)},
			ConfigVersion: "cfg-v9", ConfigHash: strings.Repeat("c", 64),
			Window: Window{Since: since, Until: asOf}, AsOf: asOf, Grace: grace,
			Database: "postgres://shj:xxxxx@db/shj", ReadOnly: "on", GeneratedAt: asOf,
			DBHashes: []HashCount{{Hash: strings.Repeat("d", 64), Rows: 3}},
			Scope:    ScopeOf(cleanState()),
		},
		Findings:    []Finding{{Category: CatNegative, Subject: "wallet 801", Detail: "balance -10"}},
		SampleLimit: 10,
	}
	var b bytes.Buffer
	WriteReport(&b, r)
	out := b.String()
	for _, want := range []string{"abc123def456", strings.Repeat("c", 64), strings.Repeat("e", 64),
		"2026-12-29T12:00:00Z", "2026-12-30T12:00:00Z", "cfg-v9", "transaction_read_only=on", strings.Repeat("d", 64),
		CatNegative.Label(), "wallet 801", "实例 9（未终态 6）",
		"reconcile.expiry_grace_ms", "兽魂红线"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "xxxxx") == false {
		t.Errorf("database line must be the redacted URL:\n%s", out)
	}
}
