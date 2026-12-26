package quest

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist/questdb"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Kind is the kind of a server domain event that can move an objective.
type Kind string

// Event kinds (P2-S04 领域事件). VISIT objectives take a region entry or
// a landmark discovery, by which one they name.
const (
	KindKill          Kind = "KILL"
	KindInteract      Kind = "INTERACT"
	KindVisitRegion   Kind = "VISIT_REGION"
	KindVisitLandmark Kind = "VISIT_LANDMARK"
	KindMechanic      Kind = "MECHANIC"
	KindCollect       Kind = "COLLECT"
	KindChoice        Kind = "CHOICE"
)

// Event is one committed server fact for one character. Ref is what the
// objective filters on: the monster template (KILL), the interaction
// marker (INTERACT, with MapID), the region or landmark (VISIT_*), the
// mechanic event (MECHANIC), the item template (COLLECT) or the option
// (CHOICE, with Dialogue: the screen it was chosen on). RootEventID is the
// idempotency root: the same root counts at most once per objective.
// Amount is the count it adds (0 means 1).
type Event struct {
	Character   int64
	Kind        Kind
	Ref         string
	MapID       string
	Dialogue    string
	Amount      int64
	RootEventID string
	RequestID   string // the request the event came with; RootEventID when empty
	At          time.Time
}

// Applied is what an event changed: whether any objective moved and the
// events to emit after the commit (account and test mark filled).
type Applied struct {
	Changed bool
	Events  []telemetry.Event
}

func (a *Applied) add(b Applied) {
	a.Changed = a.Changed || b.Changed
	a.Events = append(a.Events, b.Events...)
}

// Apply counts ev on the character's ACTIVE instances inside q's
// transaction: every unfinished objective it matches moves by its amount,
// up to the target, once per root event; an instance whose objectives are
// all done becomes COMPLETABLE.
func Apply(ctx context.Context, q questdb.Querier, ev Event) (Applied, error) {
	if ev.Character <= 0 || ev.RootEventID == "" || ev.Ref == "" {
		return Applied{}, fmt.Errorf("quest: event %+v without character, root or reference", ev)
	}
	if ev.Amount <= 0 {
		ev.Amount = 1
	}
	if ev.RequestID == "" {
		ev.RequestID = ev.RootEventID
	}
	live, err := questdb.Live(ctx, q, ev.Character, true)
	if err != nil {
		return Applied{}, err
	}
	live = slices.DeleteFunc(live, func(in questdb.Instance) bool { return in.State != string(Active) })
	if len(live) == 0 {
		return Applied{}, nil
	}
	objs, err := questdb.Objectives(ctx, q, ids(live), true)
	if err != nil {
		return Applied{}, err
	}
	var out Applied
	for _, in := range live {
		a, err := countOn(ctx, q, ev, in, objs[in.ID])
		if err != nil {
			return Applied{}, err
		}
		out.add(a)
	}
	return out, fill(ctx, q, ev.Character, out.Events)
}

// countOn counts ev on one instance's objectives and completes it when
// all are done.
func countOn(ctx context.Context, q questdb.Querier, ev Event, in questdb.Instance, objs []questdb.Objective) (Applied, error) {
	// Locks before this event: an objective it completes releases only
	// later events (P2-B21).
	locked, err := lockedSet(objs)
	if err != nil {
		return Applied{}, err
	}
	var out Applied
	for i, o := range objs {
		if o.Done() || locked[o.ID] {
			continue
		}
		hit, err := matches(o, ev)
		if err != nil || !hit {
			if err != nil {
				return Applied{}, err
			}
			continue
		}
		c := questdb.Count{RootEventID: ev.RootEventID, InstanceID: in.ID, ObjectiveID: o.ID,
			Delta: min(ev.Amount, o.Target-o.Progress), Before: o.Progress, RequestID: ev.RequestID}
		if ev.Kind == KindChoice {
			c.Choice = ev.Ref
		}
		counted, err := questdb.Record(ctx, q, c, ev.At)
		if err != nil {
			return Applied{}, err
		}
		if !counted {
			continue
		}
		objs[i].Progress += c.Delta
		if c.Choice != "" {
			objs[i].Choice = c.Choice
		}
		out.Changed = true
		out.Events = append(out.Events, progressedEvent(ev, in, c))
	}
	if !out.Changed {
		return out, nil
	}
	if !allDone(objs) {
		return out, questdb.Touch(ctx, q, in.ID, ev.At)
	}
	if _, err := questdb.SetState(ctx, q, in.ID, string(Active), string(Completable), ev.At); err != nil {
		return Applied{}, err
	}
	out.Events = append(out.Events, completedEvent(ev.At, ev.RequestID, ev.RootEventID, in, objs))
	return out, nil
}

// specOf is the objective's frozen spec.
func specOf(o questdb.Objective) (Spec, error) {
	var s Spec
	if err := json.Unmarshal(o.Spec, &s); err != nil {
		return Spec{}, fmt.Errorf("quest: spec of %d/%s: %w", o.InstanceID, o.ID, err)
	}
	return s, nil
}

// matches reports whether ev counts for objective o (its frozen spec).
func matches(o questdb.Objective, ev Event) (bool, error) {
	s, err := specOf(o)
	if err != nil {
		return false, err
	}
	switch o.EventType {
	case TypeKill:
		return ev.Kind == KindKill && slices.Contains(s.MonsterIDs, ev.Ref), nil
	case TypeInteract:
		return ev.Kind == KindInteract && ev.Ref == s.MarkerID && ev.MapID == s.MapID, nil
	case TypeVisit:
		return (ev.Kind == KindVisitLandmark && s.LandmarkID != "" && ev.Ref == s.LandmarkID) ||
			(ev.Kind == KindVisitRegion && s.RegionID != "" && ev.Ref == s.RegionID), nil
	case TypeMechanic:
		return ev.Kind == KindMechanic && ev.Ref == s.MechanicID, nil
	case TypeCollect:
		return ev.Kind == KindCollect && ev.Ref == s.ItemID, nil
	case TypeChoice:
		return ev.Kind == KindChoice && slices.Contains(s.Options, ev.Ref) && slices.Contains(s.DialogueIDs, ev.Dialogue), nil
	}
	return false, nil
}

// watches are the (kind, reference) pairs an unfinished objective waits for.
func watches(o questdb.Objective) ([]Watch, error) {
	var s Spec
	if err := json.Unmarshal(o.Spec, &s); err != nil {
		return nil, fmt.Errorf("quest: spec of %d/%s: %w", o.InstanceID, o.ID, err)
	}
	var out []Watch
	switch o.EventType {
	case TypeKill:
		for _, m := range s.MonsterIDs {
			out = append(out, Watch{Kind: KindKill, Ref: m})
		}
	case TypeInteract:
		out = append(out, Watch{Kind: KindInteract, Ref: s.MarkerID})
	case TypeVisit:
		if s.LandmarkID != "" {
			out = append(out, Watch{Kind: KindVisitLandmark, Ref: s.LandmarkID})
		}
		if s.RegionID != "" {
			out = append(out, Watch{Kind: KindVisitRegion, Ref: s.RegionID})
		}
	case TypeMechanic:
		out = append(out, Watch{Kind: KindMechanic, Ref: s.MechanicID})
	case TypeCollect:
		out = append(out, Watch{Kind: KindCollect, Ref: s.ItemID})
	case TypeChoice:
		for _, opt := range s.Options {
			out = append(out, Watch{Kind: KindChoice, Ref: opt})
		}
	}
	for i := range out {
		out[i].Progress = o.Progress
	}
	return out, nil
}

func allDone(objs []questdb.Objective) bool {
	for _, o := range objs {
		if !o.Done() {
			return false
		}
	}
	return true
}

func ids(in []questdb.Instance) []int64 {
	out := make([]int64, len(in))
	for i, x := range in {
		out[i] = x.ID
	}
	return out
}

// Kill is a committed kill settlement as the kill objectives see it.
// Eligible are the characters with a valid reward or contribution
// qualification (asset/loot Settled.Eligible). Summoned (a summon's death)
// and Rewardless (the death granted nothing at all) count for nobody
// (14 §5).
type Kill struct {
	RootEventID string
	MonsterID   string
	MapID       string
	Eligible    []int64
	Summoned    bool
	Rewardless  bool
	At          time.Time
}

// KillProgress counts a kill for every eligible character, in ascending
// character order, inside the settlement transaction.
func KillProgress(ctx context.Context, q questdb.Querier, k Kill) (Applied, error) {
	if k.Summoned || k.Rewardless {
		return Applied{}, nil
	}
	chars := slices.Clone(k.Eligible)
	slices.Sort(chars)
	chars = slices.Compact(chars)
	var out Applied
	for _, c := range chars {
		a, err := Apply(ctx, q, Event{Character: c, Kind: KindKill, Ref: k.MonsterID, MapID: k.MapID,
			RootEventID: k.RootEventID, At: k.At})
		if err != nil {
			return Applied{}, err
		}
		out.add(a)
	}
	return out, nil
}

// fill sets the account and test mark of a character's events.
func fill(ctx context.Context, q questdb.Querier, character int64, evs []telemetry.Event) error {
	if len(evs) == 0 {
		return nil
	}
	acct, test, err := questdb.Owner(ctx, q, character)
	if err != nil {
		return err
	}
	for i := range evs {
		evs[i].Account, evs[i].TestMarked = acct, test
	}
	return nil
}

func progressedEvent(ev Event, in questdb.Instance, c questdb.Count) telemetry.Event {
	return telemetry.Event{Name: EventProgressed, Class: telemetry.ClassBusiness, OccurredUnixMs: ev.At.UnixMilli(),
		Character: in.Character, RequestID: ev.RequestID, RootEventID: ev.RootEventID, Fields: []telemetry.Field{
			telemetry.Int("quest_instance_id", in.ID), telemetry.String("quest_id", in.QuestID),
			telemetry.String("objective_id", c.ObjectiveID), telemetry.String("event_kind", string(ev.Kind)),
			telemetry.Int("delta", c.Delta), telemetry.Int("before", c.Before), telemetry.Int("after", c.Before+c.Delta)}}
}

func completedEvent(at time.Time, request, root string, in questdb.Instance, objs []questdb.Objective) telemetry.Event {
	choice := ""
	for _, o := range objs {
		if o.Choice != "" {
			choice = o.Choice
		}
	}
	f := []telemetry.Field{telemetry.Int("quest_instance_id", in.ID), telemetry.String("quest_id", in.QuestID),
		telemetry.Int("duration_ms", at.Sub(in.AcceptedAt).Milliseconds()),
		telemetry.String("reward_bundle", in.RewardBundleID)}
	if choice != "" {
		f = append(f, telemetry.String("choice_id", choice))
	}
	return telemetry.Event{Name: EventCompleted, Class: telemetry.ClassBusiness, OccurredUnixMs: at.UnixMilli(),
		Character: in.Character, RequestID: request, RootEventID: root, Fields: f}
}
