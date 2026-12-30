package realm

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist/progressdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Events of the domain (06_data/03 §7; telemetry/events.yaml).
const (
	EventCultivationChanged = "progress.cultivation.changed"
	EventNodeReached        = "progress.node.reached"
)

// Causes of a node arrival (progress.node.reached cause).
const (
	CauseCultivation  = "CULTIVATION"  // a cultivation entry filled a minor node
	CauseBreakthrough = "BREAKTHROUGH" // the breakthrough command
	CauseResettle     = "RESETTLE"     // a lowered threshold settled again
)

// ErrBadEntry marks an entry the domain refuses before writing.
var ErrBadEntry = errors.New("realm: bad cultivation entry")

// Entry is one cultivation grant to post: where it comes from and its
// amount split into the base and the multiplier zones (02_requirements/00
// §3.3; every zone is 1 in P2, so Amount = BaseAmount and Multipliers is
// {}). Source is the cultivation source of the event (KILL, QUEST, ...);
// BudgetAccount the budget account of the entry ("" for none).
type Entry struct {
	EntryID       int64
	CharacterID   int64
	Amount        int64
	BaseAmount    int64
	Multipliers   []byte
	BudgetAccount string
	Source        rrealm.CultivationSource
	BusinessType  string
	BusinessID    string
	Leg           string
	SourceClass   string
	RequestID     string
	RootEventID   string
	ConfigHash    string
	CreatedAt     time.Time
}

func (e Entry) check() error {
	switch {
	case e.Amount <= 0 || e.BaseAmount < 0 || e.CharacterID <= 0:
		return fmt.Errorf("%w: character %d amount %d base %d", ErrBadEntry, e.CharacterID, e.Amount, e.BaseAmount)
	case e.Source != rrealm.SourceKill && e.Source != rrealm.SourceQuest:
		return fmt.Errorf("%w: source %q (P2 posts kill and quest cultivation)", ErrBadEntry, e.Source)
	case len(e.Multipliers) == 0:
		return fmt.Errorf("%w: no multipliers", ErrBadEntry)
	}
	return nil
}

// Posted is a written entry: the character's cultivation and node before
// and after it, the new progress version, the nodes it reached for the
// first time, and the events to emit after the commit (Account and
// TestMarked are the caller's to fill). Amount is what reached the
// character and Offered the entry's amount before a boundary or the last
// node cut it (P2-B09c, 总指挥 2026-12-15: offered_amount).
type Posted struct {
	Entry
	Offered               int64
	Before, After         int64
	NodeBefore, NodeAfter build.Node
	Version               int64
	Reached               []build.Node
	Events                []telemetry.Event
}

// Credit posts one cultivation entry inside q's transaction: it locks the
// character's progress (creating it at node 1), adds the amount, advances
// minor nodes by the configured thresholds (rules/realm.Credit), writes the
// entry and records the first arrival at every node reached. Callers
// posting for several characters call it in ascending character order.
func (r Rules) Credit(ctx context.Context, q progressdb.Querier, e Entry) (Posted, error) {
	if err := e.check(); err != nil {
		return Posted{}, err
	}
	p, err := r.credit(ctx, q, e)
	if err != nil {
		return Posted{}, err
	}
	p.Events = append([]telemetry.Event{cultivationEvent(p)}, p.Events...)
	return p, nil
}

// sourceClassTest is the source class of a GM test cultivation entry.
const sourceClassTest = "TEST"

// SourceGMTest is the progress.cultivation.changed source of a GM test
// grant (总指挥 2026-12-30, CFG-X-EVENT-SOURCE: no cultivation change goes
// unseen in telemetry). Like BREAKTHROUGH it is an event source only, not
// a row of the cultivation source catalogue; the entry itself keeps no
// source (source class TEST says where it came from).
const SourceGMTest rrealm.CultivationSource = "GM_TEST"

// CreditTest posts a GM test cultivation grant (P2-D09) like Credit: the
// same thresholds, boundaries and arrivals, an entry with source class
// TEST and no budget account. It emits progress.cultivation.changed with
// source GM_TEST before the node arrivals; the caller test-marks them.
func (r Rules) CreditTest(ctx context.Context, q progressdb.Querier, e Entry) (Posted, error) {
	switch {
	case e.Amount <= 0 || e.BaseAmount < 0 || e.CharacterID <= 0 || len(e.Multipliers) == 0:
		return Posted{}, fmt.Errorf("%w: character %d amount %d base %d", ErrBadEntry, e.CharacterID, e.Amount, e.BaseAmount)
	case e.SourceClass != sourceClassTest || e.Source != "" || e.BudgetAccount != "":
		return Posted{}, fmt.Errorf("%w: a test credit has source class TEST, no source and no budget account", ErrBadEntry)
	}
	p, err := r.credit(ctx, q, e)
	if err != nil {
		return Posted{}, err
	}
	ev := cultivationEvent(p)
	for i := range ev.Fields {
		if ev.Fields[i].Key == "source" {
			ev.Fields[i] = telemetry.String("source", string(SourceGMTest))
		}
	}
	p.Events = append([]telemetry.Event{ev}, p.Events...)
	return p, nil
}

// credit is the shared posting of Credit and CreditTest: lock, threshold
// credit, the entry and the arrivals (with their events).
func (r Rules) credit(ctx context.Context, q progressdb.Querier, e Entry) (Posted, error) {
	row, err := progressdb.Lock(ctx, q, e.CharacterID, e.CreatedAt)
	if err != nil {
		return Posted{}, err
	}
	before := rrealm.Progress{Node: build.Node(row.Node), Cultivation: row.Cultivation}
	s, err := rrealm.Credit(r.Params, before, e.Amount)
	if err != nil {
		return Posted{}, fmt.Errorf("realm: credit %d: %w", e.CharacterID, err)
	}
	p := Posted{Entry: e, Offered: e.Amount, Before: before.Cultivation, After: s.Cultivation, NodeBefore: before.Node,
		NodeAfter: s.Node}
	p.Amount = e.Amount - s.Capped // what reached the character (P2-B09c)
	if p.Version, err = progressdb.Save(ctx, q, e.CharacterID, int(s.Node), s.Cultivation, e.CreatedAt); err != nil {
		return Posted{}, err
	}
	if err := progressdb.InsertEntry(ctx, q, progressdb.Entry{EntryID: e.EntryID, CharacterID: e.CharacterID,
		Amount: p.Amount, OfferedAmount: p.Offered, BaseAmount: e.BaseAmount, Multipliers: e.Multipliers, BudgetAccount: e.BudgetAccount,
		Before: p.Before, After: p.After, NodeBefore: int(p.NodeBefore), NodeAfter: int(p.NodeAfter),
		BusinessType: e.BusinessType, BusinessID: e.BusinessID, Leg: e.Leg, SourceClass: e.SourceClass,
		RequestID: e.RequestID, RootEventID: e.RootEventID, ConfigHash: e.ConfigHash, CreatedAt: e.CreatedAt}); err != nil {
		return Posted{}, err
	}
	arrival := arrival{character: e.CharacterID, at: e.CreatedAt, cause: CauseCultivation, request: e.RequestID, root: e.RootEventID}
	if p.Reached, err = r.reach(ctx, q, arrival, s.Reached); err != nil {
		return Posted{}, err
	}
	for _, n := range p.Reached {
		p.Events = append(p.Events, arrival.event(n))
	}
	return p, nil
}

// arrival is what a node_reached record and its event carry.
type arrival struct {
	character     int64
	at            time.Time
	cause         string
	request, root string
}

// reach records the first arrival at each node and returns the nodes that
// were new (a node is reached only once).
func (r Rules) reach(ctx context.Context, q progressdb.Querier, a arrival, nodes []build.Node) ([]build.Node, error) {
	var out []build.Node
	for _, n := range nodes {
		first, err := progressdb.AppendReached(ctx, q, a.character, progressdb.Reached{Node: int(n),
			AtUnixMs: a.at.UnixMilli(), Cause: a.cause, RequestID: a.request, UnlockIDs: r.Unlocks(n)})
		if err != nil {
			return nil, err
		}
		if first {
			out = append(out, n)
		}
	}
	return out, nil
}

func (a arrival) event(n build.Node) telemetry.Event {
	return telemetry.Event{Name: EventNodeReached, Class: telemetry.ClassBusiness, OccurredUnixMs: a.at.UnixMilli(),
		Character: a.character, RequestID: a.request, RootEventID: a.root, Fields: []telemetry.Field{
			telemetry.Int("node_id", int64(n)), telemetry.String("cause", a.cause)}}
}

func cultivationEvent(p Posted) telemetry.Event {
	return telemetry.Event{Name: EventCultivationChanged, Class: telemetry.ClassBusiness,
		OccurredUnixMs: p.CreatedAt.UnixMilli(), Character: p.CharacterID, RequestID: p.RequestID,
		RootEventID: p.RootEventID, Fields: []telemetry.Field{
			telemetry.Int("amount", p.Amount), telemetry.Int("base_amount", p.BaseAmount),
			telemetry.Int("before", p.Before), telemetry.Int("after", p.After),
			telemetry.String("source", string(p.Source)), telemetry.String("budget_id", p.BudgetAccount),
			telemetry.Int("node_before", int64(p.NodeBefore)), telemetry.Int("node_after", int64(p.NodeAfter)),
		}}
}
