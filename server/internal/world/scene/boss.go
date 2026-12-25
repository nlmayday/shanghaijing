package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Region boss contribution hints (P2-A11; 02_requirements/10 §7): the
// kill settlement book's fight record is the contribution ledger
// (world/loot); after the death phase the scene evaluates the fights that
// changed this tick and sends each participant of a boss (a monster whose
// template has a contribution rule) its own ContributionHint, private:
// first when it joins, at once when its eligibility flips, and on a
// changed share at most once per the configured interval (ISS-337④,
// loot.HintCadence). A boss giving up its fight (everyone out of
// reach) clears the ledger and tells the participants zero; its death
// tells every participant its frozen share.

// bossState is the scene's region boss state.
type bossState struct {
	dirty  []uint64     // scratch: fights changed this tick
	shares []loot.Share // scratch: hints due
	resets []bossReset  // zero hints owed after a leash reset
	// phantoms are the living phantom decoys (phantom.go).
	phantoms []phantom
	// rev is the spawner's region boss revision last broadcast, windows
	// the scratch of its states (boss_window.go).
	rev     uint64
	windows []spawn.BossWindow
}

// bossReset is a participant owed a zero hint for monster.
type bossReset struct {
	monster   entity.ID
	character int64
	threshold num.BPS
}

// contributionHints sends the hints due this tick (death phase).
func (s *Scene) contributionHints(t zone.Tick) {
	if s.cfg.Loot == nil {
		return
	}
	for _, r := range s.boss.resets {
		s.sendHint(t, r.monster, loot.Share{Character: r.character}, r.threshold)
	}
	s.boss.resets = s.boss.resets[:0]
	f := s.cfg.Loot.Fights()
	s.boss.dirty = f.TakeDirty(s.boss.dirty[:0])
	for _, m := range s.boss.dirty {
		e, ok := s.ents.Get(entity.ID(m))
		if !ok {
			continue
		}
		p, boss := s.cfg.Loot.ContributionOf(e.Template)
		if !boss {
			continue
		}
		c := loot.HintCadence{Now: int64(t.At), Interval: s.cfg.Loot.ContributionHintInterval(e.Template)}
		s.boss.shares = f.Hints(m, p, c, s.boss.shares[:0])
		for _, sh := range s.boss.shares {
			s.sendHint(t, e.ID, sh, p.MinTotal)
		}
	}
}

// contributionFinal tells every participant of a dying boss its share
// frozen at the death (before the book forgets the fight).
func (s *Scene) contributionFinal(t zone.Tick, e *entity.Entity) {
	p, boss := s.cfg.Loot.ContributionOf(e.Template)
	if !boss {
		return
	}
	s.boss.shares = s.cfg.Loot.Fights().Hints(uint64(e.ID), p, loot.HintCadence{Now: int64(t.At), Force: true}, s.boss.shares[:0])
	for _, sh := range s.boss.shares {
		s.sendHint(t, e.ID, sh, p.MinTotal)
	}
}

// contributionReset owes every participant of a boss giving up its fight a
// zero hint (sent in the death phase).
func (s *Scene) contributionReset(e *entity.Entity) {
	p, boss := s.cfg.Loot.ContributionOf(e.Template)
	if !boss {
		return
	}
	for _, c := range s.cfg.Loot.Fights().Participants(uint64(e.ID), nil) {
		s.boss.resets = append(s.boss.resets, bossReset{monster: e.ID, character: c, threshold: p.MinTotal})
	}
}

// sendHint sends sh to its character when it is on this map.
func (s *Scene) sendHint(t zone.Tick, monster entity.ID, sh loot.Share, threshold num.BPS) {
	pl, ok := s.ents.ByCharacter(port.CharacterID(sh.Character))
	if !ok {
		return
	}
	s.Emit(t, wsync.Event{Subject: pl.ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_ContributionHint{
		ContributionHint: &pb.ContributionHint{MonsterEntityId: uint64(monster), Eligible: sh.Eligible,
			ContributionBps: uint32(max(sh.BPS, 0)), ThresholdBps: uint32(max(threshold, 0))}}}})
}
