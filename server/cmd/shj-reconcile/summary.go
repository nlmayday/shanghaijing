package main

import (
	"cmp"
	"fmt"
	"slices"
)

// Source groups of the report (FR-ASSET-003; ISS-396①): natural output is
// only what a wild kill produced; every other source class has a group and
// a stated reason of its own; there is no catch-all bucket, and a class the
// tool does not know is a discrepancy.
const (
	GroupNatural           = "自然"
	GroupNaturalNonKill    = "非击杀的 NATURAL（不计自然）"
	GroupAutoNonKill       = "非击杀的 AUTO（不计自然）"
	GroupNaturalTestMarked = "带测试标记的掉落（不计自然）"
	GroupQuest             = "任务"
	GroupStore             = "商店"
	GroupTest              = "测试"
	GroupSystemGrant       = "系统发放"
	GroupCraft             = "生产"
	GroupActivity          = "活动"
	GroupSocial            = "玩家间转移"
	GroupPayment           = "付费"
	GroupCompensation      = "补偿"
	GroupMigration         = "迁移"
	GroupUnclassified      = "未归类"
)

// Source classes (06_data/03 §2, asset/wallet SourceClass; STARTER from
// migration 00036).
const (
	srcNatural      = "NATURAL"
	srcAuto         = "AUTO"
	srcQuest        = "QUEST"
	srcCraft        = "CRAFT"
	srcStore        = "STORE"
	srcActivity     = "ACTIVITY"
	srcSocial       = "SOCIAL"
	srcPayment      = "PAYMENT"
	srcGM           = "GM"
	srcCompensation = "COMPENSATION"
	srcMigration    = "MIGRATION"
	srcTest         = "TEST"
	srcStarter      = "STARTER"
	srcSink         = "SINK"
	srcVendorSale   = "VENDOR_SALE"
)

var groupOrder = []string{GroupNatural, GroupNaturalNonKill, GroupAutoNonKill, GroupNaturalTestMarked, GroupQuest, GroupStore, GroupTest,
	GroupSystemGrant, GroupCraft, GroupActivity, GroupSocial, GroupPayment, GroupCompensation, GroupMigration,
	GroupUnclassified}

type grouping struct{ group, reason string }

// fixedGroups are the classes whose group does not depend on the root.
var fixedGroups = map[string]grouping{
	srcQuest:        {GroupQuest, "任务奖励发放，不计自然产出"},
	srcStore:        {GroupStore, "NPC 商店购买，不计自然产出"},
	srcGM:           {GroupTest, "GM 发放，测试标记（items.test_marked），不计自然产出"},
	srcTest:         {GroupTest, "测试来源，测试标记（items.test_marked），不计自然产出"},
	srcStarter:      {GroupSystemGrant, "建角发放（STARTER），不计自然产出（ISS-396①）"},
	srcCraft:        {GroupCraft, "生产产物，由已计入的材料转化，不计自然产出"},
	srcActivity:     {GroupActivity, "活动奖励，不计自然产出"},
	srcSocial:       {GroupSocial, "玩家间转移，不是新产出"},
	srcPayment:      {GroupPayment, "付费交付，不计自然产出"},
	srcCompensation: {GroupCompensation, "补偿发放（带案件），不计自然产出"},
	srcMigration:    {GroupMigration, "迁移导入，不计自然产出"},
}

// outputGroup groups one source class and root (ISS-396①): NATURAL and AUTO
// count as natural output only when the producing row is a wild kill
// settlement; no code writes AUTO yet (grep 2026-12-30), so AUTO without a
// kill root is listed apart.
func outputGroup(class string, killRoot bool) (string, string) {
	switch {
	case class == srcNatural && killRoot:
		return GroupNatural, "根事件是野外击杀结算（KILL_SETTLEMENT），计自然产出"
	case class == srcNatural:
		return GroupNaturalNonKill, "来源类 NATURAL，但产出行不是野外击杀结算（如教学掉落），不计自然产出（ISS-396①）"
	case class == srcAuto && killRoot:
		return GroupNatural, "自动战斗产出，根事件是野外击杀结算，计自然产出（ISS-396①）"
	case class == srcAuto:
		return GroupAutoNonKill, "来源类 AUTO 且根事件不是野外击杀；当前代码没有写 AUTO 的产生方，单列不计自然产出（ISS-396①）"
	}
	if g, ok := fixedGroups[class]; ok {
		return g.group, g.reason
	}
	return GroupUnclassified, "对账工具未登记的来源类，按数据质量失败报差异（07_qa/02 §13）"
}

// SourceRow is the output of one source class, item kind and root.
type SourceRow struct {
	Group             string
	Reason            string
	Source            string
	Kind              string
	KillRoot          bool
	Events            int64
	Pieces            int64
	TestAccountPieces int64
}

// SourceSummary is the window's item output by source. NaturalPieces is
// natural output proper: kill-rooted pieces held by non-test accounts; test
// sources never enter it, and natural pieces of test accounts are counted
// apart (07_qa/02 §13: GM/测试/机器人排除).
type SourceSummary struct {
	Rows                     []SourceRow
	NaturalPieces            int64
	NaturalTestAccountPieces int64
	NaturalTestMarkedPieces  int64 // NATURAL/AUTO pieces carrying the test mark (ISS-407⑧)
}

// sourceGroup is outputGroup with the test mark applied (ISS-407⑧): a
// NATURAL or AUTO piece carrying the test mark (a test account's kill) is
// grouped apart and never counts as natural output. The soul red line keeps
// using outputGroup: a test account's wild kill is still a real drop.
func sourceGroup(o ItemOutput) (string, string) {
	if o.TestMarked && (o.Source == srcNatural || o.Source == srcAuto) {
		return GroupNaturalTestMarked, "来源类 NATURAL/AUTO 但带测试标记（测试账号击杀，ISS-407⑧），不计自然产出"
	}
	return outputGroup(o.Source, o.KillRoot)
}

// SummarizeSources sums the item output by group, class, kind and root.
func SummarizeSources(items []ItemOutput) SourceSummary {
	type key struct {
		source, kind string
		kill, marked bool
	}
	rows := map[key]*SourceRow{}
	var s SourceSummary
	for _, o := range items {
		group, reason := sourceGroup(o)
		k := key{o.Source, o.Kind, o.KillRoot, group == GroupNaturalTestMarked}
		r := rows[k]
		if r == nil {
			r = &SourceRow{Group: group, Reason: reason, Source: o.Source, Kind: o.Kind, KillRoot: o.KillRoot}
			rows[k] = r
		}
		r.Events += o.Events
		r.Pieces += o.Pieces
		if o.TestAccount {
			r.TestAccountPieces += o.Pieces
		}
		switch {
		case group == GroupNaturalTestMarked:
			s.NaturalTestMarkedPieces += o.Pieces
		case group == GroupNatural && o.TestAccount:
			s.NaturalTestAccountPieces += o.Pieces
		case group == GroupNatural:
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

// SourceFindings reports every item or wallet source class the report could
// not group (ISS-396①: no source may be left unexplained).
func SourceFindings(s SourceSummary, c CurrencySummary) []Finding {
	var out []Finding
	seen := map[string]bool{}
	add := func(subject, detail string) {
		if !seen[subject] {
			seen[subject] = true
			out = append(out, Finding{CatUnclassifiedSource, subject, detail})
		}
	}
	for _, r := range s.Rows {
		if r.Group == GroupUnclassified {
			add("item source "+r.Source, fmt.Sprintf("物品来源类 %s 未登记归类（%s 等 %d 件）", r.Source, r.Kind, r.Pieces))
		}
	}
	for _, r := range c.Rows {
		if r.Kind == KindUnclassified {
			add("wallet source "+r.Class, fmt.Sprintf("%s 分录来源类 %s 未登记归类（业务 %s）", r.Currency, r.Class, r.BusinessType))
		}
	}
	return out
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
	// KindUnclassified: a source class the tool does not know (a
	// discrepancy, ISS-396①).
	KindUnclassified FlowKind = "UNCLASSIFIED"
)

var kindOrder = []FlowKind{KindNew, KindRecycle, KindVendorSale, KindTest, KindTransfer, KindOtherDebit, KindUnclassified}

var kindLabels = map[FlowKind]string{
	KindNew: "系统新增", KindRecycle: "系统回收", KindVendorSale: "NPC 出售所得（不计系统新增）",
	KindTest: "测试发放（不计自然产出）", KindTransfer: "玩家间转移", KindOtherDebit: "未分类扣减", KindUnclassified: "未归类来源（差异）",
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
	if _, known := fixedGroups[f.Source]; !known && f.Source != srcNatural && f.Source != srcAuto {
		return KindUnclassified, f.Source, sign(dirCredit)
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
