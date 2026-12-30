package main

import (
	"cmp"
	"slices"
)

// Source groups of the report (FR-ASSET-003: test, compensation and
// natural output are told apart). Classes outside the four named groups
// stay apart under 其他 with their own class.
const (
	GroupNatural = "自然"
	GroupQuest   = "任务"
	GroupStore   = "商店"
	GroupTest    = "测试"
	GroupOther   = "其他"
)

// Source classes (06_data/03 §2, asset/wallet SourceClass).
const (
	srcNatural    = "NATURAL"
	srcQuest      = "QUEST"
	srcStore      = "STORE"
	srcGM         = "GM"
	srcTest       = "TEST"
	srcSocial     = "SOCIAL"
	srcSink       = "SINK"
	srcVendorSale = "VENDOR_SALE"
)

var groupOrder = []string{GroupNatural, GroupQuest, GroupStore, GroupTest, GroupOther}

// sourceGroup maps a source class to its group. GM and TEST are test
// marked (items.test_marked, wallet SourceClass.TestMarked).
func sourceGroup(class string) string {
	switch class {
	case srcNatural:
		return GroupNatural
	case srcQuest:
		return GroupQuest
	case srcStore:
		return GroupStore
	case srcGM, srcTest:
		return GroupTest
	}
	return GroupOther
}

// SourceRow is the output of one source class and item kind.
type SourceRow struct {
	Group             string
	Source            string
	Kind              string
	Events            int64
	Pieces            int64
	TestAccountPieces int64
}

// SourceSummary is the window's item output by source. NaturalPieces is
// natural output proper: NATURAL pieces held by non-test accounts; test
// sources never enter it, and natural pieces of test accounts are counted
// apart (07_qa/02 §13: GM/测试/机器人排除).
type SourceSummary struct {
	Rows                     []SourceRow
	NaturalPieces            int64
	NaturalTestAccountPieces int64
}

// SummarizeSources sums the item output by group, class and kind.
func SummarizeSources(items []ItemOutput) SourceSummary {
	type key struct{ source, kind string }
	rows := map[key]*SourceRow{}
	var s SourceSummary
	for _, o := range items {
		k := key{o.Source, o.Kind}
		r := rows[k]
		if r == nil {
			r = &SourceRow{Group: sourceGroup(o.Source), Source: o.Source, Kind: o.Kind}
			rows[k] = r
		}
		r.Events += o.Events
		r.Pieces += o.Pieces
		if o.TestAccount {
			r.TestAccountPieces += o.Pieces
		}
		if o.Source == srcNatural && o.TestAccount {
			s.NaturalTestAccountPieces += o.Pieces
		} else if o.Source == srcNatural {
			s.NaturalPieces += o.Pieces
		}
	}
	for _, r := range rows {
		s.Rows = append(s.Rows, *r)
	}
	slices.SortFunc(s.Rows, func(a, b SourceRow) int {
		return cmp.Or(cmp.Compare(slices.Index(groupOrder, a.Group), slices.Index(groupOrder, b.Group)),
			cmp.Compare(a.Source, b.Source), cmp.Compare(a.Kind, b.Kind))
	})
	return s
}

// FlowKind is what a wallet entry means for the economy.
type FlowKind string

// Flow kinds. NEW is system-created currency; RECYCLE leaves the economy
// (SINK); VENDOR_SALE is the proceeds of a sale to an NPC, the settlement
// of the liability accrued when the piece was generated, no new output
// (ISS-306①); TEST is GM/TEST grants; TRANSFER moves between players and
// is neither created nor destroyed (05_technology/02 §4); OTHER_DEBIT is a
// debit of none of these, listed so nothing is dropped silently.
const (
	KindNew        FlowKind = "NEW"
	KindRecycle    FlowKind = "RECYCLE"
	KindVendorSale FlowKind = "VENDOR_SALE"
	KindTest       FlowKind = "TEST"
	KindTransfer   FlowKind = "TRANSFER"
	KindOtherDebit FlowKind = "OTHER_DEBIT"
)

var kindOrder = []FlowKind{KindNew, KindRecycle, KindVendorSale, KindTest, KindTransfer, KindOtherDebit}

var kindLabels = map[FlowKind]string{
	KindNew: "系统新增", KindRecycle: "系统回收", KindVendorSale: "NPC 出售所得（不计系统新增）",
	KindTest: "测试发放（不计自然产出）", KindTransfer: "玩家间转移", KindOtherDebit: "未分类扣减",
}

// Label is the kind's Chinese name.
func (k FlowKind) Label() string { return kindLabels[k] }

// CurrencyRow is one currency, kind, business type and class: Net for
// non-test accounts, TestAccountNet for test accounts, each signed in the
// kind's own direction (a reversal subtracts).
type CurrencyRow struct {
	Currency       string
	Kind           FlowKind
	BusinessType   string
	Class          string
	Count          int64
	Net            int64
	TestAccountNet int64
}

// CurrencySummary is the window's wallet flows by business type, with
// totals per currency and kind.
type CurrencySummary struct {
	Rows              []CurrencyRow
	Totals            map[string]map[FlowKind]int64
	TestAccountTotals map[string]map[FlowKind]int64
}

// classify returns the flow kind, the class shown and the sign of a flow.
func classify(f WalletFlow) (FlowKind, string, int64) {
	sign := func(natural string) int64 {
		if f.Direction == natural {
			return 1
		}
		return -1
	}
	switch f.Source {
	case srcSink:
		return KindRecycle, f.SinkSubclass, sign(dirDebit)
	case srcVendorSale:
		return KindVendorSale, f.Origin, sign(dirCredit)
	case srcGM, srcTest:
		return KindTest, f.Source, sign(dirCredit)
	case srcSocial:
		return KindTransfer, f.Source, sign(dirCredit)
	}
	if f.Direction == dirDebit && !f.Reversal {
		return KindOtherDebit, f.Source, 1
	}
	return KindNew, f.Source, sign(dirCredit)
}

// SummarizeCurrency sums the wallet flows by currency, kind, business type
// and class.
func SummarizeCurrency(flows []WalletFlow) CurrencySummary {
	type key struct {
		currency string
		kind     FlowKind
		business string
		class    string
	}
	rows := map[key]*CurrencyRow{}
	s := CurrencySummary{Totals: map[string]map[FlowKind]int64{}, TestAccountTotals: map[string]map[FlowKind]int64{}}
	for _, f := range flows {
		kind, class, sign := classify(f)
		k := key{f.Currency, kind, f.BusinessType, class}
		r := rows[k]
		if r == nil {
			r = &CurrencyRow{Currency: f.Currency, Kind: kind, BusinessType: f.BusinessType, Class: class}
			rows[k] = r
		}
		r.Count += f.Count
		totals := s.Totals
		if f.TestAccount {
			r.TestAccountNet += sign * f.Amount
			totals = s.TestAccountTotals
		} else {
			r.Net += sign * f.Amount
		}
		if totals[f.Currency] == nil {
			totals[f.Currency] = map[FlowKind]int64{}
		}
		totals[f.Currency][kind] += sign * f.Amount
	}
	for _, r := range rows {
		s.Rows = append(s.Rows, *r)
	}
	slices.SortFunc(s.Rows, func(a, b CurrencyRow) int {
		return cmp.Or(cmp.Compare(a.Currency, b.Currency),
			cmp.Compare(slices.Index(kindOrder, a.Kind), slices.Index(kindOrder, b.Kind)),
			cmp.Compare(a.BusinessType, b.BusinessType), cmp.Compare(a.Class, b.Class))
	})
	return s
}
