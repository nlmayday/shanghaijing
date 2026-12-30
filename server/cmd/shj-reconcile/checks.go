package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Check runs the eight checks of P2-D12 over one committed state
// (05_technology/02 §3 invariants 1, 3, 6; §4; §5; §8; FR-ASSET-001) and
// returns every finding, in category order.
func Check(s State) []Finding {
	refs := liveRefs(s)
	claims := map[int64]Claim{}
	for _, c := range s.Claims {
		claims[c.ID] = c
	}
	var out []Finding
	for _, it := range s.Items {
		out = append(out, checkPlace(it, refs[it.ID], claims)...)
		out = append(out, checkLedger(it)...)
		out = append(out, checkTestMark(it)...)
	}
	for _, w := range s.Wallets {
		out = append(out, checkWallet(w)...)
	}
	out = append(out, checkExpiries(s)...)
	out = append(out, checkSouls(s)...)
	out = append(out, checkCapacities(s)...)
	order := map[Category]int{}
	for i, c := range Categories {
		order[c] = i
	}
	slices.SortStableFunc(out, func(a, b Finding) int { return order[a.Category] - order[b.Category] })
	return out
}

// ref is one open record that holds an instance: a live ground drop or an
// available buyback entry.
type ref struct {
	location string
	id       int64
	state    string
}

func (r ref) String() string {
	if r.location == locGround {
		return fmt.Sprintf("drop %d（%s）", r.id, r.state)
	}
	return fmt.Sprintf("buyback %d（%s）", r.id, r.state)
}

func liveRefs(s State) map[int64][]ref {
	out := map[int64][]ref{}
	for _, d := range s.Drops {
		if liveDropStates[d.State] {
			out[d.ItemID] = append(out[d.ItemID], ref{locGround, d.ID, d.State})
		}
	}
	for _, b := range s.Buybacks {
		if b.State == buybackAvailable {
			out[b.ItemID] = append(out[b.ItemID], ref{locBuyback, b.ID, b.State})
		}
	}
	return out
}

func itemSubject(id int64) string { return fmt.Sprintf("item %d", id) }

// checkPlace: a non-terminal instance has exactly one current place
// (invariant 1). Open records that hold it must agree with its row; a row
// that points at a drop, buyback or claim needs that record open.
func checkPlace(it Item, held []ref, claims map[int64]Claim) []Finding {
	f := func(c Category, format string, a ...any) []Finding {
		return []Finding{{Category: c, Subject: itemSubject(it.ID), Detail: fmt.Sprintf(format, a...)}}
	}
	switch {
	case len(held) > 1:
		names := make([]string, len(held))
		for i, r := range held {
			names[i] = r.String()
		}
		return f(CatTwoPlaces, "同时被 %s 占用，实例记在 %s", strings.Join(names, "、"), where(it))
	case len(held) == 1 && (held[0].location != it.Location || held[0].id != it.RefID):
		return f(CatTwoPlaces, "%s 持有它，实例却记在 %s", held[0], where(it))
	case len(held) == 1 || terminalLocation[it.Location]:
		return nil
	}
	if reason := noPlaceReason(it, claims); reason != "" {
		return f(CatNoPlace, "%s", reason)
	}
	return nil
}

func where(it Item) string {
	switch {
	case it.Location == "":
		return "空位置"
	case it.ContainerID != 0:
		return fmt.Sprintf("%s（容器 %d）", it.Location, it.ContainerID)
	case it.RefID != 0:
		return fmt.Sprintf("%s（引用 %d）", it.Location, it.RefID)
	}
	return it.Location
}

// noPlaceReason explains why a non-terminal instance no open record holds
// has no valid place, or returns "".
func noPlaceReason(it Item, claims map[int64]Claim) string {
	switch {
	case it.Location == "":
		return "位置为空"
	case containerHomes[it.Location]:
		if it.ContainerID == 0 {
			return fmt.Sprintf("记在 %s 但没有容器", it.Location)
		}
		return ""
	case it.Location == locClaim:
		c, ok := claims[it.RefID]
		switch {
		case !ok:
			return fmt.Sprintf("记在待领取 %d，该条目不存在", it.RefID)
		case !openClaimStates[c.State]:
			return fmt.Sprintf("记在待领取 %d，该条目已是 %s", it.RefID, c.State)
		case c.CharacterID != it.OwnerChar:
			return fmt.Sprintf("记在待领取 %d（角色 %d），实例所有者是角色 %d", it.RefID, c.CharacterID, it.OwnerChar)
		}
		return ""
	case referencedHomes[it.Location]:
		return fmt.Sprintf("记在 %s，引用 %d 没有对应的在途记录", it.Location, it.RefID)
	}
	// Mail, market, trade, guild, craft, risk, breakthrough and GM
	// isolation escrows have no table yet: nothing can hold the instance.
	return fmt.Sprintf("记在 %s，该位置的托管记录尚未上线，无法核对归属", where(it))
}

// checkLedger: the instance points at a legal generation root event
// (invariant 6) and its amount equals its ledger (invariant 3); a terminal
// instance's ledger ends at 0 (the row keeps its last amount).
func checkLedger(it Item) []Finding {
	var out []Finding
	switch {
	case it.RootEvent == "":
		out = append(out, Finding{CatNoGenesis, itemSubject(it.ID), "root_event_id 为空"})
	case !it.Genesis:
		out = append(out, Finding{CatNoGenesis, itemSubject(it.ID),
			fmt.Sprintf("账本 %d 行里没有 CREATED 或拆分生成行（根事件 %s）", it.Events, it.RootEvent)})
	}
	if it.Events == 0 {
		return out
	}
	want := it.Amount
	if terminalLocation[it.Location] {
		want = 0
	}
	if it.LedgerNet != want {
		out = append(out, Finding{CatStackLedger, itemSubject(it.ID),
			fmt.Sprintf("%s %s 数量 %d，账本累计 %d（应为 %d）", it.Kind, it.Template, it.Amount, it.LedgerNet, want)})
	}
	return out
}

// checkTestMark: a live instance a test account holds, in a character's
// holding or its account warehouse, carries the test mark (ISS-407⑤, 总指挥
// 2026-12-31). Terminal rows never change again and are not listed.
func checkTestMark(it Item) []Finding {
	if !it.OwnerTest || it.TestMarked || terminalLocation[it.Location] {
		return nil
	}
	holder := fmt.Sprintf("角色 %d", it.OwnerChar)
	if it.OwnerChar == 0 {
		holder = fmt.Sprintf("账号 %d", it.OwnerAccount)
	}
	return []Finding{{CatTestUnmarked, itemSubject(it.ID),
		fmt.Sprintf("%s %s（来源 %s）在测试账号的%s名下，%s，未带测试标记", it.Kind, it.Template, it.Source, holder, where(it))}}
}

// checkWallet: the balance is the sum of the entries and never negative
// (05_technology/02 §4).
func checkWallet(w Wallet) []Finding {
	subject := fmt.Sprintf("wallet %d", w.ID)
	var out []Finding
	if sum := w.Credits - w.Debits; w.Balance != sum {
		out = append(out, Finding{CatWalletSum, subject,
			fmt.Sprintf("%s 余额 %d，%d 笔分录累计 %d（入 %d − 出 %d）", w.Currency, w.Balance, w.Entries, sum, w.Credits, w.Debits)})
	}
	if w.Balance < 0 || w.MinAfter < 0 {
		out = append(out, Finding{CatNegative, subject,
			fmt.Sprintf("%s 余额 %d，分录最低余额 %d", w.Currency, w.Balance, w.MinAfter)})
	}
	return out
}

// checkExpiries: a live drop or an available buyback whose expiry is more
// than one clean-up interval past was never closed (05_technology/02 §5.1,
// §8; 24 §8.2).
func checkExpiries(s State) []Finding {
	overdue := func(at time.Time) bool { return !at.Add(s.Grace).After(s.AsOf) }
	late := func(at time.Time) string {
		return fmt.Sprintf("%s 到期，已过 %s", at.UTC().Format(time.RFC3339), s.AsOf.Sub(at).Truncate(time.Second))
	}
	var out []Finding
	for _, d := range s.Drops {
		if liveDropStates[d.State] && overdue(d.ExpiresAt) {
			out = append(out, Finding{CatGroundOverdue, fmt.Sprintf("drop %d", d.ID),
				fmt.Sprintf("实例 %d 仍是 %s，%s", d.ItemID, d.State, late(d.ExpiresAt))})
		}
	}
	for _, b := range s.Buybacks {
		if b.State == buybackAvailable && overdue(b.ExpiresAt) {
			out = append(out, Finding{CatBuybackOverdue, fmt.Sprintf("buyback %d", b.ID),
				fmt.Sprintf("角色 %d 的实例 %d 仍可回购，%s", b.CharacterID, b.ItemID, late(b.ExpiresAt))})
		}
	}
	return out
}

// checkSouls is the soul red line (AGENTS.md §4; ISS-396①): a soul of a
// DROP_ONLY quality (xian, shen) must be natural output, a NATURAL or AUTO
// soul whose producing row is a wild kill. STARTER, GM, TEST and any other
// source, or a natural soul without a kill root, is a discrepancy.
func checkSouls(s State) []Finding {
	var out []Finding
	for _, so := range s.Souls {
		if !s.DropOnlyQualities[so.Quality] {
			continue
		}
		if g, _ := outputGroup(so.Source, so.KillRoot); g == GroupNatural {
			continue
		}
		kill := "无野外击杀根事件"
		if so.KillRoot {
			kill = "有击杀根事件"
		}
		out = append(out, Finding{CatSoulRedLine, fmt.Sprintf("soul %d", so.ID),
			fmt.Sprintf("%s 品兽魂来源 %s（%s），仙品、神品兽魂只能来自野外真实掉落", so.Quality, so.Source, kill)})
	}
	return out
}

// Exit codes: 0 无差异; 1 cannot run (configuration, database); 2 usage; 3
// 有差异.
const (
	exitOK          = 0
	exitBlocked     = 1
	exitUsage       = 2
	exitDiscrepancy = 3
)

func exitFor(fs []Finding) int {
	if len(fs) > 0 {
		return exitDiscrepancy
	}
	return exitOK
}

// paidSlots is a character's paid capacity extension. P2 has no paid
// extension command and stores no paid count or ledger, so every
// character has 0; when paid extension lands, its committed purchases are
// read here.
func paidSlots(Capacity) int { return 0 }

// checkCapacities: a formal character's bag and character warehouse hold
// exactly the free capacity of its node plus its paid slots (ISS-408⑤;
// 02_requirements/15 §6.1, §7). Test characters are skipped: GM node sets
// move them on purpose.
func checkCapacities(s State) []Finding {
	if s.FreeCapacity == nil {
		return nil
	}
	var out []Finding
	for _, c := range s.Capacities {
		if c.TestAccount {
			continue
		}
		free, paid := s.FreeCapacity(c.Kind, c.Node), paidSlots(c)
		if c.Capacity != free+paid {
			out = append(out, Finding{CatCapacity, fmt.Sprintf("container %d", c.ContainerID),
				fmt.Sprintf("角色 %d 的 %s 容量 %d，节点 %d 的免费容量 %d 加付费 %d 应为 %d", c.CharacterID, c.Kind,
					c.Capacity, c.Node, free, paid, free+paid)})
		}
	}
	return out
}
