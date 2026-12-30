package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/botpolicy"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Bot settings of the elite recheck, the same as the local range recheck's
// (a10* in cmd/shj-gameserver range_recheck_a10_test.go; test tool
// choices, not gameplay values).
const (
	eliteReachTrimMM = 400
	eliteStepMs      = 40
	eliteSubmitMs    = 100
	eliteHoldMs      = 300
	eliteRegenWait   = 90 * time.Second
	eliteFightLimit  = 120 * time.Second
	eliteDodgeTailMs = 150
	eliteProbeMs     = 500
)

// eliteFight is one fight's measurements.
type eliteFight struct {
	Seed       uint64   `json:"seed,omitempty"`
	DurationS  float64  `json:"duration_s"`
	Killed     bool     `json:"killed"`
	Died       bool     `json:"died"`
	E01Casts   int      `json:"e01_casts"`
	E01Hits    int      `json:"e01_hits"`
	Stuns      int      `json:"stuns"`
	DodgeMoves int      `json:"dodge_moves"`
	HPStart    int64    `json:"hp_start"`
	HPMax      int64    `json:"hp_max"`
	HPLowest   int64    `json:"hp_lowest"`
	EliteHPMax int64    `json:"elite_hp_max"`
	EliteNode  uint32   `json:"elite_node"`
	Players    int      `json:"other_players_in_view"`
	Notes      []string `json:"notes,omitempty"`

	firstHit, end int64
}

type eliteState struct {
	c                *eliteClient
	mob              uint64
	bar              []string
	basic            string
	reach            int64
	f                eliteFight
	seen, errSeen    int
	corrSeen         int
	probe            int64
	dodge            *combat.Shape
	dodgeUntil       int64
	dodged           bool
	lastSubmit, sent int64
	held             map[string]int64
}

// runEliteFight fights mob until it dies, the player dies or the limit
// passes; the bot runs the sim's full-rhythm rotation, steps out of every
// E01 fan it sees start and walks back in.
func runEliteFight(ctx context.Context, c *eliteClient, mob uint64, bar []string, basic string, reach int64) (eliteFight, error) {
	v := c.views[mob]
	s := &eliteState{c: c, mob: mob, bar: bar, basic: basic, reach: reach, held: map[string]int64{},
		f:    eliteFight{HPStart: c.hp, HPMax: c.hpMax, HPLowest: c.hp, EliteHPMax: v.hpMax, EliteNode: v.node},
		seen: len(c.log), errSeen: len(c.errs), corrSeen: len(c.corrections)}
	for id, o := range c.views {
		if o.kind == pb.EntityKind_ENTITY_KIND_PLAYER && id != c.me {
			s.f.Players++
		}
	}
	limit := time.Now().Add(eliteFightLimit)
	for time.Now().Before(limit) && !s.f.Killed && !s.f.Died {
		if err := c.pump(ctx, eliteStepMs*time.Millisecond); err != nil {
			return s.f, err
		}
		s.observe()
		s.act()
	}
	if s.f.Killed {
		s.f.DurationS = float64(s.f.end-s.f.firstHit) / 1000
	}
	return s.f, nil
}

// observe reads the events since the last step.
func (s *eliteState) observe() {
	c := s.c
	for _, te := range c.log[s.seen:] {
		s.observeEvent(te)
	}
	s.seen = len(c.log)
	for _, e := range c.errs[s.errSeen:] {
		if e.skill != "" && e.skill != s.basic && e.code != pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED {
			s.held[e.skill] = c.now() + eliteHoldMs
		}
	}
	s.errSeen = len(c.errs)
	for _, cr := range c.corrections[s.corrSeen:] {
		if s.dodge != nil {
			s.f.Notes = append(s.f.Notes, fmt.Sprintf("  correction %s to %v during E01#%d", cr.GetReason(), ptOfV(cr.GetPosition()), s.f.E01Casts))
		}
	}
	s.corrSeen = len(c.corrections)
}

func (s *eliteState) observeEvent(te eliteEvent) {
	c, ev := s.c, te.ev
	if cs := ev.GetCastStarted(); cs != nil && cs.GetCasterEntityId() == s.mob && strings.HasPrefix(cs.GetSkillId(), "e01") {
		sh := botpolicy.ShapeOf(cs.GetWarning())
		s.dodge, s.dodgeUntil, s.dodged = &sh, cs.GetCommitAtUnixMs()+eliteDodgeTailMs, false
		s.f.E01Casts++
		me := c.at()
		s.f.Notes = append(s.f.Notes, fmt.Sprintf("E01#%d warn origin %v facing %d r %d angle %d remaining %d ms; me %v inside %v stunned %v moving %v",
			s.f.E01Casts, sh.Origin, sh.Facing, sh.Radius, sh.AngleMdeg, cs.GetWindupRemainingMs(), me, sh.Contains(me), c.stunned, c.moving))
	}
	if d := ev.GetDamageDealt(); d != nil {
		switch {
		case d.GetSourceEntityId() == c.me && d.GetTargetEntityId() == s.mob && d.GetHpDamage() > 0:
			if s.f.firstHit == 0 {
				s.f.firstHit = te.at
			}
			if d.GetLethal() {
				s.f.Killed, s.f.end = true, te.at
			}
		case d.GetTargetEntityId() == c.me:
			s.f.HPLowest = min(s.f.HPLowest, d.GetTargetHpAfter())
			if strings.HasPrefix(d.GetSkillId(), "e01") {
				s.f.E01Hits++
				s.f.Notes = append(s.f.Notes, fmt.Sprintf("  E01#%d hit; me (predicted) %v", s.f.E01Casts, c.at()))
			}
		case d.GetTargetEntityId() == s.mob && d.GetSourceEntityId() != c.me:
			s.f.Notes = append(s.f.Notes, fmt.Sprintf("  someone else (%d) hit the elite", d.GetSourceEntityId()))
		}
	}
	if a := ev.GetEffectApplied(); a != nil && a.GetEffect().GetTargetEntityId() == c.me && strings.HasPrefix(a.GetSourceSkillId(), "e01") {
		s.f.Stuns++
	}
	if d := ev.GetEntityDied(); d != nil && d.GetEntityId() == c.me {
		s.f.Died = true
	}
}

// act is one step of the bot: dodge a live E01 fan, else close in, else
// cast the rotation.
func (s *eliteState) act() {
	c, t := s.c, s.c.now()
	mobAt, ok := c.ents[s.mob]
	if !ok {
		return
	}
	if s.dodge != nil && t < s.dodgeUntil {
		s.dodgeStep(t)
		return
	}
	s.dodge = nil
	me := c.at()
	if lim := s.reach + eliteReachTrimMM/2; geom.Dist2(me, mobAt) > lim*lim {
		if !c.stunned && t-s.sent >= 2*eliteSubmitMs {
			c.walk(botpolicy.ApproachPoint(me, mobAt, s.reach))
			s.sent = t
		}
		return
	}
	if c.moving || (t-s.probe >= eliteProbeMs && t >= c.lockedUntil && !c.stunned) {
		c.stop() // stop, or report the predicted position now and then
		s.probe = t
	}
	if c.stunned || t-s.lastSubmit < eliteSubmitMs {
		return
	}
	skill := botpolicy.NextSkill(s.bar, c.readyAt, s.held, t)
	basicRecovery := c.lastCast != nil && c.lastCast.GetSkillId() == s.basic && t >= c.lastCast.GetCommitAtUnixMs()
	if t < c.lockedUntil && (skill == "" || !basicRecovery) {
		return
	}
	if skill == "" {
		skill = s.basic
	}
	c.cast(skill, s.mob)
	s.lastSubmit = t
}

// dodgeStep steps out of the fan (cancelling an own cast still in windup)
// and holds there until the commit has passed.
func (s *eliteState) dodgeStep(t int64) {
	c := s.c
	to, need := botpolicy.DodgePoint(*s.dodge, c.at(), botpolicy.DodgeMarginMM)
	if !need || c.stunned {
		return
	}
	if lc := c.lastCast; lc != nil && t < lc.GetCommitAtUnixMs() && lc.GetCastSeq() != 0 {
		c.cancelCast(lc.GetCastSeq())
	}
	if (!c.moving || c.to != to) && t-s.sent >= eliteSubmitMs {
		c.walk(to)
		s.sent = t
		if !s.dodged {
			s.f.DodgeMoves, s.dodged = s.f.DodgeMoves+1, true
		}
	}
}

// reachOf is the shortest cast range among the skills, trimmed, so every
// skill is in range where the bot stands.
func reachOf(c *eliteClient, skills []string) int64 {
	reach := int64(0)
	for _, id := range skills {
		if d := c.skill(id); d != nil && d.GetRangeMm() > 0 && (reach == 0 || int64(d.GetRangeMm()) < reach) {
			reach = int64(d.GetRangeMm())
		}
	}
	return max(reach-eliteReachTrimMM, eliteReachTrimMM)
}
