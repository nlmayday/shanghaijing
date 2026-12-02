package instance

import (
	"context"
	"errors"
	"slices"
	"testing"
)

var ctx = context.Background()

// Create, Move and Destroy each write one ledger row stamped with the op
// and queue one event; versions go up by one per change.
func TestPrimitivesLedgerAndEvents(t *testing.T) {
	m := newMemStore()
	it, eq := memSword(10, bag(0))
	op := memOp("gm:case-1")
	got, err := Create(ctx, m, op, it, eq)
	if err != nil || got.Version != 0 || m.equipment[10].QualityID != "q_ling" {
		t.Fatalf("create %+v %v", got, err)
	}
	ev := op.Events()
	if len(ev) != 1 || ev[0].Name != EventCreated || !ev[0].TestMarked {
		t.Fatalf("created events %+v", ev)
	}
	mv := memOp("cmd:m1")
	if got, err = Move(ctx, m, mv, 10, 0, Equipped(3, "weapon", 7)); err != nil || got.Version != 1 {
		t.Fatalf("equip %+v %v", got, err)
	}
	if got, err = Move(ctx, m, memOp("cmd:m2"), 10, 1, bag(4)); err != nil || got.Version != 2 {
		t.Fatalf("unequip %+v %v", got, err)
	}
	ds := memOp("cmd:d1")
	ds.BusinessType = ""
	if got, err = Destroy(ctx, m, ds, 10, 2, LocDestroyed); err != nil || got.Place.Location != LocDestroyed {
		t.Fatalf("destroy %+v %v", got, err)
	}
	types := []string{}
	for _, r := range m.ledger {
		types = append(types, r.Type)
		if r.ConfigHash != "cfg" || r.CreatedAt != testNow || r.RequestID == "" {
			t.Errorf("ledger row %+v", r)
		}
	}
	if !slices.Equal(types, []string{"CREATED", "MOVED", "MOVED", "DESTROYED"}) {
		t.Errorf("ledger types %v", types)
	}
	if m.ledger[0].From != nil || m.ledger[3].AmountAfter != 0 {
		t.Errorf("ledger shape %+v / %+v", m.ledger[0], m.ledger[3])
	}
	if e := ds.Events(); len(e) != 1 || e[0].Name != EventDestroyed || e[0].Fields[1].Str != "DESTROYED" {
		t.Errorf("destroyed events %+v", e)
	}
	if e := mv.Events(); len(e) != 1 || e[0].Name != EventMoved {
		t.Errorf("moved events %+v", e)
	}
}

// Consuming writes a CONSUMED row; the business type is the reason.
func TestDestroyConsumed(t *testing.T) {
	m := newMemStore()
	mustCreate(t, m, memStack(20, 3, 0), nil)
	op := memOp("cmd:use")
	if _, err := Destroy(ctx, m, op, 20, 0, LocConsumed); err != nil {
		t.Fatal(err)
	}
	if m.ledger[1].Type != "CONSUMED" || op.Events()[0].Fields[1].Str != "TEST" {
		t.Errorf("ledger %+v events %+v", m.ledger[1], op.Events())
	}
	if _, err := Destroy(ctx, m, memOp("cmd:x"), 20, 1, LocBag); !errors.Is(err, ErrBadInput) {
		t.Errorf("destroy into the bag: %v", err)
	}
}

// Refusals: stale version, terminal, unregistered edge, terminal target,
// shape, owner change, container checks, bad op, bad new instances.
func TestPrimitiveRefusals(t *testing.T) {
	m := newMemStore()
	mustCreate(t, m, memStack(30, 5, 0), nil)
	mustCreate(t, m, memStack(31, 5, 1), nil)
	cases := []struct {
		name string
		to   Place
		ver  int64
		want error
	}{
		{"stale version", bag(2), 7, nil},
		{"terminal target", Place{Location: LocConsumed, Slot: NoSlot}, 0, ErrBadInput},
		{"unregistered edge", AtRef(LocMarketEscrow, 5, 7), 0, ErrEdgeNotAllowed},
		{"occupied", bag(1), 0, ErrSlotInvalid},
		{"capacity", bag(30), 0, ErrSlotInvalid},
		{"missing container", InSlot(LocBag, 99, "BAG", 0, 7), 0, ErrSlotInvalid},
		{"wrong kind", InSlot(LocBag, 2, "BAG", 0, 7), 0, ErrSlotInvalid},
		{"someone else's bag", InSlot(LocBag, 5, "BAG", 0, 7), 0, ErrSlotInvalid},
		{"transfer to another character", InSlot(LocBag, 5, "BAG", 0, 8), 0, ErrSlotInvalid},
		{"no slot", InSlot(LocBag, 1, "BAG", NoSlot, 7), 0, ErrSlotInvalid},
		{"two owners", Place{Location: LocBag, ContainerID: 1, ContainerKind: "BAG", Slot: 3, OwnerChar: 7, OwnerAccount: 70}, 0, ErrBadInput},
		{"unknown location", Place{Location: "BACKPACK"}, 0, ErrUnknownLocation},
	}
	for _, c := range cases {
		_, err := Move(ctx, m, memOp("cmd:"+c.name), 30, c.ver, c.to)
		var ve *VersionError
		if c.want == nil {
			if !errors.As(err, &ve) || ve.Current.ID != 30 {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	if m.items[30].Version != 0 || len(m.ledger) != 2 {
		t.Errorf("refusals changed state: %+v, %d ledger rows", m.items[30], len(m.ledger))
	}
	if _, err := Move(ctx, m, &Op{}, 30, 0, bag(2)); !errors.Is(err, ErrBadInput) {
		t.Errorf("empty op: %v", err)
	}
	if _, err := Move(ctx, m, memOp("cmd:missing"), 999, 0, bag(2)); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing item: %v", err)
	}
}

// Moving into the owner's account warehouse changes the owner to the
// account, and back; another account's warehouse is refused.
func TestAccountWarehouseOwnerChange(t *testing.T) {
	m := newMemStore()
	mustCreate(t, m, memStack(40, 2, 0), nil)
	got, err := Move(ctx, m, memOp("cmd:a1"), 40, 0, InAccountWarehouse(4, 0, 70))
	if err != nil || got.Place.OwnerAccount != 70 || got.Place.OwnerChar != 0 {
		t.Fatalf("deposit %+v %v", got, err)
	}
	if _, err = Move(ctx, m, memOp("cmd:a2"), 40, 1, bag(3)); err != nil {
		t.Fatalf("withdraw %v", err)
	}
	m.accounts[7] = 71
	if _, err = Move(ctx, m, memOp("cmd:a3"), 40, 2, InAccountWarehouse(4, 1, 70)); !errors.Is(err, ErrSlotInvalid) {
		t.Errorf("other account's warehouse: %v", err)
	}
	ground, eq := memSword(41, AtRef(LocGround, 5, 0))
	mustCreate(t, m, ground, eq)
	if _, err = Move(ctx, m, memOp("cmd:pick"), 41, 0, bag(5)); err != nil {
		t.Errorf("pickup gives an owner: %v", err)
	}
}

// New instances: valid generating root, kind and equipment input agree,
// known source class, binding owner present, creatable place.
func TestCreateRefusals(t *testing.T) {
	m := newMemStore()
	base := memStack(50, 2, 0)
	cases := map[string]func(*Item){
		"no root":         func(it *Item) { it.RootEventID = "" },
		"bad id":          func(it *Item) { it.ID = 0 },
		"no template":     func(it *Item) { it.TemplateID = "" },
		"zero amount":     func(it *Item) { it.Amount = 0 },
		"unknown source":  func(it *Item) { it.Source.Class = "LOOT" },
		"bound no owner":  func(it *Item) { it.Binding = BoundToCharacter },
		"unknown kind":    func(it *Item) { it.Kind = "SOUL" },
		"equipped create": func(it *Item) { it.Place = Equipped(3, "weapon", 7) },
		"slot taken":      func(it *Item) { it.Place = bag(0) },
	}
	mustCreate(t, m, memStack(59, 1, 0), nil)
	for name, mutate := range cases {
		it := base
		mutate(&it)
		if _, err := Create(ctx, m, memOp("drop:x"), it, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	sword, eq := memSword(51, bag(1))
	if _, err := Create(ctx, m, memOp("gm:1"), sword, nil); !errors.Is(err, ErrBadInput) {
		t.Errorf("equipment without input: %v", err)
	}
	if _, err := Create(ctx, m, memOp("gm:1"), base, eq); !errors.Is(err, ErrBadInput) {
		t.Errorf("stack with input: %v", err)
	}
	if _, err := Create(ctx, m, &Op{}, base, nil); !errors.Is(err, ErrBadInput) {
		t.Errorf("empty op: %v", err)
	}
}

// Split and merge conserve the total, keep binding and source, lock in ID
// order and empty a fully merged source into CONSUMED.
func TestSplitMerge(t *testing.T) {
	m := newMemStore()
	src := memStack(60, 10, 0)
	src.Binding, src.BoundOwnerID = BoundToCharacter, 7
	mustCreate(t, m, src, nil)
	s, c, err := Split(ctx, m, memOp("cmd:s"), 60, 0, 4, 61, bag(1))
	if err != nil || s.Amount != 6 || c.Amount != 4 || c.Binding != BoundToCharacter || c.RootEventID != "drop:d1" {
		t.Fatalf("split %+v %+v %v", s, c, err)
	}
	m.locked = nil
	op := memOp("cmd:m")
	s, d, err := Merge(ctx, m, op, 61, 0, 60, 1, 4, 99)
	if err != nil || d.Amount != 10 || s.Place.Location != LocConsumed || s.Amount != 4 {
		t.Fatalf("merge %+v %+v %v", s, d, err)
	}
	if !slices.Equal(m.locked, []int64{60, 61}) {
		t.Errorf("lock order %v, want ascending", m.locked)
	}
	if e := op.Events(); len(e) != 1 || e[0].Name != EventMoved {
		t.Errorf("merge events %+v", e)
	}
	last := m.ledger[len(m.ledger)-2]
	if last.Type != "MERGED" || last.AmountAfter != 0 || last.To.Location != LocConsumed {
		t.Errorf("emptied source ledger %+v", last)
	}
}

func TestSplitMergeRefusals(t *testing.T) {
	m := newMemStore()
	mustCreate(t, m, memStack(70, 10, 0), nil)
	mustCreate(t, m, memStack(71, 5, 1), nil)
	other := memStack(72, 5, 0)
	other.Place = InSlot(LocBag, 5, "BAG", 0, 8)
	mustCreate(t, m, other, nil)
	sword, eq := memSword(73, bag(2))
	mustCreate(t, m, sword, eq)
	split := func(itemID, ver, amount, newID int64, to Place) error {
		_, _, err := Split(ctx, m, memOp("cmd:s"), itemID, ver, amount, newID, to)
		return err
	}
	for name, c := range map[string]struct {
		err  error
		want error
	}{
		"zero":         {split(70, 0, 0, 79, bag(9)), ErrSplitAmount},
		"all":          {split(70, 0, 10, 79, bag(9)), ErrSplitAmount},
		"equipment":    {split(73, 0, 1, 79, bag(9)), ErrStackMismatch},
		"same id":      {split(70, 0, 1, 70, bag(9)), ErrBadInput},
		"terminal to":  {split(70, 0, 1, 79, Place{Location: LocDestroyed, Slot: NoSlot}), ErrBadInput},
		"bad edge":     {split(70, 0, 1, 79, AtRef(LocMailEscrow, 3, 7)), ErrEdgeNotAllowed},
		"stale":        {split(70, 4, 1, 79, bag(9)), nil},
		"transfer":     {split(70, 0, 1, 79, InSlot(LocBag, 5, "BAG", 3, 8)), ErrSlotInvalid},
		"to warehouse": {split(70, 0, 1, 79, InSlot(LocCharWarehouse, 2, "CHAR_WAREHOUSE", 0, 7)), nil},
	} {
		if c.want == nil {
			if name == "stale" {
				var ve *VersionError
				if !errors.As(c.err, &ve) {
					t.Errorf("%s: %v", name, c.err)
				}
			} else if c.err != nil {
				t.Errorf("%s: %v", name, c.err)
			}
			continue
		}
		if !errors.Is(c.err, c.want) {
			t.Errorf("%s: %v, want %v", name, c.err, c.want)
		}
	}
	merge := func(src, srcVer, dst, dstVer, amount, limit int64) error {
		_, _, err := Merge(ctx, m, memOp("cmd:m"), src, srcVer, dst, dstVer, amount, limit)
		return err
	}
	v70 := m.items[70].Version
	for name, c := range map[string]struct {
		err  error
		want error
	}{
		"other owner": {merge(72, 0, 70, v70, 1, 99), ErrStackMismatch},
		"over limit":  {merge(71, 0, 70, v70, 5, 12), ErrStackLimit},
		"no limit":    {merge(71, 0, 70, v70, 1, 0), ErrBadInput},
		"too many":    {merge(71, 0, 70, v70, 6, 99), ErrSplitAmount},
		"equipment":   {merge(73, 0, 70, v70, 1, 99), ErrStackMismatch},
		"missing":     {merge(71, 0, 999, 0, 1, 99), ErrNotFound},
	} {
		if !errors.Is(c.err, c.want) {
			t.Errorf("merge %s: %v, want %v", name, c.err, c.want)
		}
	}
	var ve *VersionError
	if err := merge(71, 3, 70, v70, 1, 99); !errors.As(err, &ve) {
		t.Errorf("stale source: %v", err)
	}
	if err := merge(71, 0, 70, v70+3, 1, 99); !errors.As(err, &ve) {
		t.Errorf("stale target: %v", err)
	}
}

// Any store failure aborts the primitive and is returned (the caller then
// rolls the transaction back).
func TestStoreFailuresPropagate(t *testing.T) {
	steps := []string{"Lock", "Insert", "InsertEquipment", "Update", "Ledger", "Containers", "SlotTaken", "AccountOf"}
	for _, fail := range steps {
		m := newMemStore()
		mustCreate(t, m, memStack(80, 6, 0), nil)
		mustCreate(t, m, memStack(81, 2, 1), nil)
		m.fail = fail
		sword, eq := memSword(82, bag(2))
		errs := []error{}
		_, err := Create(ctx, m, memOp("gm:1"), sword, eq)
		errs = append(errs, err)
		_, err = Move(ctx, m, memOp("cmd:1"), 80, 0, InAccountWarehouse(4, 0, 70))
		errs = append(errs, err)
		_, _, err = Split(ctx, m, memOp("cmd:2"), 80, 0, 1, 83, bag(3))
		errs = append(errs, err)
		_, _, err = Merge(ctx, m, memOp("cmd:3"), 81, 0, 80, 0, 1, 99)
		errs = append(errs, err)
		_, err = Destroy(ctx, m, memOp("cmd:4"), 81, 0, LocDestroyed)
		errs = append(errs, err)
		hit := false
		for _, e := range errs {
			hit = hit || errors.Is(e, errInjected)
		}
		if !hit {
			t.Errorf("%s: failure never surfaced: %v", fail, errs)
		}
	}
}
