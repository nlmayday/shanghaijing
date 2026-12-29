//go:build shjrange

package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// Bot and fight settings of the A10 recheck (test tool choices, not
// gameplay values): where the fight starts, how far the elite spawns,
// how close the bot keeps, the resubmit pacing, the regen wait and the
// fight time limit.
const (
	a10Fights      = 10
	a10SeedBase    = 375_000 // ISS-375; fight i uses a10SeedBase + i
	a10ElitePool   = "m104"
	a10Node        = "2"
	a10StartX      = 30_000
	a10StartY      = 30_000
	a10SpawnDY     = 6_000
	a10ReachTrimMM = 400
	a10StepMs      = 40
	a10SubmitMs    = 100
	a10HoldMs      = 300
	a10RegenWait   = 90 * time.Second
	a10FightLimit  = 120 * time.Second
	a10DodgeTailMs = 150
	a10ProbeMs     = 500
	// envNoDodge runs the same fights with a bot that ignores E01 (stands in
	// the fan and takes the stun), for comparison.
	envNoDodge = "SHJ_RANGE_RECHECK_NODODGE"
)

type a10Result struct {
	seed                 uint64
	firstHit, end        int64
	killed, died         bool
	e01Casts, e01Hits    int
	stuns, dodgeMoves    int
	hpStart, hpMax, hpLo int64
	notes                []string
	mobHPMax             int64
}

func (f a10Result) duration() int64 { return f.end - f.firstHit }

// TestRangeRecheckA10QmjElite: qmj, manual qmj_sha at node 2 with the G1
// ruler, against m104 built at its spawn node 2, 10 fights with distinct
// fixed range seeds; the bot runs the sim's full-rhythm rotation, steps out
// of every E01 fan it sees start and walks back in.
func TestRangeRecheckA10QmjElite(t *testing.T) {
	needRecheck(t)
	env := rangeEnv(t)
	g := g1Of(t, env, "qmj", 2)
	spawnNode(t, env, a10ElitePool, a10Node)
	env[envRangeClass], env[envRangeNode], env[envRangeManual], env[envRangeBar] = "qmj", a10Node, string(g.Manual), barEnv(g.Bar)
	r, game := startRangeProcT(t, env)
	b := enterBot(t, game)
	b.r = r
	setRuler(t, r, b, g)
	b.pump(300 * time.Millisecond)
	bar := []string{}
	for _, s := range g.Bar {
		bar = append(bar, string(s))
	}
	basic := b.snap.GetSelf().GetBasicAttackSkillId()
	reach := reachOf(b, append([]string{basic}, bar...))
	t.Logf("entered: node %d manual %s bar %v basic %s; reach %d mm; speed %d mm/s; HP %d MP %d",
		b.snap.GetSelf().GetRealmNode(), b.snap.GetSelf().GetManualId(), b.snap.GetSelf().GetEquippedSkillIds(), basic,
		reach, b.speed, b.hpMax, b.mpMax)
	var ds []int64
	fights := a10Fights
	if n, err := strconv.Atoi(os.Getenv("SHJ_RANGE_RECHECK_FIGHTS")); err == nil && n > 0 {
		fights = n
	}
	for i := range fights {
		f := a10Fight(t, b, bar, basic, reach, a10SeedBase+uint64(i))
		t.Logf("fight %d seed %d: %.2f s first hit to kill (killed %v, player died %v); E01 %d cast, %d hit, %d stuns; dodge moves %d; HP start %d/%d, lowest %d; elite HP max %d",
			i+1, f.seed, float64(f.duration())/1000, f.killed, f.died, f.e01Casts, f.e01Hits, f.stuns, f.dodgeMoves, f.hpStart, f.hpMax, f.hpLo, f.mobHPMax)
		for _, n := range f.notes {
			t.Log("  " + n)
		}
		if f.killed {
			ds = append(ds, f.duration())
		}
	}
	t.Logf("durations %v ms; median %.2f s over %d kills (target 20–45 s)", ds, float64(medianMs(ds))/1000, len(ds))
	if len(ds) != fights {
		t.Errorf("%d of %d fights ended in a kill", len(ds), fights)
	}
}

// reachOf is the shortest cast range among the skills, trimmed, so every
// skill is in range where the bot stands.
func reachOf(b *rbot, skills []string) int64 {
	reach := int64(0)
	for _, id := range skills {
		if d := skillDisplay(b, id); d != nil && d.GetRangeMm() > 0 && (reach == 0 || int64(d.GetRangeMm()) < reach) {
			reach = int64(d.GetRangeMm())
		}
	}
	return max(reach-a10ReachTrimMM, a10ReachTrimMM)
}

// a10Prepare puts the character at the start point with full HP and MP
// and no cooldowns, fixes the seed and spawns the elite.
func a10Prepare(t *testing.T, b *rbot, seed uint64) uint64 {
	t.Helper()
	w, by := gmOf(b.r, b.char)
	ctx, me := context.Background(), &pb.GmTarget{Target: &pb.GmTarget_CharacterId{CharacterId: b.char}}
	inst := b.snap.GetMapInstanceId()
	if _, err := w.Teleport(ctx, by, &pb.TeleportRequest{Target: me, Position: &pb.Vec2{XMm: a10StartX, YMm: a10StartY}}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(a10RegenWait)
	for time.Now().Before(deadline) && (b.hp < b.hpMax || b.mp < b.mpMax) {
		b.pump(200 * time.Millisecond)
	}
	b.pump(200 * time.Millisecond)
	if _, err := w.ClearCooldowns(ctx, by, &pb.ClearCooldownsRequest{Target: me}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.SetRangeRandom(ctx, by, &pb.SetRangeRandomRequest{MapInstanceId: inst, FixedSeed: seed}); err != nil {
		t.Fatal(err)
	}
	res, err := w.SpawnMonster(ctx, by, &pb.SpawnMonsterRequest{MapInstanceId: inst, TemplateId: a10ElitePool, Count: 1,
		Position: &pb.Vec2{XMm: a10StartX, YMm: a10StartY + a10SpawnDY}})
	if err != nil || len(res.GetEntityIds()) != 1 {
		t.Fatalf("spawn: %v %v", res, err)
	}
	b.pump(100 * time.Millisecond)
	return res.GetEntityIds()[0]
}

type a10State struct {
	b                *rbot
	mob              uint64
	bar              []string
	basic            string
	reach            int64
	f                a10Result
	seen, errSeen    int
	corrSeen         int
	probe            int64
	noDodge          bool
	dodge            *combat.Shape
	dodgeUntil       int64
	dodged           bool
	lastSubmit, sent int64
	held             map[string]int64
}

func a10Fight(t *testing.T, b *rbot, bar []string, basic string, reach int64, seed uint64) a10Result {
	t.Helper()
	mob := a10Prepare(t, b, seed)
	s := &a10State{noDodge: os.Getenv(envNoDodge) != "", b: b, mob: mob, bar: bar, basic: basic, reach: reach, held: map[string]int64{},
		f: a10Result{seed: seed, hpStart: b.hp, hpMax: b.hpMax, hpLo: b.hp}, seen: len(b.log), errSeen: len(b.errs)}
	limit := time.Now().Add(a10FightLimit)
	for time.Now().Before(limit) && !s.f.killed && !s.f.died {
		b.pump(a10StepMs * time.Millisecond)
		s.observe()
		s.act()
	}
	s.f.mobHPMax = b.hpMaxOf[mob]
	if !s.f.killed {
		w, by := gmOf(b.r, b.char)
		_, _ = w.Teleport(context.Background(), by, &pb.TeleportRequest{
			Target: &pb.GmTarget{Target: &pb.GmTarget_CharacterId{CharacterId: b.char}}, Position: &pb.Vec2{XMm: a10StartX, YMm: a10StartY}})
	}
	return s.f
}

// observe reads the events since the last step.
func (s *a10State) observe() {
	b := s.b
	for _, te := range b.log[s.seen:] {
		ev := te.ev
		if c := ev.GetCastStarted(); c != nil && c.GetCasterEntityId() == s.mob && strings.HasPrefix(c.GetSkillId(), "e01") {
			sh := shapeOf(c.GetWarning())
			s.dodge, s.dodgeUntil, s.dodged = &sh, c.GetCommitAtUnixMs()+a10DodgeTailMs, false
			s.f.e01Casts++
			me := b.at()
			s.f.notes = append(s.f.notes, fmt.Sprintf("E01#%d warn origin %v facing %d r %d angle %d remaining %d ms; me %v inside %v stunned %v locked %d ms moving %v",
				s.f.e01Casts, sh.Origin, sh.Facing, sh.Radius, sh.AngleMdeg, c.GetWindupRemainingMs(), me, sh.Contains(me), b.stunned, max(b.lockedUntil-now(), 0), b.moving))
		}
		if d := ev.GetDamageDealt(); d != nil {
			switch {
			case d.GetSourceEntityId() == b.me && d.GetTargetEntityId() == s.mob && d.GetHpDamage() > 0:
				if s.f.firstHit == 0 {
					s.f.firstHit = te.at
				}
				if d.GetLethal() {
					s.f.killed, s.f.end = true, te.at
				}
			case d.GetTargetEntityId() == b.me:
				s.f.hpLo = min(s.f.hpLo, d.GetTargetHpAfter())
				if strings.HasPrefix(d.GetSkillId(), "e01") {
					s.f.e01Hits++
					s.f.notes = append(s.f.notes, fmt.Sprintf("  E01#%d hit; me (predicted) %v", s.f.e01Casts, b.at()))
				}
			}
		}
		if a := ev.GetEffectApplied(); a != nil && a.GetEffect().GetTargetEntityId() == b.me && strings.HasPrefix(a.GetSourceSkillId(), "e01") {
			s.f.stuns++
		}
		if d := ev.GetEntityDied(); d != nil && d.GetEntityId() == b.me {
			s.f.died = true
		}
	}
	s.seen = len(b.log)
	for _, e := range b.errs[s.errSeen:] {
		if e.skill != "" && e.skill != s.basic && e.code != pb.ErrorCode_ERROR_CODE_SKILL_ACTION_LOCKED {
			s.held[e.skill] = now() + a10HoldMs
		}
	}
	s.errSeen = len(b.errs)
	for _, c := range b.corrections[s.corrSeen:] {
		if s.dodge != nil {
			s.f.notes = append(s.f.notes, fmt.Sprintf("  correction %s to %v during E01#%d", c.GetReason(), ptOfV(c.GetPosition()), s.f.e01Casts))
		}
	}
	s.corrSeen = len(b.corrections)
}

// act is one step of the bot: dodge a live E01 fan, else close in, else
// cast the rotation.
func (s *a10State) act() {
	b, t := s.b, now()
	mobAt, ok := b.ents[s.mob]
	if !ok {
		return
	}
	if s.dodge != nil && t < s.dodgeUntil && !s.noDodge {
		s.dodgeStep(t)
		return
	}
	s.dodge = nil
	me := b.at()
	if geom.Dist2(me, mobAt) > (s.reach+a10ReachTrimMM/2)*(s.reach+a10ReachTrimMM/2) {
		if !b.stunned && t-s.sent >= 2*a10SubmitMs {
			b.walk(approachPoint(me, mobAt, s.reach))
			s.sent = t
		}
		return
	}
	if b.moving || (t-s.probe >= a10ProbeMs && t >= b.lockedUntil && !b.stunned) {
		// stop, or report the predicted position now and then: the server
		// corrects a drift (DRIFT), as it would for a real client
		b.stop()
		s.probe = t
	}
	if b.stunned || t-s.lastSubmit < a10SubmitMs {
		return
	}
	skill := nextSkill(s.bar, b.readyAt, s.held, t)
	basicRecovery := b.lastCast != nil && b.lastCast.GetSkillId() == s.basic && t >= b.lastCast.GetCommitAtUnixMs()
	if t < b.lockedUntil && !(skill != "" && basicRecovery) {
		return
	}
	if skill == "" {
		skill = s.basic
	}
	b.cast(skill, s.mob, nil)
	s.lastSubmit = t
}

// dodgeStep steps out of the fan (cancelling an own cast still in windup)
// and holds there until the commit has passed.
func (s *a10State) dodgeStep(t int64) {
	b := s.b
	to, need := dodgePoint(*s.dodge, b.at(), dodgeMarginMM)
	if !need || b.stunned {
		return
	}
	if c := b.lastCast; c != nil && t < c.GetCommitAtUnixMs() && c.GetCastSeq() != 0 {
		b.cancelCast(c.GetCastSeq())
	}
	if (!b.moving || b.to != to) && t-s.sent >= a10SubmitMs {
		b.walk(to)
		s.sent = t
		if !s.dodged {
			s.f.dodgeMoves, s.dodged = s.f.dodgeMoves+1, true
		}
	}
}
