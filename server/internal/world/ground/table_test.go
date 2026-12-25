package ground

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

const (
	killed    = int64(1_000_000)
	ownerC    = int64(9)
	strangerC = int64(8)
)

func drop(id int64, owned bool) Drop {
	d := Drop{ID: id, Death: 77, ItemID: id + 1000, Kind: pb.DropKind_DROP_KIND_EQUIPMENT, TemplateID: "eq_x",
		QualityID: "fan", Amount: 1, Pos: geom.Pt{X: 1000, Y: 1000}, ExpiresAt: killed + 120_000,
		Owner: lootplan.Owner{Kind: lootplan.OwnerNone}}
	if owned {
		d.Owner = lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: ownerC}
		d.ProtectedUntil = killed + 10_000
	}
	return d
}

// Only the edges of 05_technology/02 §5.1 are taken: PLANNED → CREATED →
// PROTECTED → PUBLIC → PICKED | EXPIRED, PLANNED → CANCELLED, an ownerless
// drop CREATED → PUBLIC and the owner's pickup or an expiry straight from
// PROTECTED. Every other transition is refused.
func TestTransitionEdges(t *testing.T) {
	st := []lootplan.DropState{lootplan.StatePlanned, lootplan.StateCreated, lootplan.StateProtected, lootplan.StatePublic,
		lootplan.StatePicked, lootplan.StateExpired, lootplan.StateCancelled}
	allowed := map[[2]lootplan.DropState]bool{
		{lootplan.StatePlanned, lootplan.StateCreated}:   true,
		{lootplan.StatePlanned, lootplan.StateCancelled}: true,
		{lootplan.StateCreated, lootplan.StateProtected}: true,
		{lootplan.StateCreated, lootplan.StatePublic}:    true,
		{lootplan.StateProtected, lootplan.StatePublic}:  true,
		{lootplan.StateProtected, lootplan.StatePicked}:  true,
		{lootplan.StateProtected, lootplan.StateExpired}: true,
		{lootplan.StatePublic, lootplan.StatePicked}:     true,
		{lootplan.StatePublic, lootplan.StateExpired}:    true,
	}
	for _, from := range st {
		for _, to := range st {
			want := allowed[[2]lootplan.DropState{from, to}]
			if got := Allowed(from, to); got != want {
				t.Errorf("%s -> %s allowed = %v, want %v", from, to, got, want)
			}
		}
	}
	tb := NewTable()
	if err := tb.Plan(drop(1, true)); err != nil {
		t.Fatal(err)
	}
	if err := tb.Close(1, lootplan.StatePicked, killed); !errors.Is(err, ErrTransition) {
		t.Fatalf("PLANNED -> PICKED: %v", err)
	}
	if err := tb.Commit(1, killed); err != nil {
		t.Fatal(err)
	}
	if err := tb.Cancel(1); !errors.Is(err, ErrTransition) {
		t.Fatalf("PROTECTED -> CANCELLED: %v", err)
	}
}

// A committed drop with an owner is PROTECTED until protected_until, then
// PUBLIC (no transaction: the loop only flips its state); an ownerless one
// is PUBLIC at once. Planned drops are invisible until committed.
func TestCommitProtectionAndPublic(t *testing.T) {
	tb := NewTable()
	_ = tb.Plan(drop(1, true))
	_ = tb.Plan(drop(2, false))
	if n := tb.Len(); n != 0 {
		t.Fatalf("%d planned drops visible", n)
	}
	_ = tb.Commit(1, killed)
	_ = tb.Commit(2, killed)
	d1, _ := tb.Get(1)
	d2, _ := tb.Get(2)
	if d1.State != lootplan.StateProtected || d2.State != lootplan.StatePublic {
		t.Fatalf("states %s %s", d1.State, d2.State)
	}
	changed, _ := tb.TakeChanges()
	if len(changed) != 2 {
		t.Fatalf("spawn changes %v", changed)
	}
	tb.Advance(killed + 9_999)
	if d1.State != lootplan.StateProtected {
		t.Fatal("public before protected_until")
	}
	tb.Advance(killed + 10_000)
	if d1.State != lootplan.StatePublic {
		t.Fatal("still protected at protected_until")
	}
	if changed, _ := tb.TakeChanges(); len(changed) != 1 || changed[0] != 1 {
		t.Fatalf("publish changes %v", changed)
	}
}

// Protection: during the window only the owner may pick; after it anyone.
func TestPickableBy(t *testing.T) {
	tb := NewTable()
	_ = tb.Plan(drop(1, true))
	_ = tb.Commit(1, killed)
	d, _ := tb.Get(1)
	if !d.PickableBy(ownerC, killed+1) || d.PickableBy(strangerC, killed+1) {
		t.Fatal("protection window")
	}
	if !d.PickableBy(strangerC, killed+10_000) {
		t.Fatal("public drop refused to a stranger")
	}
}

// A refused settlement cancels its planned drops without a removal notice:
// the client never saw them.
func TestCancelIsSilent(t *testing.T) {
	tb := NewTable()
	_ = tb.Plan(drop(1, true))
	if err := tb.Cancel(1); err != nil {
		t.Fatal(err)
	}
	changed, removed := tb.TakeChanges()
	if len(changed) != 0 || len(removed) != 0 {
		t.Fatalf("cancel announced: %v %v", changed, removed)
	}
	if _, ok := tb.Get(1); ok {
		t.Fatal("cancelled drop still in the table")
	}
}

// Equipment and materials expire at their own ground expiry; the loop asks
// for the expiry once and again after the retry time when unanswered.
func TestExpiryDueOncePerDrop(t *testing.T) {
	tb := NewTable()
	eq := drop(1, false)
	mat := drop(2, false)
	mat.Kind, mat.ExpiresAt = pb.DropKind_DROP_KIND_MATERIAL, killed+60_000
	_ = tb.Plan(eq)
	_ = tb.Plan(mat)
	_ = tb.Commit(1, killed)
	_ = tb.Commit(2, killed)
	if due := tb.Advance(killed + 59_999); len(due) != 0 {
		t.Fatalf("due early %v", due)
	}
	if due := tb.Advance(killed + 60_000); len(due) != 1 || due[0] != 2 {
		t.Fatalf("material due %v", due)
	}
	if due := tb.Advance(killed + 60_050); len(due) != 0 {
		t.Fatalf("expiry asked twice %v", due)
	}
	tb.ExpiryUnanswered(2, killed+61_000)
	if due := tb.Advance(killed + 60_100); len(due) != 0 {
		t.Fatalf("retried before retry time %v", due)
	}
	if due := tb.Advance(killed + 61_000); len(due) != 1 {
		t.Fatalf("no retry %v", due)
	}
	if due := tb.Advance(killed + 120_000); len(due) != 1 || due[0] != 1 {
		t.Fatalf("equipment due %v", due)
	}
}

// Closing is terminal and one-way: a drop picked cannot also expire; the
// closed drop leaves the table with its reason and stays known as a
// tombstone until its ground expiry (a retried pickup is still answered by
// the kernel).
func TestCloseOnlyOnce(t *testing.T) {
	tb := NewTable()
	_ = tb.Plan(drop(1, false))
	_ = tb.Commit(1, killed)
	tb.TakeChanges()
	if err := tb.Close(1, lootplan.StatePicked, killed+5); err != nil {
		t.Fatal(err)
	}
	if err := tb.Close(1, lootplan.StateExpired, killed+6); !errors.Is(err, ErrUnknown) {
		t.Fatalf("second close: %v", err)
	}
	_, removed := tb.TakeChanges()
	if len(removed) != 1 || removed[0].Reason != pb.GroundDropRemoveReason_GROUND_DROP_REMOVE_REASON_PICKED {
		t.Fatalf("removed %v", removed)
	}
	if !tb.Closed(1) {
		t.Fatal("no tombstone")
	}
	tb.Advance(killed + 120_000)
	if tb.Closed(1) {
		t.Fatal("tombstone kept past the ground expiry")
	}
}

// One pickup in flight per drop.
func TestOnePickupInFlight(t *testing.T) {
	tb := NewTable()
	_ = tb.Plan(drop(1, false))
	_ = tb.Commit(1, killed)
	if !tb.BeginPick(1, ownerC) || tb.BeginPick(1, strangerC) {
		t.Fatal("two pickups in flight")
	}
	tb.EndPick(1)
	if !tb.BeginPick(1, strangerC) {
		t.Fatal("not released")
	}
}

// Restored drops come back in their stored state; a protected one whose
// window passed is public.
func TestRestore(t *testing.T) {
	tb := NewTable()
	d := drop(1, true)
	d.State = lootplan.StateProtected
	if err := tb.Restore(d, killed+20_000); err != nil {
		t.Fatal(err)
	}
	got, ok := tb.Get(1)
	if !ok || got.State != lootplan.StatePublic {
		t.Fatalf("restored %+v", got)
	}
	if err := tb.Restore(d, killed+20_000); err != nil {
		t.Fatal("restoring twice must be a no-op")
	}
	bad := drop(2, false)
	bad.State = lootplan.StatePicked
	if err := tb.Restore(bad, killed); !errors.Is(err, ErrTransition) {
		t.Fatalf("restored a closed drop: %v", err)
	}
}

// A drop protected for its whole ground life (the tutorial weapon,
// ISS-331: protected_until = expires_at) never turns PUBLIC: when its
// expiry is due it is handed to the expiry (the kernel claims it for its
// owner) while still PROTECTED, and nobody else may pick it meanwhile. A
// restored one past its expiry stays PROTECTED too.
func TestOwnerOnlyDropNeverTurnsPublic(t *testing.T) {
	d := drop(1, true)
	d.ProtectedUntil = d.ExpiresAt
	tb := NewTable()
	if err := tb.Plan(d); err != nil {
		t.Fatal(err)
	}
	if err := tb.Commit(1, killed); err != nil {
		t.Fatal(err)
	}
	tb.TakeChanges()
	due := tb.Advance(d.ExpiresAt)
	got, _ := tb.Get(1)
	if len(due) != 1 || got.State != lootplan.StateProtected {
		t.Fatalf("at expiry: due %v state %s", due, got.State)
	}
	if changed, _ := tb.TakeChanges(); len(changed) != 0 {
		t.Fatalf("announced %v", changed)
	}
	if got.PickableBy(strangerC, d.ExpiresAt) || !got.PickableBy(ownerC, d.ExpiresAt) {
		t.Fatal("pickable by a stranger at its expiry, or not by its owner")
	}
	rt := NewTable()
	d.State = lootplan.StateProtected
	if err := rt.Restore(d, d.ExpiresAt+1); err != nil {
		t.Fatal(err)
	}
	if r, _ := rt.Get(1); r.State != lootplan.StateProtected {
		t.Fatalf("restored as %s", r.State)
	}
}
