package scene_test

import (
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

var formalCombat struct {
	once   sync.Once
	bundle bind.Bundle
	kit    bind.TimelineKit
	book   *cast.Book
	base   attrs.Base
	snap   bind.Source
	err    error
}

type bindBundle = bind.Bundle

func combatKit(t testing.TB) (*cast.Book, bind.Bundle, bind.TimelineKit) {
	t.Helper()
	f := &formalCombat
	f.once.Do(func() {
		data := filepath.Join("..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			f.err = err
			return
		}
		snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(epoch)}).Load(filepath.Join(data, "config"))
		if err != nil {
			f.err = err
			return
		}
		f.snap = snap
		f.bundle = bind.Bind(snap)
		if f.kit, _, f.err = bind.Timeline(snap, f.bundle); f.err != nil {
			return
		}
		if f.base, f.err = attrs.BaseFrom(snap, f.bundle); f.err != nil {
			return
		}
		f.book, f.err = cast.NewBook(snap, f.bundle, f.kit)
	})
	if f.err != nil {
		t.Fatal(f.err)
	}
	return f.book, f.bundle, f.kit
}

// castRig is a scene with the cast machine, views and sync: a swordsman
// (character 9, conn c9) at node 3 with full MP, an onlooker player
// (character 8) and a dummy 2 m east.
type castRig struct {
	sc       *scene.Scene
	fr       *frames
	ev       *events
	pl, peer *entity.Entity
	dummy    *entity.Entity
	n        uint64
	seq      uint32
}

func newCastRig(t *testing.T, cfg cast.Config, sceneCfg scene.Config) *castRig {
	t.Helper()
	return newCastRigOn(t, flat{}, cfg, sceneCfg)
}

func newCastRigOn(t testing.TB, terr move.Terrain, cfg cast.Config, sceneCfg scene.Config) *castRig {
	t.Helper()
	bk, _, _ := combatKit(t)
	r := &castRig{fr: &frames{}, ev: &events{}}
	if sceneCfg.Skills == nil {
		sceneCfg.Skills = cast.New(bk, cfg)
	}
	sceneCfg.Downlink, sceneCfg.Telemetry = r.fr, r.ev
	sceneCfg.AOI = aoi.Config{Enter: 40_000, Leave: 44_000, Size: geom.Pt{X: 1_000_000, Y: 1_000_000}}
	budget := sceneCfg.Sync.BudgetBytes
	if budget == 0 {
		budget = 2048
	}
	sceneCfg.Sync = wsync.Config{MapID: "w01", TickHz: 20, BudgetBytes: budget}
	r.sc = newScene(t, terr, sceneCfg)
	add := func(e entity.Entity) *entity.Entity {
		e.Alive = true
		p, err := r.sc.Entities().Add(e)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	r.pl = add(entity.Entity{Kind: entity.Player, Character: 9, Conn: "c9", Move: move.NewMover(geom.Pt{X: start, Y: start}, 0, 0)})
	r.peer = add(entity.Entity{Kind: entity.Player, Character: 8, Conn: "c8", Move: move.NewMover(geom.Pt{X: start, Y: start + 5000}, 0, 0)})
	r.dummy = add(entity.Entity{Kind: entity.Monster, Template: "M101", Profile: entity.Profile{Rank: "NORMAL_MELEE"},
		Move: move.NewMover(geom.Pt{X: start + 2000, Y: start}, 0, 0)})
	for _, e := range []*entity.Entity{r.pl, r.peer, r.dummy} {
		setStat(e, attr.StatMPMax, 90)
		setStat(e, attr.StatHPMax, 1_000_000)
		e.Combat.MP, e.Combat.HP = 90, 1_000_000
	}
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: 3, Basic: "qmj_a0", Bar: []build.SkillID{"qmj_a1", "qmj_s1"}})
	r.tick() // snapshots
	r.fr.take()
	return r
}

func setStat(e *entity.Entity, id attr.StatID, v int64) {
	i, _ := id.Index()
	e.Stats.Values[i] = v
}

func (r *castRig) at() num.Millis { return num.Millis(50 * r.n) }

func (r *castRig) tick(cmds ...*pb.Envelope) {
	r.n++
	tk := zone.Tick{Seq: r.n, At: r.at()}
	for _, env := range cmds {
		r.sc.Command(tk, &port.Command{Character: 9, Conn: "c9", Envelope: env})
	}
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
}

func (r *castRig) submit(id string, target entity.ID) *pb.Envelope {
	r.seq++
	return &pb.Envelope{RequestId: "req-" + id, Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{
		CastSeq: r.seq, SkillId: id, TargetEntityId: uint64(target), Facing: &pb.Direction{AngleMdeg: 0}}}}
}

// updates are the tick updates among the frames, in send order (the
// syncer flushes players in ID order: the caster before the onlooker).
func updates(list []*pb.Envelope) []*pb.WorldTickUpdate {
	var out []*pb.WorldTickUpdate
	for _, env := range list {
		if u := env.GetWorldTickUpdate(); u != nil {
			out = append(out, u)
		}
	}
	return out
}

// A cast goes from submit to commit on the loop: the caster gets
// CastStarted with its cast_seq and a CASTING move lock, onlookers get it
// with cast_seq 0; at the commit point everyone sees SkillResolved, the
// caster its cooldown and the lock released; telemetry records both
// steps (combat.skill.cast_submitted, combat.skill.resolved).
func TestSceneCastFlow(t *testing.T) {
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01"})
	r.tick(r.submit("qmj_s1", r.dummy.ID))
	ups := updates(r.fr.take())
	if len(ups) != 2 {
		t.Fatalf("%d updates at the start, want caster and onlooker", len(ups))
	}
	mine, theirs := ups[0].GetEvents(), ups[1].GetEvents()
	started := func(evs []*pb.WorldEvent) *pb.CastStarted {
		for _, e := range evs {
			if c := e.GetCastStarted(); c != nil {
				return c
			}
		}
		return nil
	}
	cs := started(mine)
	if cs == nil || cs.CastSeq != 1 || cs.SkillId != "qmj_s1" || cs.WindupMs != 650 || cs.WindupRemainingMs != 650 || !cs.Interruptible || cs.TargetEntityId != uint64(r.dummy.ID) {
		t.Fatalf("caster's CastStarted %v", cs)
	}
	if o := started(theirs); o == nil || o.CastSeq != 0 || o.RootEventId != cs.RootEventId {
		t.Fatalf("onlooker's CastStarted %v", o)
	}
	if !hasLock(mine, pb.MoveLockReason_MOVE_LOCK_REASON_CASTING) {
		t.Errorf("no CASTING lock sync in %v", mine)
	}
	sub := r.ev.named("combat.skill.cast_submitted")
	if len(sub) != 1 || field(sub[0], "skill_id").Str != "qmj_s1" || field(sub[0], "cast_seq").Int != 1 ||
		field(sub[0], "resource_before").Int != 90 || field(sub[0], "target_type").Str != "ENEMY" || sub[0].TestMarked {
		t.Fatalf("cast_submitted %+v", sub)
	}
	for range 12 { // 650 ms windup: commit on the 13th tick after the start
		r.tick()
	}
	r.fr.take()
	r.tick()
	ups = updates(r.fr.take())
	if len(ups) != 2 {
		t.Fatalf("%d updates at the commit", len(ups))
	}
	res := func(evs []*pb.WorldEvent) *pb.SkillResolved {
		for _, e := range evs {
			if x := e.GetSkillResolved(); x != nil {
				return x
			}
		}
		return nil
	}
	if x := res(ups[0].GetEvents()); x == nil || x.Outcome != pb.CastOutcome_CAST_OUTCOME_COMMITTED || x.CastSeq != 1 {
		t.Fatalf("caster's SkillResolved %v", x)
	}
	if x := res(ups[1].GetEvents()); x == nil || x.CastSeq != 0 {
		t.Fatalf("onlooker's SkillResolved %v", x)
	}
	var cd *pb.CooldownSync
	for _, e := range ups[0].GetEvents() {
		if c := e.GetCooldownSync(); c != nil {
			cd = c
		}
	}
	if cd == nil || len(cd.Cooldowns) != 1 || cd.Cooldowns[0].SkillId != "qmj_s1" || cd.Cooldowns[0].TotalMs != 16000 {
		t.Errorf("cooldown sync %v", cd)
	}
	if !hasLock(ups[0].GetEvents()) {
		t.Errorf("lock not released: %v", ups[0].GetEvents())
	}
	rv := r.ev.named("combat.skill.resolved")
	if len(rv) != 1 || field(rv[0], "skill_id").Str != "qmj_s1" || !field(rv[0], "effective").Bool || field(rv[0], "interrupt_reason").Str != "" {
		t.Fatalf("resolved %+v", rv)
	}
	if r.pl.Combat.MP != 90-10 {
		t.Errorf("mp %d", r.pl.Combat.MP)
	}
}

// hasLock reports a MoveLockSync whose reasons equal want.
func hasLock(evs []*pb.WorldEvent, want ...pb.MoveLockReason) bool {
	for _, e := range evs {
		if l := e.GetMoveLockSync(); l != nil && slices.Equal(l.Reasons, want) {
			return true
		}
	}
	return false
}

// A refused submit answers the caster with an ErrorReply carrying the
// request ID and the code; nothing is cast or recorded.
func TestSceneCastRejected(t *testing.T) {
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01"})
	r.tick(r.submit("qmj_s2", r.dummy.ID)) // node 5 skill
	var reply *pb.Envelope
	for _, env := range r.fr.take() {
		if env.GetError() != nil {
			reply = env
		}
	}
	if reply == nil || reply.RequestId != "req-qmj_s2" || reply.GetError().Code != pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED {
		t.Fatalf("error reply %v", reply)
	}
	if r.pl.Cast.Active || len(r.ev.named("combat.skill.cast_submitted")) != 0 {
		t.Error("refused cast recorded")
	}
}

// Casts under a debug unlock carry the test mark in their records.
func TestSceneDebugCastIsTestMarked(t *testing.T) {
	r := newCastRig(t, cast.Config{DebugUnlock: true}, scene.Config{MapID: "w01"})
	r.pl.GMSession = true
	r.tick()
	tk := zone.Tick{Seq: r.n, At: r.at()}
	if got := r.sc.UnlockSkills(tk, r.pl, port.GMCaller{SessionID: "gm-1"}, true, nil); !slices.Contains(got, "qmj_s2") {
		t.Fatalf("unlocked %v", got)
	}
	if code := r.sc.Equip(tk, r.pl, []build.SkillID{"qmj_a2", "qmj_s1"}); code != 0 {
		t.Fatal(code)
	}
	r.tick(r.submit("qmj_a2", 0))
	sub := r.ev.named("combat.skill.cast_submitted")
	if len(sub) != 1 || !sub[0].TestMarked {
		t.Fatalf("debug cast not test-marked: %+v", sub)
	}
	for range 4 { // 200 ms windup
		r.tick()
	}
	if rv := r.ev.named("combat.skill.resolved"); len(rv) != 1 || !rv[0].TestMarked {
		t.Fatalf("debug resolve not test-marked: %+v", rv)
	}
}

// Every change of the bar or the unlocks sends the full skill view to the
// player (DEC-2026-131): GM unlock, equip, manual switch, node change,
// GM session end.
func TestSceneSelfSkillsChanged(t *testing.T) {
	r := newCastRig(t, cast.Config{DebugUnlock: true}, scene.Config{MapID: "w01"})
	r.pl.GMSession = true
	gm := port.GMCaller{SessionID: "gm-1"}
	view := func() *pb.SelfSkillsChanged {
		var v *pb.SelfSkillsChanged
		for _, u := range updates(r.fr.take()) {
			for _, e := range u.GetEvents() {
				if x := e.GetSelfSkillsChanged(); x != nil {
					v = x
				}
			}
		}
		return v
	}
	step := func(f func(tk zone.Tick)) *pb.SelfSkillsChanged {
		r.n++
		tk := zone.Tick{Seq: r.n, At: r.at()}
		f(tk)
		for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
			r.sc.Phase(tk, p)
		}
		return view()
	}
	v := step(func(tk zone.Tick) { r.sc.UnlockSkills(tk, r.pl, gm, true, nil) })
	if v == nil || !slices.Contains(v.UnlockedSkillIds, "qmj_q2") || v.ManualId != "qmj_sha" || v.BasicAttackSkillId != "qmj_a0" {
		t.Fatalf("after unlock %v", v)
	}
	v = step(func(tk zone.Tick) { r.sc.SwitchManual(tk, r.pl, gm, "qmj_qing") })
	if v == nil || v.ManualId != "qmj_qing" {
		t.Fatalf("after switch %v", v)
	}
	v = step(func(tk zone.Tick) { r.sc.Equip(tk, r.pl, []build.SkillID{"qmj_q1", "qmj_q2"}) })
	if v == nil || !slices.Equal(v.EquippedSkillIds, []string{"qmj_q1", "qmj_q2"}) || len(v.Skills) == 0 || v.Skills[0].SkillId != "qmj_a0" {
		t.Fatalf("after equip %v", v)
	}
	v = step(func(tk zone.Tick) { r.sc.EndGMSession(tk, "gm-1") })
	if v == nil || v.ManualId != "qmj_sha" || slices.Contains(v.UnlockedSkillIds, "qmj_q2") || !slices.Equal(v.EquippedSkillIds, []string{"qmj_a1", "qmj_s1"}) {
		t.Fatalf("after the GM session %v", v)
	}
	v = step(func(tk zone.Tick) { r.sc.SetNode(tk, r.pl, 5) })
	if v == nil || !slices.Contains(v.UnlockedSkillIds, "qmj_s2") {
		t.Fatalf("after reaching node 5 %v", v)
	}
	if v := step(func(zone.Tick) {}); v != nil {
		t.Errorf("view sent without a change: %v", v)
	}
}

// The snapshot carries the skill view, the move locks, the cast in
// progress and the monster rank; corrections carry their tick.
func TestSceneSnapshotFields(t *testing.T) {
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01"})
	r.tick(r.submit("qmj_s1", r.dummy.ID))
	snap := r.sc.Snapshot(r.pl, pb.SnapshotReason_SNAPSHOT_REASON_RESUME)
	self := snap.GetSelf()
	var ids []string
	for _, d := range self.GetSkills() {
		ids = append(ids, d.SkillId)
	}
	if !slices.Equal(ids, []string{"qmj_a0", "qmj_a1", "qmj_s1", "qmj_a2", "qmj_a3", "qmj_q1"}) || self.GetRealmNode() != 3 ||
		!slices.Equal(self.GetEquippedSkillIds(), []string{"qmj_a1", "qmj_s1"}) || self.GetManualId() != "qmj_sha" {
		t.Fatalf("self skills %v node %d bar %v", ids, self.GetRealmNode(), self.GetEquippedSkillIds())
	}
	if !slices.Equal(self.GetMoveLocks(), []pb.MoveLockReason{pb.MoveLockReason_MOVE_LOCK_REASON_CASTING}) {
		t.Errorf("move locks %v", self.GetMoveLocks())
	}
	if c := self.GetCasting(); c == nil || c.CastSeq != 1 || c.WindupRemainingMs != 650 {
		t.Errorf("self casting %v", c)
	}
	var mob *pb.EntityAppearance
	for _, a := range snap.GetVisible() {
		if a.GetRef().GetEntityId() == uint64(r.dummy.ID) {
			mob = a
		}
	}
	if mob == nil || mob.Rank != pb.MonsterRank_MONSTER_RANK_NORMAL_MELEE {
		t.Errorf("dummy appearance %v", mob)
	}
	// A move refused while casting is corrected with its tick.
	r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: dir(1, 0)}})
	var corr *pb.PositionCorrection
	for _, u := range updates(r.fr.take()) {
		if u.Correction != nil {
			corr = u.Correction
		}
	}
	if corr == nil || corr.Reason != pb.CorrectionReason_CORRECTION_REASON_ACTION_LOCKED || corr.ServerTick != r.n {
		t.Fatalf("correction %v at tick %d", corr, r.n)
	}
}
