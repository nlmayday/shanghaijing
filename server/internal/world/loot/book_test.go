package loot

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// env is a test world: characters with pending asset commands and test
// accounts.
type env struct {
	pending map[int64]bool
	test    map[int64]bool
}

func (e env) Pending(c int64) bool     { return e.pending[c] }
func (e env) TestAccount(c int64) bool { return e.test[c] }

const assetWait = 5000 // fixture for asset_tx.commit_timeout_ms

func newBook(t *testing.T) (*Book, Rules) {
	t.Helper()
	_, r := repoConfig(t)
	rules := r
	rules.Monsters = map[string]string{"m_rare": "rare", "m_none": ""}
	return NewBook(NewPlanner(rules), id.NewSequence(100), assetWait), rules
}

func corpse(entity uint64, template string, at int64) Corpse {
	return Corpse{MonsterEntityID: entity, Template: template, MapID: "w01", MapInstance: "w01#1", Region: "qingqiu",
		Node: 1, PosXMM: 10, PosYMM: 20, KilledAtUnixMs: at}
}

// One monster death gives one death event and one plan; a second death call
// for the same entity in the same tick makes no second one (A12a test 1).
func TestOneDeathOnePlan(t *testing.T) {
	b, _ := newBook(t)
	b.Fights().Damaged(5, ownerChar, 0, 30, 1000, b.ReleaseOf("m_rare"))
	if !b.Died(corpse(5, "m_rare", 2000)) {
		t.Fatal("rare monster death not booked")
	}
	if b.Died(corpse(5, "m_rare", 2000)) {
		t.Fatal("second death of the same entity booked")
	}
	plans, errs := b.Step(2000, env{})
	if len(errs) != 0 || len(plans) != 1 {
		t.Fatalf("plans %d errs %v", len(plans), errs)
	}
	if p := plans[0]; p.Attribution.Owner != owner(ownerChar) || p.Source.MonsterEntityID != 5 || p.KilledAtUnixMs != 2000 {
		t.Fatalf("plan %+v", p.Attribution)
	}
	if again, _ := b.Step(2100, env{}); len(again) != 0 {
		t.Fatalf("plan submitted twice: %d", len(again))
	}
}

// Monsters on the empty placeholder or without a profile book nothing.
func TestNoProfileNoPlan(t *testing.T) {
	b, _ := newBook(t)
	if b.Died(corpse(6, "m_none", 1000)) || b.Died(corpse(7, "unknown", 1000)) {
		t.Fatal("death without a loot profile booked")
	}
}

// The snapshot is frozen only after the related characters' pending asset
// commands have results, or the asset wait passed (05_technology/02 §1.1
// rule 4).
func TestFreezeWaitsForPendingAssets(t *testing.T) {
	b, _ := newBook(t)
	b.Fights().Damaged(5, ownerChar, 0, 30, 1000, b.ReleaseOf("m_rare"))
	b.Died(corpse(5, "m_rare", 2000))
	busy := env{pending: map[int64]bool{ownerChar: true}}
	if plans, _ := b.Step(2000, busy); len(plans) != 0 {
		t.Fatal("frozen while the owner had a pending asset command")
	}
	if plans, _ := b.Step(2000+assetWait-1, busy); len(plans) != 0 {
		t.Fatal("frozen before the asset wait passed")
	}
	if plans, _ := b.Step(2000+assetWait, busy); len(plans) != 1 {
		t.Fatal("not frozen after the asset wait")
	}
}

// Committed: the plan leaves the book and the settlement goes to the
// caller (ground drops and notifications). A refusal cancels the plan:
// its drops were never shown. An unknown outcome resends the same plan.
func TestSettlementOutcomes(t *testing.T) {
	b, _ := newBook(t)
	for i, at := range []uint64{5, 6, 7} {
		b.Fights().Damaged(at, ownerChar, 0, 30, 1000, b.ReleaseOf("m_rare"))
		b.Died(corpse(at, "m_rare", int64(2000+i)))
	}
	plans, _ := b.Step(3000, env{test: map[int64]bool{ownerChar: true}})
	if len(plans) != 3 {
		t.Fatalf("plans %d", len(plans))
	}
	ok, refused, unknown := plans[0], plans[1], plans[2]

	s, done := b.Settled(ok.DeathEvent, lootplan.SettleResult{DeathEvent: ok.DeathEvent}, nil)
	if !done || !s.Committed() || s.Plan.PlanHash != ok.PlanHash || !s.TestMarked {
		t.Fatalf("committed: %+v %v", s, done)
	}
	s, done = b.Settled(refused.DeathEvent, lootplan.SettleResult{}, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "x"))
	if !done || s.Committed() || s.Refused == nil {
		t.Fatalf("refused: %+v %v", s, done)
	}
	if _, done = b.Settled(unknown.DeathEvent, lootplan.SettleResult{}, errors.New("timeout")); done {
		t.Fatal("unknown outcome ended the plan")
	}
	again, _ := b.Step(3100, env{})
	if len(again) != 1 || again[0].PlanHash != unknown.PlanHash {
		t.Fatalf("resend: %d plans", len(again))
	}
	if _, done = b.Settled(ok.DeathEvent, lootplan.SettleResult{}, nil); done {
		t.Fatal("a settled death settled twice")
	}
	if b.Open() != 1 {
		t.Fatalf("open plans %d, want 1", b.Open())
	}
}
