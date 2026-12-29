package scene_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// overlaySource is the formal configuration with behavior_id set on some
// skills rows and extra effects rows (the formal data has no behaviour
// modules yet).
type overlaySource struct {
	bind.Source
	behaviors map[string]string
	effects   []map[string]any
	// skillCols overrides columns of skills rows by row ID.
	skillCols map[string]map[string]any
}

func (o overlaySource) ActiveRows(table string) []map[string]any {
	rows := o.Source.ActiveRows(table)
	switch table {
	case "skill/skills":
		out := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			id := fmt.Sprint(r["id"])
			if b, ok := o.behaviors[id]; ok {
				r = maps.Clone(r)
				r["behavior_id"] = b
			}
			if cols, ok := o.skillCols[id]; ok {
				r = maps.Clone(r)
				maps.Copy(r, cols)
			}
			out = append(out, r)
		}
		return out
	case "skill/effects":
		return append(slices.Clone(rows), o.effects...)
	}
	return rows
}

// logSink records error and warning logs.
type logSink struct{ errs, warns []string }

func (l *logSink) Debug(context.Context, string, ...slog.Attr) {}
func (l *logSink) Info(context.Context, string, ...slog.Attr)  {}
func (l *logSink) Warn(_ context.Context, msg string, a ...slog.Attr) {
	l.warns = append(l.warns, logLine(msg, a))
}
func (l *logSink) Error(_ context.Context, msg string, a ...slog.Attr) {
	l.errs = append(l.errs, logLine(msg, a))
}

func logLine(msg string, a []slog.Attr) string {
	parts := []string{msg}
	for _, x := range a {
		parts = append(parts, x.String())
	}
	return strings.Join(parts, " ")
}
func (l *logSink) With(...slog.Attr) log.Logger { return l }

// behaveRig is a damage rig whose book carries behaviour keys and whose
// scene holds reg.
type behaveRig struct {
	*castRig
	log  *[]resolve.Detail
	logs *logSink
	evs  *[]api.Event
	// res is the scene's resolver (tests force crits with SetControl).
	res *resolve.Resolver
}

type behaveOpts struct {
	reg       *api.Registry
	behaviors map[string]string
	effects   []map[string]any
	terrain   move.Terrain
	attr      bool
}

func newBehaveRig(t testing.TB, o behaveOpts) *behaveRig {
	t.Helper()
	_, b, kit := combatKit(t)
	bk, err := cast.NewBook(overlaySource{Source: formalCombat.snap, behaviors: o.behaviors, effects: o.effects}, b, kit)
	if err != nil {
		t.Fatal(err)
	}
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	br := &behaveRig{log: &[]resolve.Detail{}, logs: &logSink{}, evs: &[]api.Event{}, res: res}
	rules := testSession
	cfg := scene.Config{MapID: "w01", Resolver: res, Session: &rules, Skills: cast.New(bk, cast.Config{}),
		Behaviors: o.reg, Log: br.logs, Events: func(_ num.Millis, ev api.Event) { *br.evs = append(*br.evs, ev) },
		DamageLog: func(d *resolve.Detail) { *br.log = append(*br.log, d.Clone()) }}
	if o.attr {
		p := b.Attr.Params
		cfg.Attr = &p
	}
	terr := o.terrain
	if terr == nil {
		terr = flat{}
	}
	br.castRig = newCastRigOn(t, terr, cast.Config{}, cfg)
	r := br.castRig
	r.sc.SetLoadout(r.pl, entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: 5, Basic: "qmj_a0",
		Bar: []build.SkillID{"qmj_a1", "qmj_a2", "qmj_a3", "qmj_s1"}})
	if o.attr {
		bodyOf(t, b, r.pl, 5)
	} else {
		setStat(r.pl, attr.StatAtkMin, 100)
		setStat(r.pl, attr.StatAtkMax, 100)
		setStat(r.pl, attr.StatCritMult, 15000)
	}
	setStat(r.dummy, attr.StatDef, 60)
	r.dummy.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	return br
}

// probe is a skill behaviour that records its timings and runs optional
// capability calls.
type probe struct {
	api.BaseSkill
	name   string
	calls  *[]string
	commit func(api.Context, api.Cast) error
	hit    func(api.Context, api.Cast, api.EntityID) error
}

func (p probe) rec(f string, a ...any) { *p.calls = append(*p.calls, p.name+" "+fmt.Sprintf(f, a...)) }

func (p probe) Validate(ctx api.Context, c api.Cast) error {
	p.rec("validate %d", c.Caster)
	return nil
}

func (p probe) OnCommit(ctx api.Context, c api.Cast) error {
	p.rec("commit %d", c.Caster)
	if p.commit != nil {
		return p.commit(ctx, c)
	}
	return nil
}

func (p probe) OnHit(ctx api.Context, c api.Cast, tgt api.EntityID) error {
	p.rec("hit %d→%d", c.Caster, tgt)
	if p.hit != nil {
		return p.hit(ctx, c, tgt)
	}
	return p.BaseSkill.OnHit(ctx, c, tgt)
}

func (p probe) OnEnd(ctx api.Context, c api.Cast, o api.CastOutcome) { p.rec("end %d %d", c.Caster, o) }

func registry(t testing.TB, mods map[api.BehaviorID]api.SkillBehavior, handlers map[api.HandlerID]api.EffectHandler) *api.Registry {
	t.Helper()
	reg := api.NewRegistry()
	for k, m := range mods {
		if err := reg.RegisterSkill(k, m); err != nil {
			t.Fatal(err)
		}
	}
	for k, h := range handlers {
		if err := reg.RegisterEffect(k, h); err != nil {
			t.Fatal(err)
		}
	}
	return reg
}

func (r *castRig) ticks(n int) {
	for range n {
		r.tick()
	}
}

// A skill without behavior_id settles by its configuration alone: 破军斩
// deals its damage to the dummy in its sector; 御剑冲 puts its configured
// shield (max HP × 12%) and super armour (800 ms) on the caster and
// records combat.effect.applied for both.
func TestGenericBehaviorFromConfig(t *testing.T) {
	r := newBehaveRig(t, behaveOpts{})
	r.tick(r.cast("qmj_a3", 0, 0))
	r.ticks(8)
	if len(*r.log) != 1 || (*r.log)[0].Target != r.dummy.ID || (*r.log)[0].Applied.HPDamage <= 0 {
		t.Fatalf("破军斩 settlements %+v", *r.log)
	}
	r.tick(r.cast("qmj_a2", 0, 0))
	r.ticks(4) // 200 ms windup
	if len(r.pl.Combat.Shields) != 1 || r.pl.Combat.Shields[0].Remaining != 120_000 {
		t.Fatalf("shields %+v, want one of 120000", r.pl.Combat.Shields)
	}
	if r.sc.Stacks(nil, r.pl, "super_armor") != 1 || !r.sc.HasTag(r.pl, "SUPER_ARMOR") {
		t.Fatal("no super armour after 御剑冲")
	}
	applied := r.ev.named("combat.effect.applied")
	var ids []string
	for _, ev := range applied {
		ids = append(ids, field(ev, "effect_id").Str)
	}
	if !slices.Equal(ids, []string{"qmj_a2_shield", "qmj_a2_super_armor"}) {
		t.Fatalf("effects applied %v", ids)
	}
	r.ticks(17) // 850 ms later the super armour has expired
	if r.sc.Stacks(nil, r.pl, "super_armor") != 0 || r.sc.HasTag(r.pl, "SUPER_ARMOR") {
		t.Fatal("super armour outlived its 800 ms")
	}
}

// A registered behaviour is called at validate, commit, each hit and end,
// in that order; casts in the same tick are dispatched in entity order
// whatever the command order, and a replay gives the same sequence.
func TestBehaviorTimingsOrdered(t *testing.T) {
	run := func() []string {
		var calls []string
		reg := registry(t, map[api.BehaviorID]api.SkillBehavior{"probe": probe{name: "p", calls: &calls}}, nil)
		r := newBehaveRig(t, behaveOpts{reg: reg, behaviors: map[string]string{"qmj_a1": "probe"}})
		r.sc.SetLoadout(r.peer, entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: 5, Basic: "qmj_a0", Bar: []build.SkillID{"qmj_a1"}})
		r.n++
		tk := zone.Tick{Seq: r.n, At: r.at()}
		peer := r.cast("qmj_a1", 0, 0)
		r.sc.Command(tk, &port.Command{Character: 8, Conn: "c8", Envelope: peer})
		r.sc.Command(tk, &port.Command{Character: 9, Conn: "c9", Envelope: r.cast("qmj_a1", 0, 0)})
		for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
			r.sc.Phase(tk, p)
		}
		r.ticks(6)
		return calls
	}
	want := []string{"p validate 2", "p validate 1", "p commit 1", "p hit 1→3", "p end 1 1", "p commit 2", "p end 2 1"}
	got := run()
	if !slices.Equal(got, want) {
		t.Fatalf("calls %q, want %q", got, want)
	}
	if again := run(); !slices.Equal(again, got) {
		t.Fatalf("replay %q, first %q", again, got)
	}
}

// capabilityRig registers one probe on 斩风 (qmj_a1) running commit, casts
// it and lets it finish.
func capabilityRig(t *testing.T, o behaveOpts, skill string, commit func(api.Context, api.Cast) error) *behaveRig {
	t.Helper()
	var calls []string
	o.reg = registry(t, map[api.BehaviorID]api.SkillBehavior{"probe": probe{name: "p", calls: &calls, commit: commit}}, nil)
	if o.behaviors == nil {
		o.behaviors = map[string]string{}
	}
	o.behaviors[skill] = "probe"
	return newBehaveRig(t, o)
}

func (r *behaveRig) castFully(skill string) {
	r.tick(r.cast(skill, 0, 0))
	r.ticks(12)
}

func TestContextDamage(t *testing.T) {
	var rep api.DamageReport
	var err error
	r := capabilityRig(t, behaveOpts{}, "qmj_a1", func(ctx api.Context, c api.Cast) error {
		rep, err = ctx.Damage(api.DamageSpec{Target: api.EntityID(3), From: api.SettleRef{Skill: "qmj_a3"}})
		return err
	})
	hp := r.dummy.Combat.HP
	r.castFully("qmj_a1")
	if err != nil || rep.Applied.HPDamage <= 0 || rep.Target != 3 {
		t.Fatalf("damage %+v, %v", rep, err)
	}
	var dealt int64
	for _, d := range *r.log {
		dealt += d.Applied.HPDamage
	}
	if hp-r.dummy.Combat.HP != dealt || len(*r.log) != 2 {
		t.Fatalf("dummy lost %d, log %d entries dealing %d", hp-r.dummy.Combat.HP, len(*r.log), dealt)
	}
	if (*r.log)[0].Skill != "qmj_a3" || (*r.log)[0].EventID != (*r.log)[1].EventID || (*r.log)[0].HitSeq == (*r.log)[1].HitSeq {
		t.Fatalf("module damage detail %+v / generic %+v", (*r.log)[0], (*r.log)[1])
	}
}

// wallAt blocks every segment crossing x = X and makes a pit around P.
type wallAt struct {
	flat
	x   int64
	pit geom.Pt
}

func (w wallAt) SegmentBlocked(a, b geom.Pt) bool {
	return w.x != 0 && (a.X-w.x)*(b.X-w.x) <= 0
}

func (w wallAt) Standable(p geom.Pt) bool {
	return w.pit == (geom.Pt{}) || geom.Dist2(p, w.pit) > 200*200
}

// Context.Displace is for modules of skills without a kernel displacement
// (no movement_rule; DEC-2026-141②): 斩风 here, limited by the single
// displacement limit. SEC-003 as DEC-2026-141② restates it: a wall stops
// the mover at the last standable point before it, an unstandable end
// walks back along the line to the nearest standable point, and only
// without one nothing moves (ErrDestinationBlocked).
func TestContextDisplace(t *testing.T) {
	bk, _, _ := combatKit(t)
	limit := int64(bk.Skill().MaxDisplacement)
	cases := []struct {
		name    string
		terrain move.Terrain
		toward  int64
		wantX   int64
		blocked bool
	}{
		{"clamped to the displacement limit", flat{}, limit + 4000, start + limit, false},
		{"short of the limit", flat{}, 1500, start + 1500, false},
		{"stops before a wall", wallAt{x: start + 1000}, 1500, start + 900, false},
		{"walks back out of a pit", wallAt{pit: geom.Pt{X: start + 1500, Y: start}}, 1500, start + 1200, false},
		{"nowhere to stand", allPit{}, 1500, start, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var res api.DisplaceResult
			var err error
			r := capabilityRig(t, behaveOpts{terrain: tc.terrain}, "qmj_a1", func(ctx api.Context, c api.Cast) error {
				res, err = ctx.Displace(api.DisplaceSpec{Mover: c.Caster, Toward: api.Vec2{X: num.Millimetres(start + tc.toward), Y: start}})
				return nil
			})
			r.sc.Place(r.dummy, geom.Pt{X: start, Y: start + 20_000}) // out of the way
			r.castFully("qmj_a1")
			if tc.blocked != errors.Is(err, api.ErrDestinationBlocked) {
				t.Fatalf("err %v, blocked %v", err, tc.blocked)
			}
			if p := r.pl.Move.Pos(); p.X != tc.wantX || p.Y != start {
				t.Fatalf("caster at %+v, want x %d", p, tc.wantX)
			}
			if !tc.blocked && (int64(res.To.X) != tc.wantX || int64(res.Distance) != tc.wantX-start) {
				t.Fatalf("result %+v", res)
			}
		})
	}
}

func TestContextShieldCap(t *testing.T) {
	var rep api.ShieldReport
	var err error
	r := capabilityRig(t, behaveOpts{}, "qmj_a1", func(ctx api.Context, c api.Cast) error {
		rep, err = ctx.Shield(api.ShieldSpec{Target: c.Caster, From: api.SettleRef{Effect: "qmj_a2_shield"}})
		return err
	})
	setStat(r.pl, attr.StatShieldBonus, 30_000) // ×4: 48% of max HP before the cap
	r.castFully("qmj_a1")
	_, b, _ := combatKit(t)
	limit, _ := b.Combat.Params.Heal.ShieldSingleCap.Apply(1_000_000, num.Floor)
	if err != nil || rep.Result.Effective != limit || rep.Result.Raw <= limit {
		t.Fatalf("shield %+v (%v), single cap %d", rep.Result, err, limit)
	}
	if len(r.pl.Combat.Shields) != 1 || r.pl.Combat.Shields[0].Remaining != limit {
		t.Fatalf("shields %+v", r.pl.Combat.Shields)
	}
}

// Super armour is a tag the kernel reads. It does not stop an interrupt
// (05 §7.0: 霸体不自动免疫打断, P2-A02; P1 had it blocking interrupts): the
// windup of a super-armoured caster breaks like any other.
func TestContextSuperArmor(t *testing.T) {
	r := capabilityRig(t, behaveOpts{}, "qmj_a1", func(ctx api.Context, c api.Cast) error {
		return ctx.ApplyEffect(api.EffectSpec{Target: c.Caster, Effect: "qmj_a2_super_armor"})
	})
	interrupted := func() bool {
		r.tick(r.cast("qmj_s1", r.dummy.ID, 0)) // 650 ms interruptible windup
		if err := r.sc.Interrupt(zone.Tick{Seq: r.n, At: r.at()}, r.pl, 100); err != nil {
			t.Fatal(err)
		}
		was := !r.pl.Cast.Active
		r.ticks(40)
		return was
	}
	r.tick(r.cast("qmj_a1", 0, 0))
	r.ticks(5)
	if !r.sc.HasTag(r.pl, "SUPER_ARMOR") {
		t.Fatal("no super armour tag")
	}
	if !interrupted() {
		t.Fatal("super armour stopped the interrupt")
	}
	if !interrupted() {
		t.Fatal("interrupt without super armour failed")
	}
}

func TestContextSchoolResource(t *testing.T) {
	var got []int
	var errNot error
	r := capabilityRig(t, behaveOpts{}, "qmj_a1", func(ctx api.Context, c api.Cast) error {
		for _, d := range []int{5, -1} {
			n, err := ctx.AddSchoolResource(c.Caster, "sword_qi", d)
			if err != nil {
				return err
			}
			got = append(got, n)
		}
		got = append(got, ctx.Stacks(c.Caster, "sword_qi"))
		_, errNot = ctx.AddSchoolResource(c.Caster, "shield", 1)
		return nil
	})
	r.castFully("qmj_a1")
	if !slices.Equal(got, []int{3, 2, 2}) || errNot == nil {
		t.Fatalf("layers %v, non-resource error %v", got, errNot)
	}
	if r.sc.Stacks(r.pl, r.pl, "sword_qi") != 2 {
		t.Fatal("kernel does not see the layers")
	}
}

// flawBonus provides +10% damage against targets with 破绽 (rule D3 way 1,
// a source with a condition tag).
type flawBonus struct{ api.BaseEffect }

func (flawBonus) Sources(_ api.EffectInstance, buf []attr.Source) []attr.Source {
	return append(buf, attr.Source{ID: "test.flaw_bonus", Stat: attr.StatDamageBonus, Kind: attr.KindFixed,
		Layer: attr.LayerCombat, Conditions: []attr.ConditionTag{"TARGET_HAS_FLAW"}, Raw: 1000})
}

func bonusRatio(t *testing.T, h combat.HitResult) float64 {
	t.Helper()
	var crit, bonus float64
	for _, s := range h.Steps {
		switch s.Step {
		case combat.StepCrit:
			crit = s.Value
		case combat.StepDamageBonus:
			bonus = s.Value
		}
	}
	if crit == 0 {
		t.Fatal("no crit step")
	}
	return bonus / crit
}

func TestContextConditionalBonus(t *testing.T) {
	var calls []string
	var plain, flawed api.DamageReport
	strike := probe{name: "s", calls: &calls, commit: func(ctx api.Context, c api.Cast) error {
		var err error
		if plain, err = ctx.Damage(api.DamageSpec{Target: 3, From: api.SettleRef{Skill: "qmj_a3"}}); err != nil {
			return err
		}
		if _, err = ctx.AddSchoolResource(3, "flaw", 1); err != nil {
			return err
		}
		flawed, err = ctx.Damage(api.DamageSpec{Target: 3, From: api.SettleRef{Skill: "qmj_a3"}})
		return err
	}}
	buff := probe{name: "b", calls: &calls, commit: func(ctx api.Context, c api.Cast) error {
		return ctx.ApplyEffect(api.EffectSpec{Target: c.Caster, Effect: "test_flaw_bonus"})
	}}
	reg := registry(t, map[api.BehaviorID]api.SkillBehavior{"buff": buff, "strike": strike},
		map[api.HandlerID]api.EffectHandler{"test_flaw_bonus": flawBonus{}})
	r := newBehaveRig(t, behaveOpts{reg: reg, attr: true, behaviors: map[string]string{"qmj_a1": "buff", "qmj_a3": "strike"},
		effects: []map[string]any{{"id": "test_flaw_bonus", "effect_id": "test_flaw_bonus", "effect_kind": "STAT",
			"handler_id": "test_flaw_bonus", "duration_ms": int64(60_000)}}})
	r.castFully("qmj_a1")
	r.castFully("qmj_a3")
	if p, f := bonusRatio(t, plain.Hit), bonusRatio(t, flawed.Hit); p != 1 || math.Abs(f-1.1) > 1e-9 {
		t.Fatalf("damage bonus ×%v without 破绽, ×%v with it", p, f)
	}
}

func (r *behaveRig) damageOn(id entity.ID) []resolve.Detail {
	var out []resolve.Detail
	for _, d := range *r.log {
		if d.Target == id {
			out = append(out, d)
		}
	}
	return out
}

// A ground zone ticks its effect one interval after spawning and then
// every interval for floor(duration ÷ interval) ticks; a target standing
// in a safe zone is not hit.
func TestContextGroundZone(t *testing.T) {
	near := geom.Pt{X: safeEdge + 1000, Y: start}
	r := capabilityRig(t, behaveOpts{terrain: safeFlat{}}, "qmj_a1", func(ctx api.Context, c api.Cast) error {
		_, err := ctx.SpawnZone(api.ZoneSpec{Effect: "qmj_q2_field",
			Shape: api.Shape{Kind: api.ShapeCircle, Origin: api.Vec2{X: safeEdge + 500, Y: start}, Radius: 2000}})
		return err
	})
	in := r.monster(t, near)
	safe := r.monster(t, geom.Pt{X: safeEdge - 500, Y: start})
	for _, m := range []*entity.Entity{in, safe} {
		m.Attrs.SetAnchors(attr.NodeAnchors{K: 100}) // defense K of a node (05 §4.1)
	}
	r.tick(r.cast("qmj_a1", 0, 0))
	r.ticks(4) // commit at 250 ms
	spawned := r.at()
	r.ticks(19)
	if n := len(r.damageOn(in.ID)); n != 0 {
		t.Fatalf("%d ticks before one interval", n)
	}
	r.ticks(70)
	got := r.damageOn(in.ID)
	if len(got) != 3 || len(r.damageOn(safe.ID)) != 0 {
		t.Fatalf("zone ticks %d on the target, %d in the safe zone (spawned %d)", len(got), len(r.damageOn(safe.ID)), spawned)
	}
}

// A damage-over-time effect put on the target ticks floor(duration ÷
// interval) times, the first one interval after it was applied.
func TestContextDot(t *testing.T) {
	r := capabilityRig(t, behaveOpts{}, "qmj_a1", func(ctx api.Context, c api.Cast) error {
		return ctx.ApplyEffect(api.EffectSpec{Target: 3, Effect: "n02_venom_dot"})
	})
	r.castFully("qmj_a1")
	r.ticks(80)
	var ticks int
	for _, d := range r.damageOn(r.dummy.ID) {
		if d.HitSeq >= 1<<16 {
			ticks++
		}
	}
	if ticks != 3 || r.sc.Stacks(nil, r.dummy, "snake_venom") != 0 {
		t.Fatalf("%d DOT ticks, venom stacks after %d", ticks, r.sc.Stacks(nil, r.dummy, "snake_venom"))
	}
	if len(r.ev.named("combat.effect.applied")) != 1 {
		t.Fatal("no combat.effect.applied for the DOT")
	}
}

// A panicking or failing behaviour fails its cast only: the cast resolves
// as aborted, the failure is logged and counted, the behaviour's end hook
// still runs, and the loop goes on settling other casts.
func TestBehaviorPanicIsolated(t *testing.T) {
	for _, mode := range []string{"panic", "error"} {
		t.Run(mode, func(t *testing.T) {
			var calls []string
			bad := probe{name: "x", calls: &calls, commit: func(api.Context, api.Cast) error {
				if mode == "panic" {
					panic("boom")
				}
				return errors.New("boom")
			}}
			reg := registry(t, map[api.BehaviorID]api.SkillBehavior{"bad": bad}, nil)
			r := newBehaveRig(t, behaveOpts{reg: reg, behaviors: map[string]string{"qmj_a1": "bad"}})
			r.tick(r.cast("qmj_a1", 0, 0))
			r.fr.take()
			r.ticks(6)
			_, res := castEvents(r.fr.take())
			if res == nil || res.Outcome != pb.CastOutcome_CAST_OUTCOME_ABORTED {
				t.Fatalf("resolved %v", res)
			}
			if r.sc.BehaviorFailures() != 1 || len(r.logs.errs) != 1 || !strings.Contains(r.logs.errs[0], "boom") {
				t.Fatalf("failures %d, logs %q", r.sc.BehaviorFailures(), r.logs.errs)
			}
			if !slices.Contains(calls, fmt.Sprintf("x end 1 %d", api.CastFailed)) {
				t.Fatalf("calls %q", calls)
			}
			if r.pl.Cast.Active || r.pl.Action != entity.ActionFree {
				t.Fatal("caster still casting")
			}
			r.tick(r.cast("qmj_a3", 0, 0))
			r.ticks(8)
			if len(r.damageOn(r.dummy.ID)) != 1 {
				t.Fatal("the loop stopped settling")
			}
		})
	}
}

// Configuration naming a behaviour or handler key the registry lacks fails
// the check; registering every named key passes it.
//
// The formal configuration may name behaviour keys itself (P1-F02 puts
// behavior_id on qmj_a3, s1, s2, q1, q2): the checks below run on it with
// those keys set, so they hold before and after F02 writes them.
func TestCheckRegistry(t *testing.T) {
	combatKit(t)
	src := overlaySource{Source: f02Source(), behaviors: map[string]string{"qmj_a1": "qmj_zhanfeng"}}
	reg := api.NewRegistry()
	err := cast.CheckRegistry(src, reg)
	if err == nil || !strings.Contains(err.Error(), "qmj_zhanfeng") || !strings.Contains(err.Error(), "consume_target_status_bonus") {
		t.Fatalf("check with an empty registry: %v", err)
	}
	registerConfigured(t, reg, src) // qmj_zhanfeng, F02's keys and every handler key
	if err := cast.CheckRegistry(src, reg); err != nil {
		t.Fatalf("check with every key registered: %v", err)
	}
	if err := reg.RegisterSkill("qmj_zhanfeng", api.BaseSkill{}); err == nil {
		t.Fatal("duplicate key registered")
	}
}

// f02Behaviors are the behaviour keys P1-F02 writes into the formal
// skills rows.
var f02Behaviors = map[string]string{"qmj_a3": "qmj_a3", "qmj_s1": "qmj_s1", "qmj_s2": "qmj_s2", "qmj_q1": "qmj_q1", "qmj_q2": "qmj_q2"}

// f02Source is the formal configuration with F02's behaviour keys set.
func f02Source() bind.Source {
	return overlaySource{Source: formalCombat.snap, behaviors: f02Behaviors}
}

// creatableSource is the formal configuration with classes'
// creatable_this_phase overridden.
type creatableSource struct {
	bind.Source
	creatable map[string]bool
}

func (c creatableSource) ActiveRows(table string) []map[string]any {
	rows := c.Source.ActiveRows(table)
	if table != "class/classes" {
		return rows
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		if v, ok := c.creatable[fmt.Sprint(r["class_id"])]; ok {
			r = maps.Clone(r)
			r["creatable_this_phase"] = v
		}
		out = append(out, r)
	}
	return out
}

// The stage-scoped check looks only at the skills of classes creatable
// this phase (and monster skills), their effects and their manuals' node
// effects: other classes' keys are not reported until their class opens.
func TestCheckRegistryCreatable(t *testing.T) {
	combatKit(t)
	src := f02Source()
	reg := api.NewRegistry()
	err := cast.CheckRegistryCreatable(src, reg)
	if err == nil {
		t.Fatal("empty registry passed the scoped check")
	}
	for _, want := range []string{"consume_target_status_bonus", "qmj_sha_lianqi", "qmj_qing_lianqi"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("scoped check misses %s: %v", want, err)
		}
	}
	for _, other := range []string{"zyw_", "bcd_", "wly_"} {
		if strings.Contains(err.Error(), other) {
			t.Fatalf("scoped check reports a closed class key %s*: %v", other, err)
		}
	}
	// Register what the scoped check reports (handler and behaviour keys),
	// then it passes while the full check still fails.
	for _, line := range strings.Split(err.Error(), "\n") {
		if k, ok := reportedKey(line, "handler_id"); ok {
			if _, dup := reg.Effect(api.HandlerID(k)); !dup {
				if err := reg.RegisterEffect(api.HandlerID(k), api.BaseEffect{}); err != nil {
					t.Fatal(err)
				}
			}
		}
		if k, ok := reportedKey(line, "behavior_id"); ok {
			if _, dup := reg.Skill(api.BehaviorID(k)); !dup {
				if err := reg.RegisterSkill(api.BehaviorID(k), api.BaseSkill{}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if err := cast.CheckRegistryCreatable(src, reg); err != nil {
		t.Fatalf("scoped check with the qmj keys registered: %v", err)
	}
	if err := cast.CheckRegistry(src, reg); err == nil || !strings.Contains(err.Error(), "zyw_") {
		t.Fatalf("full check: %v", err)
	}
	// Opening 镇岳门 brings its keys into scope.
	err = cast.CheckRegistryCreatable(creatableSource{Source: src, creatable: map[string]bool{"zyw": true}}, reg)
	if err == nil || !strings.Contains(err.Error(), "zyw_") || strings.Contains(err.Error(), "bcd_") {
		t.Fatalf("scoped check with zyw creatable: %v", err)
	}
}

// reportedKey is the key a registry check line reports as `<col> "<key>"
// is not registered`.
func reportedKey(line, col string) (string, bool) {
	i, j := strings.Index(line, col+" \""), strings.LastIndex(line, "\" is not")
	if i < 0 || j <= i {
		return "", false
	}
	return line[i+len(col)+2 : j], true
}

// displacer is a behaviour that moves its caster through Context.Displace.
type displacer struct{ api.BaseSkill }

func (displacer) DisplacesThroughContext() bool { return true }

// A module that displaces through Context on a skill whose movement_rule
// the kernel already performs fails the registry check (DEC-2026-141②:
// one displacement owner per cast, decided at registration, not at run
// time); on a skill without a movement_rule it passes.
func TestCheckRegistryDisplacementOwner(t *testing.T) {
	combatKit(t)
	base := f02Source()
	reg := api.NewRegistry()
	if err := reg.RegisterSkill("dasher", displacer{}); err != nil {
		t.Fatal(err)
	}
	registerConfigured(t, reg, base) // F02's behaviour keys and every handler key
	bad := overlaySource{Source: base, behaviors: map[string]string{"qmj_a2": "dasher"}}
	for name, check := range map[string]func(bind.Source, *api.Registry) error{"full": cast.CheckRegistry, "creatable": cast.CheckRegistryCreatable} {
		err := check(bad, reg)
		if err == nil || !strings.Contains(err.Error(), "qmj_a2") || !strings.Contains(err.Error(), "movement_rule") {
			t.Fatalf("%s check with a displacing module on 御剑冲: %v", name, err)
		}
		if err := check(overlaySource{Source: base, behaviors: map[string]string{"qmj_a1": "dasher"}}, reg); err != nil {
			t.Fatalf("%s check with a displacing module on 斩风: %v", name, err)
		}
	}
}

// registerConfigured registers a generic module under every behavior_id
// and handler_id src names that reg does not hold yet.
func registerConfigured(t *testing.T, reg *api.Registry, src bind.Source) {
	t.Helper()
	for _, row := range src.ActiveRows("skill/skills") {
		if k, _ := row["behavior_id"].(string); k != "" {
			if _, ok := reg.Skill(api.BehaviorID(k)); !ok {
				if err := reg.RegisterSkill(api.BehaviorID(k), api.BaseSkill{}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for _, row := range src.ActiveRows("skill/effects") {
		if h, _ := row["handler_id"].(string); h != "" {
			if _, ok := reg.Effect(api.HandlerID(h)); !ok {
				if err := reg.RegisterEffect(api.HandlerID(h), api.BaseEffect{}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// A directional single-target skill takes the first enemy on its
// displacement path (DEC-2026-143); without a movement_rule it has no
// target at all, so the registry check reports it. 御剑冲 (DASH) passes.
func TestCheckRegistryDirectionalSingle(t *testing.T) {
	combatKit(t)
	base := f02Source()
	reg := api.NewRegistry()
	registerConfigured(t, reg, base)
	bad := overlaySource{Source: base, skillCols: map[string]map[string]any{"qmj_a2": {"movement_rule": nil}}}
	for name, check := range map[string]func(bind.Source, *api.Registry) error{"full": cast.CheckRegistry, "creatable": cast.CheckRegistryCreatable} {
		err := check(bad, reg)
		if err == nil || !strings.Contains(err.Error(), "qmj_a2") || !strings.Contains(err.Error(), "DEC-2026-143") {
			t.Fatalf("%s check of a directional single-target skill without movement_rule: %v", name, err)
		}
		if err := check(base, reg); err != nil && strings.Contains(err.Error(), "DEC-2026-143") {
			t.Fatalf("%s check of 御剑冲 with DASH: %v", name, err)
		}
	}
}

var _ = attrs.Fill
