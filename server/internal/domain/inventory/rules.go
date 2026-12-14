// Package inventory is the bag domain (P2-B05; 02_requirements/15 §6):
// container capacities from account/inventory_rules, the initial assets of
// a new character, and the handlers of the bag commands (move, swap, split,
// merge, sort, lock, unlock, use, discard) registered with the asset
// command executor (asset/tx). Every handler runs inside the executor's
// transaction through the asset/instance primitives; nothing here commits.
package inventory

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Configuration read by the bag domain.
const (
	RulesTable      = "account/inventory_rules"
	SlotsTable      = "item/slots"
	CurrenciesTable = "eco/currencies"
	// questBagRef is the quest container's size (placeholder, the design
	// gives none; ACCOUNT-INVENTORY-RULES-V1).
	questBagRef = "param:ACCOUNT-INVENTORY-RULES-V1/quest_bag.slots_count"
	// unlockCooldownRef: irreversible commands wait this long after an
	// unlock (15 §6.2).
	unlockCooldownRef = "param:ACCOUNT-INVENTORY-RULES-V1/lock.unlock_cooldown_ms"
)

// Container kinds (containers.kind).
const (
	KindBag              = "BAG"
	KindQuestBag         = "QUEST_BAG"
	KindEquipped         = "EQUIPPED"
	KindCharWarehouse    = "CHAR_WAREHOUSE"
	KindAccountWarehouse = "ACCOUNT_WAREHOUSE"
)

// Growing is a capacity that grows with realm breakthroughs (15 §6.1, §7):
// Base, plus Bonus for every breakthrough node reached, at most FreeMax;
// paid extension (Paid) stacks on top.
type Growing struct {
	Base, Bonus, FreeMax, Paid int
	Nodes                      []int // ascending
}

// Free is the free capacity at node.
func (g Growing) Free(node int) int {
	n := g.Base
	for _, at := range g.Nodes {
		if node >= at {
			n += g.Bonus
		}
	}
	return min(n, g.FreeMax)
}

// Rules are the container capacities and the initial wallets.
type Rules struct {
	Bag, Warehouse           Growing
	AccountBase, AccountPaid int
	QuestBag                 int
	EquipSlots               []string // item/slots slot_id, the equipped container's positions
	Currencies               []string // character-scope currencies.id
	SortKeys                 []string // ContainerSort order (SortOrder)
	UnlockCooldown           time.Duration
}

// BindRules reads account/inventory_rules, its parameter set, item/slots
// (the equipped container's size) and eco/currencies.
func BindRules(src bind.Source) (Rules, error) {
	rows := src.ActiveRows(RulesTable)
	if len(rows) != 1 {
		return Rules{}, fmt.Errorf("inventory: %s has %d active rows, want 1", RulesTable, len(rows))
	}
	b := binder{r: bind.Resolver{Src: src}}
	row := rows[0]
	r := Rules{Bag: b.growing(row, "bag"), Warehouse: b.growing(row, "character_warehouse")}
	acct, _ := row["account_warehouse"].(map[string]any)
	r.AccountBase, r.AccountPaid = b.int(acct, "base_slots_ref"), b.int(acct, "paid_extension_ref")
	if b.err == nil {
		var n int64
		n, b.err = b.r.Int(questBagRef)
		r.QuestBag = int(n)
	}
	if b.err == nil {
		r.SortKeys, b.err = bindSortKeys(b.r)
	}
	if b.err == nil {
		var ms int64
		ms, b.err = b.r.Millis(unlockCooldownRef)
		r.UnlockCooldown = time.Duration(ms) * time.Millisecond
	}
	for _, s := range src.ActiveRows(SlotsTable) {
		if id, _ := s["slot_id"].(string); id != "" {
			r.EquipSlots = append(r.EquipSlots, id)
		}
	}
	for _, c := range src.ActiveRows(CurrenciesTable) {
		if id, _ := c["id"].(string); id != "" && c["scope"] == "CHARACTER" {
			r.Currencies = append(r.Currencies, id)
		}
	}
	sort.Strings(r.Currencies)
	if b.err != nil {
		return Rules{}, fmt.Errorf("inventory: %s: %w", RulesTable, b.err)
	}
	return r, r.validate()
}

func (r Rules) validate() error {
	for _, g := range []Growing{r.Bag, r.Warehouse} {
		if g.Base < 1 || g.FreeMax < g.Base || g.Paid < 0 || g.Bonus < 0 || !slices.IsSorted(g.Nodes) {
			return fmt.Errorf("inventory: bad growing capacity %+v", g)
		}
	}
	if r.AccountBase < 1 || r.AccountPaid < 0 || r.QuestBag < 1 || len(r.EquipSlots) == 0 {
		return errors.New("inventory: account warehouse, quest bag and equip slots need a positive size")
	}
	return nil
}

type binder struct {
	r   bind.Resolver
	err error
}

func (b *binder) int(m map[string]any, key string) int {
	if b.err != nil {
		return 0
	}
	ref, _ := m[key].(string)
	var n int64
	n, b.err = b.r.Int(ref)
	return int(n)
}

func (b *binder) growing(row map[string]any, field string) Growing {
	m, _ := row[field].(map[string]any)
	g := Growing{Base: b.int(m, "base_slots_ref"), Bonus: b.int(m, "breakthrough_bonus_slots_ref"),
		FreeMax: b.int(m, "free_max_ref"), Paid: b.int(m, "paid_extension_ref")}
	if b.err != nil {
		return g
	}
	ref, _ := m["breakthrough_nodes_ref"].(string)
	var nodes []int64
	if nodes, b.err = b.r.Ints(ref); b.err == nil {
		for _, n := range nodes {
			g.Nodes = append(g.Nodes, int(n))
		}
	}
	return g
}

func (r Rules) growing(kind string) (Growing, bool) {
	switch kind {
	case KindBag:
		return r.Bag, true
	case KindCharWarehouse:
		return r.Warehouse, true
	}
	return Growing{}, false
}

// Capacity is the free capacity of a container kind at a realm node (paid
// extension has no entry in P2).
func (r Rules) Capacity(kind string, node int) int {
	if g, ok := r.growing(kind); ok {
		return g.Free(node)
	}
	switch kind {
	case KindAccountWarehouse:
		return r.AccountBase
	case KindQuestBag:
		return r.QuestBag
	case KindEquipped:
		return len(r.EquipSlots)
	}
	return 0
}

// Limit is the total capacity including paid extension (ContainerView
// capacity_limit); 0 when it does not apply.
func (r Rules) Limit(kind string) int {
	if g, ok := r.growing(kind); ok {
		return g.FreeMax + g.Paid
	}
	if kind == KindAccountWarehouse {
		return r.AccountBase + r.AccountPaid
	}
	return 0
}

// Sources splits Capacity into its sources (P2-S07b); nil for the equipped
// and quest containers.
func (r Rules) Sources(kind string, node int) []*pb.CapacitySource {
	base := pb.CapacitySourceKind_CAPACITY_SOURCE_KIND_BASE
	if kind == KindAccountWarehouse {
		return []*pb.CapacitySource{{Kind: base, Slots: uint32(r.AccountBase)}}
	}
	g, ok := r.growing(kind)
	if !ok {
		return nil
	}
	out := []*pb.CapacitySource{{Kind: base, Slots: uint32(g.Base)}}
	if extra := g.Free(node) - g.Base; extra > 0 {
		out = append(out, &pb.CapacitySource{Kind: pb.CapacitySourceKind_CAPACITY_SOURCE_KIND_REALM_BREAKTHROUGH,
			Slots: uint32(extra)})
	}
	return out
}

// Next is the next expansion after node: the nearest breakthrough that
// still adds slots, otherwise the paid extension left; nil when none.
func (r Rules) Next(kind string, node int) *pb.NextExpansion {
	paid := 0
	if g, ok := r.growing(kind); ok {
		for _, at := range g.Nodes {
			if at > node && g.Free(at) > g.Free(node) {
				return &pb.NextExpansion{Kind: pb.ExpansionKind_EXPANSION_KIND_REALM_BREAKTHROUGH, Node: uint32(at),
					BonusSlots: uint32(g.Free(at) - g.Free(node))}
			}
		}
		paid = g.Paid
	} else if kind == KindAccountWarehouse {
		paid = r.AccountPaid
	}
	if paid <= 0 {
		return nil
	}
	return &pb.NextExpansion{Kind: pb.ExpansionKind_EXPANSION_KIND_PAID_CONVENIENCE, BonusSlots: uint32(paid)}
}

// InitialNode is the realm node of a new character (P2-B09: the progress
// row starts at node 1); a new character's capacities are computed for it.
const InitialNode = 1

// NodeOf is the lowest realm node whose free capacity of kind equals
// capacity at most, judged by the breakthroughs already added: the
// breakthrough bonus moves with the stored capacity (P2-B09 adds it in
// the breakthrough's transaction), so a view's breakdown needs no node.
// Paid extension is not in P2; a capacity above the free maximum counts
// as every breakthrough added.
func (r Rules) NodeOf(kind string, capacity int) int {
	g, ok := r.growing(kind)
	if !ok {
		return InitialNode
	}
	node := InitialNode
	for _, at := range g.Nodes {
		if g.Free(at) > g.Free(node) && capacity >= g.Free(at) {
			node = at
		}
	}
	return node
}

// InitialAssets are the containers and wallets of a new character
// (CORE-001): one container of each kind and a zero wallet per
// character-scope currency.
func (r Rules) InitialAssets() account.InitialAssets {
	var a account.InitialAssets
	for _, k := range []string{KindBag, KindQuestBag, KindEquipped, KindCharWarehouse, KindAccountWarehouse} {
		a.Containers = append(a.Containers, account.InitialContainer{Kind: k, Capacity: r.Capacity(k, InitialNode)})
	}
	a.Currencies = slices.Clone(r.Currencies)
	return a
}
