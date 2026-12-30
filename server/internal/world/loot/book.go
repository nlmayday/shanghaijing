package loot

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	rloot "github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Corpse is what the map loop knows of a monster at its death tick.
type Corpse struct {
	MonsterEntityID uint64
	Template        string
	MapID           string
	MapInstance     string
	Region          string
	Node            int
	PosXMM, PosYMM  int32
	KilledAtUnixMs  int64
	// GMSpawned: a GM session spawned the monster (ISS-411②); its
	// settlement is a test one whoever killed it.
	GMSpawned bool
}

// Env is what the book asks the map loop when freezing a death: whether a
// character still has asset commands in flight (05_technology/02 §1.1
// rule 4) and whether it carries the account test mark (P2-B17).
type Env interface {
	Pending(character int64) bool
	TestAccount(character int64) bool
}

// Settled is a settlement outcome handed back to the loop: committed
// (Result), or refused (Refused set: the planned drops are CANCELLED and
// the client never saw them).
type Settled struct {
	Plan       lootplan.Plan
	Result     lootplan.SettleResult
	Refused    *port.Error
	TestMarked bool
}

// Committed reports a committed settlement.
func (s Settled) Committed() bool { return s.Refused == nil }

// Book is the map loop's kill settlement state (CONTRACT.md §5, §7): the
// fights, the deaths waiting to be frozen, and the PLANNED plans waiting
// for their settlement. Loop only; settlements run outside the loop and
// come back through Settled.
type Book struct {
	planner   Planner
	fights    *Fights
	ids       IDSource
	assetWait int64
	// outcomeWait: a submitted plan whose outcome has not come back after
	// this long goes due again (asset_tx.loop_outcome_timeout_ms; ISS-394:
	// an outcome the loop's task queue refused is lost). 0 waits forever.
	outcomeWait int64
	booked      map[uint64]bool // monster entities whose death is waiting
	waiting     []waitingDeath
	open        map[lootplan.DeathEventID]*openPlan
	due         []lootplan.DeathEventID // plans to (re)submit, in order
	// sent are the submitted plans in send order with the deadline of
	// that send (send time + outcomeWait, so ascending). An entry whose
	// plan left the book or was sent again since is stale and skipped.
	sent []sentPlan
}

type sentPlan struct {
	death    lootplan.DeathEventID
	deadline int64
}

type waitingDeath struct {
	eng      Engagement
	deadline int64
}

type openPlan struct {
	plan lootplan.Plan
	test bool
	// deadline is the latest send's outcome deadline, 0 while due or
	// without an outcome wait.
	deadline int64
}

// WithOutcomeWait sets how long a submitted plan waits for its outcome
// before it goes due again (asset_tx.loop_outcome_timeout_ms; ISS-394);
// 0 waits forever. Call it before the book is used; it returns b.
func (b *Book) WithOutcomeWait(ms int64) *Book {
	b.outcomeWait = ms
	return b
}

// NewBook returns an empty book. assetWait bounds the wait for pending
// asset commands before a death is frozen (asset_tx.commit_timeout_ms).
func NewBook(p Planner, ids IDSource, assetWait int64) *Book {
	return &Book{planner: p, fights: NewFights(), ids: ids, assetWait: assetWait,
		booked: map[uint64]bool{}, open: map[lootplan.DeathEventID]*openPlan{}}
}

// Fights is the book's fight recorder.
func (b *Book) Fights() *Fights { return b.fights }

// ReleaseOf is the first-hit release window of a monster template, 0 when
// it has no FIRST_HIT loot profile.
func (b *Book) ReleaseOf(template string) int64 {
	p, _ := b.planner.rules.ProfileOf(template)
	return p.FirstHitReleaseMs
}

// ContributionOf is a monster template's boss contribution rule (P2-A11);
// false for first-hit monsters.
func (b *Book) ContributionOf(template string) (rloot.ContributionParams, bool) {
	return b.planner.rules.ContributionOf(template)
}

// ContributionHintInterval is a boss template's contribution hint interval
// in ms (ISS-337④).
func (b *Book) ContributionHintInterval(template string) int64 {
	return b.planner.rules.ContributionHintInterval(template)
}

// Open is the number of plans waiting for their settlement.
func (b *Book) Open() int { return len(b.open) }

// Died books a monster death at its death tick: it takes the death event ID
// from platform/id and freezes the fight's ownership and participants
// (10 §8 step 1). A monster without a loot profile, or one already booked,
// books nothing; its fight is forgotten either way.
func (b *Book) Died(c Corpse) bool {
	prof, ok := b.planner.rules.ProfileOf(c.Template)
	release := prof.FirstHitReleaseMs
	own, parts := b.fights.Freeze(c.MonsterEntityID, c.KilledAtUnixMs, release)
	b.fights.Forget(c.MonsterEntityID)
	if cp, boss := b.planner.rules.ContributionOf(c.Template); boss {
		parts = FreezeContribution(cp, parts) // the snapshot P2-A12b reads (contribution.go)
	}
	if !ok || b.booked[c.MonsterEntityID] {
		return false
	}
	b.booked[c.MonsterEntityID] = true
	eng := Engagement{Death: lootplan.DeathEventID(b.ids.Next()), KilledAtUnixMs: c.KilledAtUnixMs, FirstHit: own,
		Participants: parts, Source: lootplan.Source{MapID: c.MapID, MapInstance: c.MapInstance, Region: c.Region,
			MonsterTemplateID: c.Template, MonsterEntityID: c.MonsterEntityID, Tier: string(prof.Tier),
			LootProfileID: prof.ID, Node: c.Node, PosXMM: c.PosXMM, PosYMM: c.PosYMM, GMSpawned: c.GMSpawned}}
	b.waiting = append(b.waiting, waitingDeath{eng: eng, deadline: c.KilledAtUnixMs + b.assetWait})
	return true
}

// Step freezes the deaths whose related characters have no asset command
// in flight (or whose asset wait passed), plans them, and returns every
// plan to submit now: the new ones and the resends of unknown outcomes.
// A death that fails to plan is dropped and its error returned.
func (b *Book) Step(now int64, env Env) ([]lootplan.Plan, []error) {
	var errs []error
	keep := b.waiting[:0]
	for _, w := range b.waiting {
		if now < w.deadline && pendingAny(w.eng, env) {
			keep = append(keep, w)
			continue
		}
		delete(b.booked, w.eng.Source.MonsterEntityID)
		if err := b.plan(w.eng, env); err != nil {
			errs = append(errs, err)
		}
	}
	b.waiting = keep
	b.overdue(now)
	out := make([]lootplan.Plan, 0, len(b.due))
	for _, d := range b.due {
		if op, ok := b.open[d]; ok && op.deadline == 0 {
			out = append(out, op.plan)
			b.sentAt(op, d, now)
		}
	}
	b.due = b.due[:0]
	return out, errs
}

// sentAt records a send of op at now: its outcome is awaited until now +
// outcomeWait.
func (b *Book) sentAt(op *openPlan, d lootplan.DeathEventID, now int64) {
	if b.outcomeWait <= 0 {
		return
	}
	op.deadline = now + b.outcomeWait
	b.sent = append(b.sent, sentPlan{death: d, deadline: op.deadline})
}

// overdue makes due every plan whose latest send's outcome has not come
// back by its deadline (ISS-394). Deadlines ascend, so only the head is
// read; no allocation.
func (b *Book) overdue(now int64) {
	i := 0
	for ; i < len(b.sent); i++ {
		s := b.sent[i]
		op, ok := b.open[s.death]
		if !ok || op.deadline != s.deadline {
			continue // settled, or sent again since: stale
		}
		if now < s.deadline {
			break
		}
		op.deadline = 0
		b.due = append(b.due, s.death)
	}
	if i > 0 {
		b.sent = b.sent[:copy(b.sent, b.sent[i:])]
	}
}

func pendingAny(e Engagement, env Env) bool {
	if e.FirstHit.CharacterID != 0 && env.Pending(e.FirstHit.CharacterID) {
		return true
	}
	for _, p := range e.Participants {
		if env.Pending(p.CharacterID) {
			return true
		}
	}
	return false
}

func (b *Book) plan(e Engagement, env Env) error {
	d, err := Freeze(b.planner.rules, e, b.ids)
	if err != nil {
		return fmt.Errorf("loot: freeze death %s: %w", e.Death, err)
	}
	p, err := b.planner.Plan(d)
	if err != nil {
		return err
	}
	b.open[p.DeathEvent] = &openPlan{plan: p, test: p.Source.GMSpawned || testMarked(p.Attribution, env)}
	b.due = append(b.due, p.DeathEvent)
	return nil
}

// testMarked: the settlement carries the test mark when the owner or any
// eligible recipient is a test account (P2-B17; a boss shared pool has no
// owner, its recipients are the eligible).
func testMarked(a lootplan.Attribution, env Env) bool {
	if a.Owner.CharacterID != 0 && env.TestAccount(a.Owner.CharacterID) {
		return true
	}
	for _, c := range a.Eligible {
		if env.TestAccount(c) {
			return true
		}
	}
	return false
}

// Settled takes a settlement outcome: err nil is committed, a *port.Error
// a refusal (CANCELLED), anything else unknown (the same plan is resent on
// the next Step). done reports that the plan left the book; s is valid
// only then.
func (b *Book) Settled(death lootplan.DeathEventID, res lootplan.SettleResult, err error) (s Settled, done bool) {
	op, ok := b.open[death]
	if !ok {
		return Settled{}, false
	}
	var pe *port.Error
	switch {
	case err == nil:
		s = Settled{Plan: op.plan, Result: res, TestMarked: op.test}
	case errors.As(err, &pe):
		s = Settled{Plan: op.plan, Refused: pe, TestMarked: op.test}
	default:
		op.deadline = 0
		b.due = append(b.due, death)
		return Settled{}, false
	}
	delete(b.open, death)
	return s, true
}
