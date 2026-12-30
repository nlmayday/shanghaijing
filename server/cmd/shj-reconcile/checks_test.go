package main

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// P2-D12 tests first: a clean fixture reports nothing; each of the eight
// hand-made faults of the task is found, and only under its own category.

var asOf = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

const grace = 10 * time.Minute

// cleanState is a consistent store: a bag stack, a ground drop, a buyback,
// a pending claim, a consumed stack, a split child and one wallet, plus
// closed drops and buybacks long past their expiry (closed is fine).
func cleanState() State {
	return State{
		AsOf:  asOf,
		Grace: grace,
		Items: []Item{
			{ID: 1, Kind: "STACK", Template: "mat_a", Source: "NATURAL", Location: "BAG", ContainerID: 101,
				OwnerChar: 11, Amount: 5, RootEvent: "kill:1", Events: 2, Genesis: true, LedgerNet: 5},
			{ID: 2, Kind: "EQUIPMENT", Template: "eq_a", Source: "NATURAL", Location: "GROUND", RefID: 501,
				Amount: 1, RootEvent: "kill:2", Events: 1, Genesis: true, LedgerNet: 1},
			{ID: 3, Kind: "EQUIPMENT", Template: "eq_b", Source: "STORE", Location: "NPC_BUYBACK_ESCROW", RefID: 601,
				OwnerChar: 11, Amount: 1, RootEvent: "buy:1", Events: 3, Genesis: true, LedgerNet: 1},
			{ID: 4, Kind: "STACK", Template: "mat_b", Source: "QUEST", Location: "PENDING_CLAIM", RefID: 701,
				OwnerChar: 11, Amount: 2, RootEvent: "quest:1", Events: 1, Genesis: true, LedgerNet: 2},
			{ID: 5, Kind: "STACK", Template: "mat_a", Source: "NATURAL", Location: "CONSUMED",
				OwnerChar: 11, Amount: 3, RootEvent: "kill:3", Events: 2, Genesis: true, LedgerNet: 0},
			{ID: 6, Kind: "STACK", Template: "mat_a", Source: "NATURAL", Location: "CHAR_WAREHOUSE", ContainerID: 102,
				OwnerChar: 11, Amount: 2, RootEvent: "split:1", Events: 1, Genesis: true, LedgerNet: 2},
			{ID: 7, Kind: "EQUIPMENT", Template: "eq_c", Source: "NATURAL", Location: "DESTROYED",
				Amount: 1, RootEvent: "kill:4", Events: 2, Genesis: true, LedgerNet: 0},
			// ISS-407: a test account's marked stack, and its consumed
			// unmarked one (terminal rows are never changed again).
			{ID: 20, Kind: "STACK", Template: "mat_a", Source: "NATURAL", Location: "BAG", ContainerID: 103,
				OwnerChar: 12, OwnerTest: true, TestMarked: true, Amount: 1, RootEvent: "kill:5", Events: 1,
				Genesis: true, LedgerNet: 1},
			{ID: 21, Kind: "STACK", Template: "mat_a", Source: "NATURAL", Location: "CONSUMED",
				OwnerChar: 12, OwnerTest: true, Amount: 1, RootEvent: "kill:6", Events: 2, Genesis: true, LedgerNet: 0},
		},
		Wallets: []Wallet{{ID: 801, Currency: "spirit_stone", Balance: 110, Credits: 130, Debits: 20, Entries: 3}},
		Drops: []Drop{
			{ID: 501, ItemID: 2, State: "PUBLIC", ExpiresAt: asOf.Add(time.Minute)},
			{ID: 502, ItemID: 7, State: "EXPIRED", ExpiresAt: asOf.Add(-48 * time.Hour)},
		},
		Buybacks: []Buyback{
			{ID: 601, ItemID: 3, CharacterID: 11, State: "BUYBACK_AVAILABLE", ExpiresAt: asOf.Add(time.Hour)},
			{ID: 602, ItemID: 7, CharacterID: 11, State: "EXPIRED_SALVAGED", ExpiresAt: asOf.Add(-48 * time.Hour)},
		},
		Claims: []Claim{{ID: 701, CharacterID: 11, State: "AVAILABLE"}},
		// Souls (ISS-396①): a wild-drop shen soul and a GM fan soul are fine.
		DropOnlyQualities: map[string]bool{"xian": true, "shen": true},
		SoulsChecked:      true,
		Souls: []Soul{
			{ID: 901, Quality: "shen", Source: "NATURAL", KillRoot: true},
			{ID: 902, Quality: "fan", Source: "GM"},
		},
	}
}

func categories(fs []Finding) []Category {
	var out []Category
	for _, f := range fs {
		if !slices.Contains(out, f.Category) {
			out = append(out, f.Category)
		}
	}
	slices.Sort(out)
	return out
}

func subjects(fs []Finding, c Category) []string {
	var out []string
	for _, f := range fs {
		if f.Category == c {
			out = append(out, f.Subject)
		}
	}
	return out
}

func TestCleanFixtureHasNoDiscrepancy(t *testing.T) {
	if fs := Check(cleanState()); len(fs) != 0 {
		t.Fatalf("clean fixture: %d findings %+v, want none", len(fs), fs)
	}
}

func TestEachFaultIsFound(t *testing.T) {
	for _, c := range []struct {
		name    string
		cat     Category
		subject string
		mutate  func(*State)
	}{
		{"实例出现在两个位置", CatTwoPlaces, "item 1", func(s *State) {
			// a live ground drop claims the stack that is in the bag
			s.Drops = append(s.Drops, Drop{ID: 503, ItemID: 1, State: "PUBLIC", ExpiresAt: asOf.Add(time.Minute)})
		}},
		{"两条在途引用同一实例", CatTwoPlaces, "item 3", func(s *State) {
			s.Buybacks = append(s.Buybacks, Buyback{ID: 603, ItemID: 3, CharacterID: 11, State: "BUYBACK_AVAILABLE",
				ExpiresAt: asOf.Add(time.Hour)})
		}},
		{"实例没有位置", CatNoPlace, "item 8", func(s *State) {
			s.Items = append(s.Items, Item{ID: 8, Kind: "STACK", Template: "mat_a", Source: "NATURAL",
				Location: "GROUND", RefID: 999, Amount: 1, RootEvent: "kill:9", Events: 1, Genesis: true, LedgerNet: 1})
		}},
		{"实例位置为空", CatNoPlace, "item 9", func(s *State) {
			s.Items = append(s.Items, Item{ID: 9, Kind: "STACK", Template: "mat_a", Source: "NATURAL",
				Amount: 1, RootEvent: "kill:9", Events: 1, Genesis: true, LedgerNet: 1})
		}},
		{"待领取条目已关闭", CatNoPlace, "item 4", func(s *State) { s.Claims[0].State = "CLAIMED" }},
		{"钱包余额不等于分录累计", CatWalletSum, "wallet 801", func(s *State) { s.Wallets[0].Balance = 111 }},
		{"余额为负", CatNegative, "wallet 801", func(s *State) {
			s.Wallets[0] = Wallet{ID: 801, Currency: "spirit_stone", Balance: -10, Debits: 10, MinAfter: -10, Entries: 1}
		}},
		{"实例没有生成根事件", CatNoGenesis, "item 1", func(s *State) { s.Items[0].Genesis = false }},
		{"实例根事件为空", CatNoGenesis, "item 1", func(s *State) { s.Items[0].RootEvent = "" }},
		{"堆叠数量与账本不符", CatStackLedger, "item 1", func(s *State) { s.Items[0].LedgerNet = 4 }},
		{"终态实例账本未归零", CatStackLedger, "item 5", func(s *State) { s.Items[4].LedgerNet = 1 }},
		{"地面掉落已到期未销毁", CatGroundOverdue, "drop 501", func(s *State) {
			s.Drops[0].ExpiresAt = asOf.Add(-grace - time.Minute)
		}},
		{"回购条目已到期未清理", CatBuybackOverdue, "buyback 601", func(s *State) {
			s.Buybacks[0].ExpiresAt = asOf.Add(-grace - time.Minute)
		}},
		{"测试账号名下有未带标记的实例", CatTestUnmarked, "item 1", func(s *State) { s.Items[0].OwnerTest = true }},
		{"测试账号账号仓库里未带标记的实例", CatTestUnmarked, "item 6", func(s *State) {
			s.Items[5].OwnerChar, s.Items[5].OwnerAccount, s.Items[5].OwnerTest = 0, 2, true
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := cleanState()
			c.mutate(&s)
			fs := Check(s)
			if got := categories(fs); !slices.Equal(got, []Category{c.cat}) {
				t.Fatalf("categories %v, want only %s; findings %+v", got, c.cat, fs)
			}
			if got := subjects(fs, c.cat); !slices.Contains(got, c.subject) {
				t.Fatalf("subjects %v, want %q", got, c.subject)
			}
			for _, f := range fs {
				if f.Detail == "" {
					t.Errorf("finding %+v has no detail", f)
				}
			}
		})
	}
}

// An expiry still inside one clean-up interval is the sweep's lag, not a
// discrepancy.
func TestExpiryWithinGraceIsNotADiscrepancy(t *testing.T) {
	s := cleanState()
	s.Drops[0].ExpiresAt = asOf.Add(-grace + time.Minute)
	s.Buybacks[0].ExpiresAt = asOf.Add(-grace + time.Minute)
	if fs := Check(s); len(fs) != 0 {
		t.Fatalf("within grace: %+v, want none", fs)
	}
}

// The eight categories of P2-D12, the soul red line and the unclassified
// source of ISS-396, the unmarked test-account instance of ISS-407 and the
// formal capacity of ISS-408.
func TestCategoriesHaveLabels(t *testing.T) {
	if len(Categories) != 12 {
		t.Fatalf("%d categories, want the 8 of P2-D12, the 2 of ISS-396, the 1 of ISS-407 and the 1 of ISS-408", len(Categories))
	}
	for _, c := range Categories {
		if c.Label() == "" || c.Label() == string(c) {
			t.Errorf("category %s has no Chinese label", c)
		}
	}
}

// ISS-396① soul red line (AGENTS.md §4): xian and shen souls come only from
// real wild drops; one produced by STARTER, GM or TEST, or without a kill
// root, is a discrepancy.
func TestSoulRedLine(t *testing.T) {
	for _, c := range []struct {
		name string
		soul Soul
		bad  bool
	}{
		{"STARTER 仙品", Soul{ID: 911, Quality: "xian", Source: "STARTER"}, true},
		{"GM 神品", Soul{ID: 912, Quality: "shen", Source: "GM"}, true},
		{"TEST 仙品", Soul{ID: 913, Quality: "xian", Source: "TEST"}, true},
		{"TEST 神品带击杀根也不行", Soul{ID: 914, Quality: "shen", Source: "TEST", KillRoot: true}, true},
		{"NATURAL 神品但不是击杀根事件", Soul{ID: 915, Quality: "shen", Source: "NATURAL"}, true},
		{"NATURAL 仙品野外击杀", Soul{ID: 916, Quality: "xian", Source: "NATURAL", KillRoot: true}, false},
		{"GM 宝品", Soul{ID: 917, Quality: "bao", Source: "GM"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := cleanState()
			s.Souls = append(s.Souls, c.soul)
			fs := Check(s)
			want := []Category(nil)
			if c.bad {
				want = []Category{CatSoulRedLine}
			}
			if got := categories(fs); !slices.Equal(got, want) {
				t.Fatalf("categories %v, want %v: %+v", got, want, fs)
			}
			if c.bad && !slices.Contains(subjects(fs, CatSoulRedLine), fmt.Sprintf("soul %d", c.soul.ID)) {
				t.Fatalf("subjects %v", subjects(fs, CatSoulRedLine))
			}
		})
	}
}

func TestExitCode(t *testing.T) {
	if got := exitFor(nil); got != exitOK {
		t.Errorf("no findings: exit %d, want %d", got, exitOK)
	}
	if got := exitFor([]Finding{{Category: CatNegative, Subject: "wallet 1", Detail: "x"}}); got != exitDiscrepancy {
		t.Errorf("a finding: exit %d, want %d", got, exitDiscrepancy)
	}
	if exitDiscrepancy == 0 {
		t.Fatal("a discrepancy must exit non-zero")
	}
}
