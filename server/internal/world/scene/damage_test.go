package scene_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

var testSession = session.Rules{PVE: 5000, PVP: 10000}

// damageRig is a cast rig with the resolver and the combat state on: the
// swordsman has average attack 100, the dummy DEF 60 at a node with K 100.
func newDamageRig(t *testing.T) (*castRig, *[]resolve.Detail) {
	t.Helper()
	_, b, _ := combatKit(t)
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	var log []resolve.Detail
	rules := testSession
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01", Resolver: res, Session: &rules,
		DamageLog: func(d *resolve.Detail) { log = append(log, d.Clone()) }})
	setStat(r.pl, attr.StatAtkMin, 100)
	setStat(r.pl, attr.StatAtkMax, 100)
	setStat(r.pl, attr.StatCritMult, 15000)
	setStat(r.dummy, attr.StatDef, 60)
	r.dummy.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	return r, &log
}

func damageEvents(list []*pb.Envelope) []*pb.DamageDealt {
	var out []*pb.DamageDealt
	for _, u := range updates(list) {
		for _, e := range u.GetEvents() {
			if d := e.GetDamageDealt(); d != nil {
				out = append(out, d)
			}
		}
	}
	return out
}

// A basic attack's commit settles its hit through the formula library:
// the dummy loses exactly what combat.ResolveHit and ApplyDamage give for
// the cast's root event, hit 1, PVE; everyone seeing the dummy gets
// DamageDealt; combat.damage.applied and the debug log carry the detail.
func TestSceneSettlesDamage(t *testing.T) {
	r, log := newDamageRig(t)
	_, b, _ := combatKit(t)
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	r.ticks(5) // 100 ms windup and 150 ms recovery (DEC-2026-148⑥)
	frames := r.fr.take()
	_, res := castEvents(frames)
	if res == nil {
		t.Fatal("basic attack did not resolve")
	}
	want, err := combat.ResolveHit(b.Combat.Params, combat.HitInput{EventID: res.RootEventId, HitSeq: 1, Attacker: r.pl.Stats, Target: r.dummy.Stats,
		TargetAnchors: attr.NodeAnchors{K: 100}, Skill: "qmj_a0", Coefficient: 10000, DamageType: "DIRECT", Scene: combat.ScenePVE,
		Blockable: true, CanCrit: true}, contract.PlatformStreams{})
	if err != nil {
		t.Fatal(err)
	}
	if want.Final <= 0 || r.dummy.Combat.HP != 1_000_000-want.Final {
		t.Fatalf("dummy HP %d, want %d − %d", r.dummy.Combat.HP, 1_000_000, want.Final)
	}
	dd := damageEvents(frames)
	if len(dd) != 2 { // the caster's frame and the onlooker's
		t.Fatalf("damage events %v", dd)
	}
	d := dd[0]
	if d.RootEventId != res.RootEventId || d.EventId == 0 || d.SourceEntityId != uint64(r.pl.ID) || d.TargetEntityId != uint64(r.dummy.ID) ||
		d.SkillId != "qmj_a0" || d.DamageType != "DIRECT" || d.HpDamage != want.Final || d.TargetHpAfter != r.dummy.Combat.HP || d.Critical != want.Critical {
		t.Fatalf("DamageDealt %v", d)
	}
	// Rolls the runtime did not derive (DEC-2026-135①: chance 0) keep their
	// step, value and stream name without algorithm or draws.
	want.Rolls = slices.Clone(want.Rolls)
	for i := range want.Rolls {
		if len(*log) == 1 && i < len((*log)[0].Hit.Rolls) && (*log)[0].Hit.Rolls[i].Stream.Algorithm == "" {
			s := want.Rolls[i].Stream
			want.Rolls[i].Stream = rng.Audit{Purpose: s.Purpose, EventID: s.EventID, Seq: s.Seq, Tag: s.Tag}
		}
	}
	if len(*log) != 1 || !reflect.DeepEqual((*log)[0].Hit, want) {
		t.Fatalf("debug log %+v, want hit %+v", *log, want)
	}
	tm := r.ev.named("combat.damage.applied")
	if len(tm) != 1 || field(tm[0], "hp_damage").Int != want.Final || field(tm[0], "raw").Int != want.Raw ||
		field(tm[0], "formula_version").Str != want.FormulaVersion || field(tm[0], "skill_id").Str != "qmj_a0" ||
		field(tm[0], "target_entity").Int != int64(r.dummy.ID) || field(tm[0], "critical").Bool != want.Critical {
		t.Fatalf("combat.damage.applied %+v", tm)
	}
}

// Hitting a monster puts the player in combat (combat.session.started);
// 5 s with no qualifying event takes it out (combat.session.ended).
func TestSceneCombatState(t *testing.T) {
	r, _ := newDamageRig(t)
	if r.sc.InCombat(r.pl) {
		t.Fatal("in combat before any event")
	}
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	r.ticks(2) // the hit lands at the end of the 100 ms windup (DEC-2026-148⑥)
	hitAt := r.at()
	if !r.sc.InCombat(r.pl) {
		t.Fatal("not in combat after hitting a monster")
	}
	if r.sc.InCombat(r.peer) {
		t.Fatal("onlooker in combat")
	}
	st := r.ev.named("combat.session.started")
	if len(st) != 1 || field(st[0], "combat_id").Int == 0 || field(st[0], "scene_type").Str != "PVE" {
		t.Fatalf("session started %+v", st)
	}
	for r.at() < hitAt+5000-50 {
		r.tick()
	}
	if !r.sc.InCombat(r.pl) || len(r.ev.named("combat.session.ended")) != 0 {
		t.Fatal("left combat before 5 s")
	}
	r.tick()
	if r.sc.InCombat(r.pl) {
		t.Fatal("still in combat 5 s after the last event")
	}
	end := r.ev.named("combat.session.ended")
	// The session began at the cast start, its last event is the hit 100 ms later.
	if len(end) != 1 || field(end[0], "duration_ms").Int != 5000+100 || field(end[0], "end_reason").Str != "OUT_OF_COMBAT" ||
		field(end[0], "combat_id").Int != field(st[0], "combat_id").Int {
		t.Fatalf("session ended %+v", end)
	}
}

// The client submits intents only: no uplink message has a damage, HP or
// crit field, so a client claiming a result cannot even be parsed.
func TestUplinkHasNoDamageFields(t *testing.T) {
	uplink := []proto.Message{&pb.SkillSubmit{}, &pb.SkillCancel{}, &pb.MoveIntent{}, &pb.MoveStop{}, &pb.RespawnRequest{}, &pb.EnterWorldRequest{}, &pb.HandshakeRequest{}, &pb.Heartbeat{}}
	seen := map[protoreflect.FullName]bool{}
	var walk func(md protoreflect.MessageDescriptor)
	walk = func(md protoreflect.MessageDescriptor) {
		if seen[md.FullName()] {
			return
		}
		seen[md.FullName()] = true
		fs := md.Fields()
		for i := range fs.Len() {
			f := fs.Get(i)
			name := strings.ToLower(string(f.Name()))
			for _, bad := range []string{"damage", "hp", "crit", "heal", "shield"} {
				if strings.Contains(name, bad) {
					t.Errorf("%s has field %s", md.FullName(), f.Name())
				}
			}
			if f.Message() != nil {
				walk(f.Message())
			}
		}
	}
	for _, m := range uplink {
		walk(m.ProtoReflect().Descriptor())
	}
	err := protojson.Unmarshal([]byte(`{"castSeq":1,"skillId":"qmj_a0","damage":99999}`), &pb.SkillSubmit{})
	if err == nil {
		t.Fatal("a SkillSubmit with a damage field parsed")
	}
}

// GM invincibility keeps the target's HP (P1-D07): the hit still settles and
// is logged, and the DamageDealt everyone sees carries the HP the target
// really has, so a client bar does not dip until the next sync.
func TestInvincibleDamageReportsKeptHP(t *testing.T) {
	r, _ := newDamageRig(t)
	r.sc.SetInvincible(r.dummy, "gm-s", true)
	before := r.dummy.Combat.HP
	r.tick(r.submit("qmj_a0", r.dummy.ID))
	r.ticks(5)
	ds := damageEvents(r.fr.take())
	if len(ds) == 0 || ds[0].GetHpDamage() <= 0 {
		t.Fatalf("no settled hit: %v", ds)
	}
	if r.dummy.Combat.HP != before || ds[0].GetTargetHpAfter() != before || ds[0].GetLethal() {
		t.Fatalf("HP %d, event hp_after %d lethal %v, want both %d", r.dummy.Combat.HP, ds[0].GetTargetHpAfter(), ds[0].GetLethal(), before)
	}
}
