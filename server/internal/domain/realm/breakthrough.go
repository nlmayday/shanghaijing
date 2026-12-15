package realm

import (
	"context"
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/progressdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// The breakthrough command (REALM_BREAKTHROUGH, P2 temporary entry): the
// character at a major-realm boundary with full cultivation moves into the
// next realm's first node, in the command's transaction under the
// character lock. The same transaction adds the breakthrough capacity of
// the bag and the character warehouse once per breakthrough node
// (BASE-B12, DEC-2026-024; breakthrough_bonus_applied) and records the
// arrival. It depends on nobody but the character (FR-REALM-002): the
// only inputs are its progress, the configuration and the switch.
//
// P2-B09b (ISS-308, 总指挥 2026-12-15): the spent cultivation is a negative
// cultivation entry in the same transaction (spend); the arrival event
// carries the account's test mark; the world refuses the command while the
// character is dead or in combat before it gets here (world/scene).

// Eligibility decides whether a character at a boundary may break through.
//
// P2 injects FullCultivation: full cultivation is enough (the temporary
// entry, P2 README 明确不做). P3 replaces it with the trial qualification
// (02_requirements/06 §2, §8; 25 §4.1): passing the realm trial or the
// field tribulation, checked in the same transaction.
type Eligibility interface {
	Eligible(ctx context.Context, q tx.Querier, character int64, pr rrealm.Progress) (bool, error)
}

// FullCultivation is the P2 eligibility: the boundary's requirement is met.
type FullCultivation struct{ Params rrealm.Params }

// Eligible implements Eligibility.
func (f FullCultivation) Eligible(_ context.Context, _ tx.Querier, _ int64, pr rrealm.Progress) (bool, error) {
	return rrealm.Ready(f.Params, pr), nil
}

// Capacities is the free capacity of a container kind at a node
// (domain/inventory Rules.Capacity).
type Capacities interface {
	Capacity(kind string, node int) int
}

// growKinds are the containers that grow with breakthroughs (15 §6.1, §7).
var growKinds = []pb.ContainerKind{pb.ContainerKind_CONTAINER_KIND_BAG, pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE}

// The breakthrough's cultivation entry (P2-B09b, ISS-308②; 00038): the
// business and the source class of the negative entry.
const (
	SpendBusiness = "BREAKTHROUGH"
	SpendClass    = "SINK"
)

// SpendSource is the source of the spend's progress.cultivation.changed
// (P2-B09c; not a grant source, so not in rules/realm's sources).
const SpendSource rrealm.CultivationSource = "BREAKTHROUGH"

// breakthroughCodes are the refusals of REALM_BREAKTHROUGH.
var breakthroughCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_REALM_BREAKTHROUGH_DISABLED,
	pb.ErrorCode_ERROR_CODE_REALM_CULTIVATION_INSUFFICIENT, pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION}

// Deps are the breakthrough handler's collaborators.
type Deps struct {
	Rules       Rules
	Eligibility Eligibility // nil: FullCultivation
	Capacities  Capacities
	Tests       TestAccounts
}

// Register adds REALM_BREAKTHROUGH to reg.
func Register(reg *tx.Registry, d Deps) error {
	if d.Capacities == nil || d.Tests == nil || len(d.Rules.Params.Nodes) == 0 {
		return errors.New("realm: Register needs the rules, the capacities and the test accounts")
	}
	if d.Eligibility == nil {
		d.Eligibility = FullCultivation{Params: d.Rules.Params}
	}
	h := breakthroughHandler{d: d}
	return reg.Register(tx.Handler{Operation: pb.AssetOperation_ASSET_OPERATION_REALM_BREAKTHROUGH,
		Scope: tx.ScopeCharacter, Locks: characterLock, Events: []string{EventCultivationChanged, EventNodeReached},
		Codes: breakthroughCodes, Run: h.run})
}

func characterLock(c tx.Command) ([]tx.LockKey, error) {
	return []tx.LockKey{{Type: tx.ResCharacter, ID: c.Actor}}, nil
}

type breakthroughHandler struct{ d Deps }

func (h breakthroughHandler) run(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetRealmBreakthrough()
	if b == nil {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	r := h.d.Rules
	row, err := progressdb.Lock(ctx, w.Tx, w.Cmd.Actor, w.Now)
	if err != nil {
		return tx.Outcome{}, err
	}
	cur, err := rrealm.Settle(r.Params, rrealm.Progress{Node: build.Node(row.Node), Cultivation: row.Cultivation})
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("realm: settle %d: %w", w.Cmd.Actor, err)
	}
	if code, err := h.refusal(ctx, w, cur.Progress, build.Node(b.GetTargetNode())); code != 0 || err != nil {
		return tx.Reject(code), err
	}
	next, err := rrealm.Breakthrough(r.Params, cur.Progress)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("realm: breakthrough %d: %w", w.Cmd.Actor, err)
	}
	if _, err := progressdb.Save(ctx, w.Tx, w.Cmd.Actor, int(next.Node), next.Cultivation, w.Now); err != nil {
		return tx.Outcome{}, err
	}
	spent, err := settleAndSpend(ctx, w, cur, next.Progress)
	if err != nil {
		return tx.Outcome{}, err
	}
	test, err := h.d.Tests.IsTestAccount(ctx, w.Cmd.Account)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("realm: test mark of account %d: %w", w.Cmd.Account, err)
	}
	spent.Account, spent.TestMarked = w.Cmd.Account, test
	w.Emit(spent)
	if err := h.arrive(ctx, w, cur.Reached, next.Reached, test); err != nil {
		return tx.Outcome{}, err
	}
	if err := h.grow(ctx, w, next.Node); err != nil {
		return tx.Outcome{}, err
	}
	v, err := assetview.Containers(ctx, w.Tx, w.Cmd.Actor, w.Cmd.Account, growKinds)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("realm: views: %w", err)
	}
	return tx.Success(v), nil
}

// refusal checks the client's target, the switch and the eligibility, in
// that order.
func (h breakthroughHandler) refusal(ctx context.Context, w *tx.Work, cur rrealm.Progress, target build.Node) (pb.ErrorCode, error) {
	r := h.d.Rules
	switch {
	case target != cur.Node+1:
		return pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION, nil
	case !rrealm.Boundary(r.Params, cur.Node):
		return pb.ErrorCode_ERROR_CODE_REALM_CULTIVATION_INSUFFICIENT, nil
	case !r.Open(cur.Node):
		return pb.ErrorCode_ERROR_CODE_REALM_BREAKTHROUGH_DISABLED, nil
	}
	ok, err := h.d.Eligibility.Eligible(ctx, w.Tx, w.Cmd.Actor, cur)
	if err != nil {
		return 0, fmt.Errorf("realm: eligibility of %d: %w", w.Cmd.Actor, err)
	}
	if !ok || !rrealm.Ready(r.Params, cur) {
		return pb.ErrorCode_ERROR_CODE_REALM_CULTIVATION_INSUFFICIENT, nil
	}
	return 0, nil
}

// settleAndSpend writes the entries of a breakthrough from the settled
// cur: the cut of a threshold resettle, if any (ADJUST, P2-B09c a)), then
// the spend.
func settleAndSpend(ctx context.Context, w *tx.Work, cur rrealm.Settled, to rrealm.Progress) (telemetry.Event, error) {
	if err := adjust(ctx, w.Tx, adjustment{entryID: int64(w.IDs.Next()), character: w.Cmd.Actor, settled: cur,
		business: w.Cmd.RequestID, root: w.RootEventID, configHash: w.ConfigHash, at: w.Now}); err != nil {
		return telemetry.Event{}, err
	}
	return spend(ctx, w, cur.Progress, to)
}

// spend writes the breakthrough's cultivation entry (ISS-308②): the
// boundary's cultivation leaves as a negative entry, so the ledger's sum
// stays the cultivation held (persist README §8.10.6). Nothing caps a
// spend, so it offers its own amount (P2-B09c). It returns the entry's
// progress.cultivation.changed with source BREAKTHROUGH (P2-B09c, 总指挥
// 2026-12-15; awaiting design review in ISS-282); the caller adds the
// account's test mark and emits it.
func spend(ctx context.Context, w *tx.Work, from, to rrealm.Progress) (telemetry.Event, error) {
	amount := to.Cultivation - from.Cultivation
	if err := progressdb.InsertEntry(ctx, w.Tx, progressdb.Entry{EntryID: int64(w.IDs.Next()), CharacterID: w.Cmd.Actor,
		Amount: amount, OfferedAmount: amount, Multipliers: []byte(`{}`), Before: from.Cultivation,
		After: to.Cultivation, NodeBefore: int(from.Node), NodeAfter: int(to.Node), BusinessType: SpendBusiness,
		BusinessID: w.Cmd.RequestID, Leg: fmt.Sprintf("char:%d:breakthrough", w.Cmd.Actor), SourceClass: SpendClass,
		RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID, ConfigHash: w.ConfigHash, CreatedAt: w.Now}); err != nil {
		return telemetry.Event{}, err
	}
	return cultivationEvent(Posted{Entry: Entry{CharacterID: w.Cmd.Actor, Amount: amount, Source: SpendSource,
		RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID, CreatedAt: w.Now}, Offered: amount,
		Before: from.Cultivation, After: to.Cultivation, NodeBefore: from.Node, NodeAfter: to.Node}), nil
}

// arrive records the arrivals of a resettle before the breakthrough and of
// the breakthrough itself, emitting one event per first arrival with the
// account's test mark (ISS-285: read by account, not from the world).
func (h breakthroughHandler) arrive(ctx context.Context, w *tx.Work, resettled, broke []build.Node, test bool) error {
	for _, step := range []struct {
		cause string
		nodes []build.Node
	}{{CauseResettle, resettled}, {CauseBreakthrough, broke}} {
		a := arrival{character: w.Cmd.Actor, at: w.Now, cause: step.cause, request: w.Cmd.RequestID, root: w.RootEventID}
		first, err := h.d.Rules.reach(ctx, w.Tx, a, step.nodes)
		if err != nil {
			return err
		}
		for _, n := range first {
			ev := a.event(n)
			ev.Account, ev.TestMarked = w.Cmd.Account, test
			w.Emit(ev)
		}
	}
	return nil
}

// grow adds node's breakthrough capacity to the bag and the character
// warehouse, once per node: the free capacity at node minus the one just
// below it (so the free maximum still holds).
func (h breakthroughHandler) grow(ctx context.Context, w *tx.Work, node build.Node) error {
	first, err := progressdb.MarkBonus(ctx, w.Tx, w.Cmd.Actor, int(node))
	if err != nil || !first {
		return err
	}
	for _, k := range growKinds {
		kind := kindName(k)
		delta := h.d.Capacities.Capacity(kind, int(node)) - h.d.Capacities.Capacity(kind, int(node)-1)
		if delta <= 0 {
			continue
		}
		if _, err := progressdb.GrowContainer(ctx, w.Tx, w.Cmd.Actor, kind, delta, w.Now); err != nil {
			return err
		}
	}
	return nil
}

func kindName(k pb.ContainerKind) string {
	return k.String()[len("CONTAINER_KIND_"):]
}
