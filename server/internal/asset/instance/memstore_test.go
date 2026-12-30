package instance

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

var errInjected = errors.New("injected store failure")

// memStore is an in-memory Store for the offline tests. It keeps the same
// facts the database does — one row per instance, containers, the ledger —
// and records the order locks were taken in. fail makes the named method
// return errInjected.
type memStore struct {
	items      map[int64]Item
	equipment  map[int64]Equipment
	containers map[int64]Container
	accounts   map[int64]int64 // character → account
	tests      map[int64]bool  // test accounts (accounts.is_test)
	testReads  int             // OwnerIsTest calls that resolved an owner
	ledger     []LedgerRow
	locked     []int64
	fail       string
}

func newMemStore() *memStore {
	return &memStore{
		items: map[int64]Item{}, equipment: map[int64]Equipment{},
		containers: map[int64]Container{
			1: {ID: 1, Kind: "BAG", OwnerChar: 7, Capacity: 30},
			2: {ID: 2, Kind: "CHAR_WAREHOUSE", OwnerChar: 7, Capacity: 40},
			3: {ID: 3, Kind: "EQUIPPED", OwnerChar: 7, Capacity: 10},
			4: {ID: 4, Kind: "ACCOUNT_WAREHOUSE", OwnerAccount: 70, Capacity: 40},
			5: {ID: 5, Kind: "BAG", OwnerChar: 8, Capacity: 30},
		},
		accounts: map[int64]int64{7: 70, 8: 80},
		tests:    map[int64]bool{},
	}
}

func (m *memStore) Lock(_ context.Context, ids ...int64) (map[int64]Item, error) {
	if m.fail == "Lock" {
		return nil, errInjected
	}
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	out := map[int64]Item{}
	for _, i := range slices.Compact(sorted) {
		it, ok := m.items[i]
		if !ok {
			return nil, ErrNotFound
		}
		m.locked = append(m.locked, i)
		out[i] = it
	}
	return out, nil
}

func (m *memStore) Insert(_ context.Context, it Item, _ time.Time) error {
	if m.fail == "Insert" {
		return errInjected
	}
	m.items[it.ID] = it
	return nil
}

func (m *memStore) InsertEquipment(_ context.Context, itemID int64, e Equipment) error {
	if m.fail == "InsertEquipment" {
		return errInjected
	}
	m.equipment[itemID] = e
	return nil
}

func (m *memStore) Update(_ context.Context, it Item, old int64, _ time.Time) error {
	if m.fail == "Update" {
		return errInjected
	}
	if m.items[it.ID].Version != old {
		return errors.New("version moved")
	}
	it.Version = old + 1
	m.items[it.ID] = it
	return nil
}

func (m *memStore) Ledger(_ context.Context, r LedgerRow) error {
	if m.fail == "Ledger" {
		return errInjected
	}
	m.ledger = append(m.ledger, r)
	return nil
}

func (m *memStore) Containers(_ context.Context, ids []int64, _ time.Time) (map[int64]Container, error) {
	if m.fail == "Containers" {
		return nil, errInjected
	}
	out := map[int64]Container{}
	for _, i := range ids {
		if c, ok := m.containers[i]; ok {
			out[i] = c
		}
	}
	return out, nil
}

func (m *memStore) SlotTaken(_ context.Context, self int64, p Place) (bool, error) {
	if m.fail == "SlotTaken" {
		return false, errInjected
	}
	for _, it := range m.items {
		if it.ID != self && it.Place.ContainerID == p.ContainerID &&
			((p.Slot >= 0 && it.Place.Slot == p.Slot) || (p.EquipSlot != "" && it.Place.EquipSlot == p.EquipSlot)) {
			return true, nil
		}
	}
	return false, nil
}

func (m *memStore) AccountOf(_ context.Context, characterID int64) (int64, error) {
	if m.fail == "AccountOf" {
		return 0, errInjected
	}
	return m.accounts[characterID], nil
}

var testNow = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

func memOp(root string) *Op {
	return &Op{RequestID: "req-" + root, RootEventID: root, BusinessType: "TEST", ConfigHash: "cfg", Character: 7,
		Account: 70, Now: testNow, IDs: id.NewSequence(1)}
}

func bag(slot int) Place { return InSlot(LocBag, 1, "BAG", slot, 7) }

func memStack(itemID, amount int64, slot int) Item {
	return Item{ID: itemID, Kind: KindStack, TemplateID: "mat_iron", Amount: amount, Binding: Unbound,
		Source: Source{Class: "NATURAL"}, RootEventID: "drop:d1", Place: bag(slot)}
}

func memSword(itemID int64, p Place) (Item, *Equipment) {
	return Item{ID: itemID, Kind: KindEquipment, TemplateID: "eq_sword", Amount: 1, Binding: Unbound,
			Source: Source{Class: "GM"}, RootEventID: "gm:case-1", Place: p},
		&Equipment{QualityID: "q_ling", AptitudeMicro: 1_000_000, Lineage: []int64{1, 2, 3}, VeinTaxRightRef: 9,
			RuleVersion: "v1", SeedBranch: "s"}
}

// mustCreate creates on m and fails the test on error.
func mustCreate(t interface {
	Helper()
	Fatalf(string, ...any)
}, m *memStore, it Item, eq *Equipment) Item {
	t.Helper()
	got, err := Create(context.Background(), m, memOp(it.RootEventID), it, eq)
	if err != nil {
		t.Fatalf("create %d: %v", it.ID, err)
	}
	return got
}

func (m *memStore) OwnerIsTest(_ context.Context, p Place) (bool, error) {
	if m.fail == "OwnerIsTest" {
		return false, errInjected
	}
	acct := p.OwnerAccount
	if p.OwnerChar != 0 {
		acct = m.accounts[p.OwnerChar]
	}
	if acct == 0 {
		return false, nil
	}
	m.testReads++
	return m.tests[acct], nil
}
