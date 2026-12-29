// Package ground is a map loop's ground drop state machine (P2-A13;
// 05_technology/02 §5.1; world/loot/CONTRACT.md §5): the drops of the
// map instance, their protection and expiry timers, the pickups in flight
// and what each player has been shown. It does no IO and runs on the map
// loop only; the transactions (pickup, expiry) run outside the loop and
// their outcomes come back as calls on the table.
package ground

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

var (
	// ErrTransition: the state machine has no such edge.
	ErrTransition = errors.New("ground: transition not allowed")
	// ErrUnknown: no drop of that ID is on this table (or it is closed).
	ErrUnknown = errors.New("ground: unknown drop")
)

// edges are the transitions of 05_technology/02 §5.1 the loop takes:
// the chain PLANNED → CREATED → PROTECTED → PUBLIC → PICKED | EXPIRED, a
// rolled back settlement PLANNED → CANCELLED, an ownerless drop CREATED →
// PUBLIC (no protection, CONTRACT.md §5), and the owner's pickup or the
// expiry of a drop that is still PROTECTED.
var edges = map[lootplan.DropState][]lootplan.DropState{
	lootplan.StatePlanned:   {lootplan.StateCreated, lootplan.StateCancelled},
	lootplan.StateCreated:   {lootplan.StateProtected, lootplan.StatePublic},
	lootplan.StateProtected: {lootplan.StatePublic, lootplan.StatePicked, lootplan.StateExpired},
	lootplan.StatePublic:    {lootplan.StatePicked, lootplan.StateExpired},
}

// Allowed reports whether from → to is an edge of the state machine.
func Allowed(from, to lootplan.DropState) bool { return slices.Contains(edges[from], to) }

// Drop is a ground drop as the loop holds it. Times are absolute server
// Unix milliseconds.
type Drop struct {
	ID          int64
	Death       lootplan.DeathEventID
	ItemID      int64
	Kind        pb.DropKind
	TemplateID  string
	NameKey     string
	IconAssetID string
	QualityID   string
	Amount      int64
	Bound       bool
	Pos         geom.Pt
	Owner       lootplan.Owner
	State       lootplan.DropState
	// ProtectedUntil is 0 without protection.
	ProtectedUntil int64
	ExpiresAt      int64
	HighValue      bool
	SourceEntity   uint64
}

// Live reports a drop on the ground (PROTECTED or PUBLIC).
func (d *Drop) Live() bool {
	return d.State == lootplan.StateProtected || d.State == lootplan.StatePublic
}

// PickableBy reports whether character c may pick the drop at now as far
// as the protection goes (10 §12): the owner during the window, anyone
// after it. Party owners arrive with parties (P4): until then a party
// drop is nobody's during its window.
func (d *Drop) PickableBy(c int64, now int64) bool {
	if !d.OwnerOnly() && (d.ProtectedUntil == 0 || now >= d.ProtectedUntil) {
		return true
	}
	return d.Owner.Kind == lootplan.OwnerCharacter && d.Owner.CharacterID == c
}

// OwnerOnly reports a drop protected for its whole ground life (the
// tutorial weapon, ISS-331: protected_until = expires_at): it never turns
// PUBLIC; at its expiry the kernel claims it for its owner.
func (d *Drop) OwnerOnly() bool { return d.ProtectedUntil != 0 && d.ProtectedUntil >= d.ExpiresAt }

// publicAt reports whether a PROTECTED drop turns PUBLIC at now.
func (d *Drop) publicAt(now int64) bool {
	return d.State == lootplan.StateProtected && now >= d.ProtectedUntil && !d.OwnerOnly()
}

// Removed is a drop that left the ground this tick and why.
type Removed struct {
	ID     int64
	Reason pb.GroundDropRemoveReason
}

type entry struct {
	d Drop
	// picker is the character whose pickup is in flight, 0 for none.
	picker int64
	// expiring: an expiry is in flight; retryAt: not before this time (in
	// flight: its outcome deadline, with an expiry wait).
	expiring bool
	retryAt  int64
}

// Table is the map instance's ground drops.
type Table struct {
	drops map[int64]*entry
	ids   []int64 // drops in ID order (deterministic iteration)
	// tombs are closed drops by ID with their ground expiry: a retried
	// pickup of a drop picked here is still handed to the kernel, which
	// answers it from its stored result.
	tombs   map[int64]int64
	changed []int64
	removed []Removed
	due     []int64
	// expiryWait: an expiry handed out whose outcome has not come back
	// after this long is asked again (asset_tx.loop_outcome_timeout_ms;
	// ISS-394). 0 waits forever.
	expiryWait int64
}

// NewTable returns an empty table.
func NewTable() *Table {
	return &Table{drops: map[int64]*entry{}, tombs: map[int64]int64{}}
}

// WithExpiryWait sets the wait for an expiry outcome before the expiry is
// asked again; 0 waits forever. Call it before the table is used; it
// returns t.
func (t *Table) WithExpiryWait(ms int64) *Table {
	t.expiryWait = ms
	return t
}

// Len is the number of drops on the ground (planned ones excluded).
func (t *Table) Len() int {
	n := 0
	for _, e := range t.drops {
		if e.d.Live() {
			n++
		}
	}
	return n
}

// Get returns a drop on the ground.
func (t *Table) Get(id int64) (*Drop, bool) {
	e := t.drops[id]
	if e == nil || !e.d.Live() {
		return nil, false
	}
	return &e.d, true
}

// Each calls fn for every drop on the ground in ID order.
func (t *Table) Each(fn func(*Drop)) {
	for _, id := range t.ids {
		if e := t.drops[id]; e.d.Live() {
			fn(&e.d)
		}
	}
}

// Closed reports a drop closed on this table whose ground expiry is
// still ahead.
func (t *Table) Closed(id int64) bool { _, ok := t.tombs[id]; return ok }

// Plan records a drop of a plan waiting for its settlement (PLANNED,
// invisible). A drop already known is left as it is (a resubmitted plan).
func (t *Table) Plan(d Drop) error {
	if _, ok := t.drops[d.ID]; ok || t.Closed(d.ID) {
		return nil
	}
	d.State = lootplan.StatePlanned
	t.insert(d)
	return nil
}

// Commit puts a planned drop on the ground once its settlement committed:
// CREATED, then PROTECTED, or PUBLIC without an owner or a window left.
func (t *Table) Commit(id int64, now int64) error {
	e := t.drops[id]
	if e == nil {
		return fmt.Errorf("%w: %d", ErrUnknown, id)
	}
	if e.d.Live() {
		return nil // a replayed settlement
	}
	if err := t.move(e, lootplan.StateCreated); err != nil {
		return err
	}
	next := lootplan.StatePublic
	if e.d.Owner.Kind != lootplan.OwnerNone && e.d.ProtectedUntil > now {
		next = lootplan.StateProtected
	}
	if err := t.move(e, next); err != nil {
		return err
	}
	t.changed = append(t.changed, id)
	return nil
}

// Cancel drops a planned drop whose settlement was refused (CANCELLED):
// nobody saw it, so nothing is announced.
func (t *Table) Cancel(id int64) error {
	e := t.drops[id]
	if e == nil {
		return fmt.Errorf("%w: %d", ErrUnknown, id)
	}
	if err := t.move(e, lootplan.StateCancelled); err != nil {
		return err
	}
	t.delete(id)
	return nil
}

// Restore puts back a drop loaded from the database (a restarting loop):
// PROTECTED or PUBLIC as stored, PUBLIC once its window passed. A drop
// already on the table is left as it is.
func (t *Table) Restore(d Drop, now int64) error {
	if !d.Live() {
		return fmt.Errorf("%w: restore %d in %s", ErrTransition, d.ID, d.State)
	}
	if _, ok := t.drops[d.ID]; ok || t.Closed(d.ID) {
		return nil
	}
	if d.publicAt(now) {
		d.State = lootplan.StatePublic
	}
	t.insert(d)
	t.changed = append(t.changed, d.ID)
	return nil
}

// Close ends a drop on the ground as PICKED or EXPIRED: it leaves the
// table with its removal reason and is kept as a tombstone until its
// ground expiry.
func (t *Table) Close(id int64, to lootplan.DropState, now int64) error {
	e := t.drops[id]
	if e == nil || !e.d.Live() && e.d.State != lootplan.StatePlanned {
		return fmt.Errorf("%w: %d", ErrUnknown, id)
	}
	if err := t.move(e, to); err != nil {
		return err
	}
	reason := pb.GroundDropRemoveReason_GROUND_DROP_REMOVE_REASON_EXPIRED
	if to == lootplan.StatePicked {
		reason = pb.GroundDropRemoveReason_GROUND_DROP_REMOVE_REASON_PICKED
	}
	t.removed = append(t.removed, Removed{ID: id, Reason: reason})
	if e.d.ExpiresAt > now {
		t.tombs[id] = e.d.ExpiresAt
	}
	t.delete(id)
	return nil
}

// Advance runs the timers at now: drops whose protection ended turn
// PUBLIC (announced), tombstones past their expiry are forgotten, and the
// drops whose ground expiry is due and not already being expired are
// returned (marked in flight). The slice is reused by the next call.
func (t *Table) Advance(now int64) []int64 {
	t.due = t.due[:0]
	for _, id := range t.ids {
		e := t.drops[id]
		if !e.d.Live() {
			continue
		}
		if e.d.publicAt(now) {
			e.d.State = lootplan.StatePublic
			t.changed = append(t.changed, id)
		}
		if now >= e.d.ExpiresAt && now >= e.retryAt && (!e.expiring || t.expiryWait > 0) {
			e.expiring = true
			if t.expiryWait > 0 {
				e.retryAt = now + t.expiryWait
			}
			t.due = append(t.due, id)
		}
	}
	for id, exp := range t.tombs {
		if now >= exp {
			delete(t.tombs, id)
		}
	}
	return t.due
}

// ExpiryUnanswered clears the expiry in flight of a drop that is still on
// the ground (outcome unknown, or the kernel saw it not yet due); it is
// asked again at retryAt.
func (t *Table) ExpiryUnanswered(id int64, retryAt int64) {
	if e := t.drops[id]; e != nil {
		e.expiring, e.retryAt = false, retryAt
	}
}

// BeginPick marks character c's pickup of a drop in flight; false when
// another pickup of it is in flight or it is not on the ground.
func (t *Table) BeginPick(id int64, c int64) bool {
	e := t.drops[id]
	if e == nil || !e.d.Live() || e.picker != 0 {
		return false
	}
	e.picker = c
	return true
}

// EndPick clears a drop's pickup in flight.
func (t *Table) EndPick(id int64) {
	if e := t.drops[id]; e != nil {
		e.picker = 0
	}
}

// TakeChanges returns the drops spawned or changed and the drops removed
// since the last call. The slices are valid until the table changes again.
func (t *Table) TakeChanges() (changed []int64, removed []Removed) {
	changed, removed = t.changed, t.removed
	t.changed, t.removed = t.changed[:0], t.removed[:0]
	return changed, removed
}

func (t *Table) move(e *entry, to lootplan.DropState) error {
	if !Allowed(e.d.State, to) {
		return fmt.Errorf("%w: drop %d %s -> %s", ErrTransition, e.d.ID, e.d.State, to)
	}
	e.d.State = to
	return nil
}

func (t *Table) insert(d Drop) {
	t.drops[d.ID] = &entry{d: d}
	i, _ := slices.BinarySearch(t.ids, d.ID)
	t.ids = slices.Insert(t.ids, i, d.ID)
}

func (t *Table) delete(id int64) {
	delete(t.drops, id)
	if i, ok := slices.BinarySearch(t.ids, id); ok {
		t.ids = slices.Delete(t.ids, i, i+1)
	}
}
