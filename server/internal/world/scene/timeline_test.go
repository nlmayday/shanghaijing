package scene_test

import (
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

type castTime struct {
	kind  string
	at    num.Millis
	skill string
}

// The runtime and the P0 timeline kernel (timeline.Run) cast the same
// skill configuration at the same times: a node-3 swordsman with its three
// core skills by priority and the basic attack in between, 60 s on a
// dummy, mana-bound towards the end (P1-A09 完成标准).
func TestRuntimeMatchesTimelineOnDummy(t *testing.T) {
	bk, bundle, kit := combatKit(t)
	const node = build.Node(3)
	bar := []build.SkillID{"qmj_a1", "qmj_a2", "qmj_a3"}
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01"})
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: node, Basic: "qmj_a0", Bar: bar})
	bodyOf(t, bundle, r.pl, node)
	bodyOf(t, bundle, r.dummy, node) // any body with node anchors; it never dies

	mk := kit.Manuals["qmj_sha"]
	a := timeline.Combatant{ID: "a", Side: 0, Snapshot: &r.pl.Stats, BasicAttack: mk.Basic,
		Loadout: build.Loadout{Node: node, Class: "qmj", Manual: "qmj_sha", SkillBar: bar},
		Policy:  timeline.Policy{Kind: timeline.PolicyPriority, Priority: bar}}
	for _, id := range bar {
		a.SkillBar = append(a.SkillBar, mk.Skills[id])
	}
	dummy := r.dummy.Stats
	an, _ := realm.Anchors(bundle.Realm.Params, node)
	a.Anchors = an
	b := timeline.Combatant{ID: "b", Side: 1, Snapshot: &dummy, Undying: true, Anchors: an}
	p := kit.Params
	p.Step = 50 // the world loop's tick (world_runtime.tick_hz 20)
	const limit = num.Millis(60_000)
	res, err := timeline.Run(p, timeline.Scenario{Kind: "dummy", Scene: combat.ScenePVE, TimeLimit: limit, Seed: 1}, []timeline.Combatant{a, b})
	if err != nil {
		t.Fatal(err)
	}
	var want []castTime
	for _, e := range res.Events {
		if e.Source == "a" && (e.Kind == timeline.EventCast || e.Kind == timeline.EventCommit) {
			want = append(want, castTime{string(e.Kind), e.At, string(e.Skill)})
		}
	}

	t0 := r.at() + 50
	for r.at() < t0+limit {
		var cmds []*pb.Envelope
		for _, id := range bar {
			cmds = append(cmds, r.submit(string(id), 0))
		}
		cmds = append(cmds, r.submit("qmj_a0", r.dummy.ID))
		r.tick(cmds...)
	}
	var got []castTime
	started := map[string]num.Millis{}
	for _, e := range r.ev.list {
		at := num.Millis(e.OccurredUnixMs) - t0
		switch {
		case e.Name == "combat.skill.cast_submitted":
			started[field(e, "skill_id").Str] = at
			got = append(got, castTime{"cast", at, field(e, "skill_id").Str})
		case e.Name == "combat.skill.resolved" && field(e, "effective").Bool:
			// resolved is the end of the recovery, or earlier when a skill
			// cut a basic attack's recovery (DEC-2026-150); the commit point
			// is the cast's start plus its commit_at.
			id := field(e, "skill_id").Str
			en, _ := bk.Entry(build.SkillID(id))
			got = append(got, castTime{"commit", started[id] + en.Contract.CommitAt, id})
		}
	}
	if len(want) < 40 {
		t.Fatalf("timeline cast only %d events", len(want))
	}
	if !slices.Equal(got, want) {
		n := min(len(got), len(want))
		for i := range n {
			if got[i] != want[i] {
				t.Fatalf("event %d: runtime %+v, timeline %+v (runtime %d events, timeline %d)", i, got[i], want[i], len(got), len(want))
			}
		}
		t.Fatalf("runtime %d events, timeline %d", len(got), len(want))
	}
}

// bodyOf gives e the swordsman's bare body at node through the realm
// provider and fills HP and MP.
func bodyOf(t *testing.T, b bindBundle, e *entity.Entity, node build.Node) {
	t.Helper()
	ag, err := attrs.New(b.Attr.Params)
	if err != nil {
		t.Fatal(err)
	}
	an, err := realm.Anchors(b.Realm.Params, node)
	if err != nil {
		t.Fatal(err)
	}
	e.Attrs.SetAnchors(an)
	e.Attrs.Put(attrs.Realm{Params: b.Realm.Params, Node: node, Class: "qmj", Base: formalCombat.base})
	if ok, err := ag.Refresh(e); !ok || err != nil {
		t.Fatal(ok, err)
	}
	attrs.Fill(e)
	if mp, _ := e.Stats.Get(attr.StatMPMax); mp == 0 {
		t.Fatal("no MP")
	}
}
