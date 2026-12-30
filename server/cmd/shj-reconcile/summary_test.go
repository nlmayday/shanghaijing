package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo"
)

const stone = "spirit_stone"

// Sources are counted apart: natural, quest, store and test; test sources
// (GM, TEST) and pieces held by test accounts never enter natural output.
func TestSourcesCountedApart(t *testing.T) {
	s := SummarizeSources([]ItemOutput{
		{Source: "NATURAL", Kind: "STACK", Events: 3, Pieces: 10},
		{Source: "NATURAL", Kind: "STACK", TestAccount: true, Events: 1, Pieces: 4},
		{Source: "QUEST", Kind: "EQUIPMENT", Events: 1, Pieces: 1},
		{Source: "STORE", Kind: "STACK", Events: 2, Pieces: 6},
		{Source: "GM", Kind: "STACK", Events: 1, Pieces: 99},
		{Source: "TEST", Kind: "EQUIPMENT", TestAccount: true, Events: 1, Pieces: 1},
		{Source: "AUTO", Kind: "STACK", Events: 1, Pieces: 2},
	})
	if s.NaturalPieces != 10 {
		t.Errorf("natural output %d, want 10 (no GM/TEST, no test accounts, no AUTO)", s.NaturalPieces)
	}
	if s.NaturalTestAccountPieces != 4 {
		t.Errorf("natural pieces of test accounts %d, want 4", s.NaturalTestAccountPieces)
	}
	want := map[string]int64{GroupNatural: 14, GroupQuest: 1, GroupStore: 6, GroupTest: 100, GroupOther: 2}
	got := map[string]int64{}
	for _, r := range s.Rows {
		got[r.Group] += r.Pieces
	}
	for g, n := range want {
		if got[g] != n {
			t.Errorf("group %s: %d pieces, want %d (rows %+v)", g, got[g], n, s.Rows)
		}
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
		CatNegative.Label(), "wallet 801", "实例 7（未终态 5）"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "xxxxx") == false {
		t.Errorf("database line must be the redacted URL:\n%s", out)
	}
}
