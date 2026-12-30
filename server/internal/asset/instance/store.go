package instance

import (
	"context"
	"time"
)

// Store is the transaction the primitives work in: one asset command's
// open database transaction (persist/itemdb implements it over pgx.Tx). It
// never commits; the caller commits after every primitive succeeded, or
// rolls back on the first error (05_technology/02 §1).
type Store interface {
	// Lock takes row locks on the instances in ascending ID order and
	// returns them; a missing ID is ErrNotFound and a stored location this
	// code does not know is ErrUnknownLocation (TX-014).
	Lock(ctx context.Context, ids ...int64) (map[int64]Item, error)
	// Insert adds a new instance row at version 0.
	Insert(ctx context.Context, it Item, now time.Time) error
	// InsertEquipment adds the generation input of an equipment instance.
	InsertEquipment(ctx context.Context, itemID int64, e Equipment) error
	// Update writes amount and place of an instance still at version old
	// and bumps its version; a lost slot race is ErrSlotInvalid.
	Update(ctx context.Context, it Item, old int64, now time.Time) error
	// Ledger appends one item_events row.
	Ledger(ctx context.Context, row LedgerRow) error
	// Containers locks the containers in ascending ID order, bumps their
	// version (ContainerView.version) and returns them; a missing one is
	// left out of the map.
	Containers(ctx context.Context, ids []int64, now time.Time) (map[int64]Container, error)
	// SlotTaken reports whether an instance other than self occupies the
	// place's grid slot or equip slot.
	SlotTaken(ctx context.Context, self int64, p Place) (bool, error)
	// AccountOf returns a character's account; 0 when there is none.
	AccountOf(ctx context.Context, characterID int64) (int64, error)
	// OwnerIsTest reports whether the place's owner, a character or an
	// account, belongs to a test account (accounts.is_test, P2-B17); false
	// for an ownerless place. It reads each account at most once per
	// transaction (ISS-407).
	OwnerIsTest(ctx context.Context, p Place) (bool, error)
}

// Container is one locked container row.
type Container struct {
	ID           int64
	Kind         string
	OwnerChar    int64
	OwnerAccount int64
	Capacity     int
}

// LedgerRow is one item_events row (persist README §8.10.2).
type LedgerRow struct {
	EventID      int64
	ItemID       int64
	Seq          int16
	Type         string // CREATED, MOVED, SPLIT, MERGED, CONSUMED, DESTROYED
	From         *Place // nil for CREATED
	To           Place
	AmountBefore int64
	AmountAfter  int64
	RequestID    string
	RootEventID  string
	BusinessType string
	BusinessID   string
	Reason       string // empty: NULL (00026; only refunds write one)
	ConfigHash   string
	CreatedAt    time.Time
}

// lockOne locks an instance and checks the caller's expected version. A
// stale version is a *VersionError carrying the current summary.
func lockOne(ctx context.Context, st Store, itemID, expected int64) (Item, error) {
	got, err := st.Lock(ctx, itemID)
	if err != nil {
		return Item{}, err
	}
	return checkVersion(got[itemID], expected)
}

func checkVersion(it Item, expected int64) (Item, error) {
	if it.Version != expected {
		return it, &VersionError{Expected: expected, Current: it}
	}
	return it, nil
}

// update writes the new state of cur and returns it at the next version.
func update(ctx context.Context, st Store, next Item, old int64, now time.Time) (Item, error) {
	if err := st.Update(ctx, next, old, now); err != nil {
		return Item{}, err
	}
	next.Version = old + 1
	return next, nil
}
