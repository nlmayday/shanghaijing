package combattest

import (
	"fmt"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Fixture constants (not gameplay numbers).
const (
	// gmSession is the debug session the fixture unlocks skills under.
	gmSession = "combattest"
	// arenaSize is the flat arena's side; every point is standable.
	arenaSize = 1_000_000_000
	// aoiGrid is the extent of the fixture's view grid: positions outside
	// clamp into its edge cells, so it only bounds the grid's size (a grid
	// over the whole arena would hold a billion cells).
	aoiGrid = 1_000_000
	// syncBudget is the downlink budget of the fixture's sink (no cut).
	syncBudget = 1 << 20
	// dummyTemplate is the monster template behind a dummy that moves or
	// fights back (its attack and walk), and its home radius.
	dummyTemplate = "m101"
	dummyLeash    = 1_000_000
)

// fixture runs one scene: built exactly as world.Runtime builds a map's
// (cast machine, resolver, combat state, effect container, behaviours,
// monster AI) on a flat test-range arena, stepped tick by tick in the
// loop's phase order, or by a real zone.Zone on a fake clock (newLoop).
type fixture struct {
	tb      testing.TB
	env     *env
	sc      *scene.Scene
	book    *cast.Book
	streams *seeded
	// loop mode: the zone drives the scene on the fake clock.
	z   *zone.Zone
	clk *clock.Fake
	// manual mode time.
	tick uint64
	at   num.Millis
	// observations.
	hits    []Hit
	details []resolve.Detail
	events  []Event
	replies map[port.ConnID]pb.ErrorCode
	// warnings are the ground warnings each connection received (P2-S07d).
	warnings []warned
	// phases, entered and left are the boss phase events, the entities
	// entering view and leaving it that any connection received (P2-A11).
	phases  []*pb.BossPhaseChanged
	entered []*pb.EntityAppearance
	left    []*pb.EntityLeft
	casts   map[api.EntityID]uint32
	node    build.Node
	after   []func()
	// castKeys are the casters' skills cast so far, in first-cast order.
	castKeys []castKey
}

var _ Fixture = (*fixture)(nil)

// arena is the flat test-range ground.
type arena struct{}

func (arena) Size() geom.Pt                    { return geom.Pt{X: arenaSize, Y: arenaSize} }
func (arena) Standable(geom.Pt) bool           { return true }
func (arena) SegmentBlocked(_, _ geom.Pt) bool { return false }

// straight paths a monster straight to its goal (the arena has no walls).
type straight struct{}

func (straight) Path(_, b geom.Pt, dst []geom.Pt) ([]geom.Pt, error) { return append(dst[:0], b), nil }

// sink keeps the error replies and the ground warnings of the fixture's
// players.
type sink struct{ f *fixture }

// warned is a ground warning connection Conn received at At.
type warned struct {
	At   num.Millis
	Conn port.ConnID
	W    *pb.GroundWarning
}

func (s sink) Send(c port.ConnID, out port.Outbound) error {
	if e := out.Envelope.GetError(); e != nil {
		s.f.replies[c] = e.GetCode()
	}
	u := out.Envelope.GetWorldTickUpdate()
	for _, ev := range u.GetEvents() {
		if w := ev.GetGroundWarning(); w != nil {
			s.f.warnings = append(s.f.warnings, warned{At: s.f.at, Conn: c, W: w})
		}
		if p := ev.GetBossPhaseChanged(); p != nil {
			s.f.phases = append(s.f.phases, p)
		}
	}
	s.f.entered = append(s.f.entered, u.GetEntered()...)
	s.f.left = append(s.f.left, u.GetLeft()...)
	return nil
}
func (sink) Disconnect(port.ConnID, pb.ErrorCode, string) {}

func newFixture(tb testing.TB, opts Options, loop bool) *fixture {
	tb.Helper()
	e, err := loadEnv(opts.ConfigDir)
	if err != nil {
		tb.Fatalf("combattest: %v", err)
	}
	over := map[string]string{}
	for k, v := range opts.Behaviors {
		over[string(k)] = string(v)
	}
	bk, err := e.book(over, opts.Effects)
	if err != nil {
		tb.Fatalf("combattest: %v", err)
	}
	f := &fixture{tb: tb, env: e, book: bk, streams: &seeded{seed: opts.Seed}, replies: map[port.ConnID]pb.ErrorCode{},
		casts: map[api.EntityID]uint32{}, node: e.node}
	if f.sc, err = f.newScene(opts); err != nil {
		tb.Fatalf("combattest: %v", err)
	}
	if loop {
		f.clk = clock.NewFake(epoch)
		if f.z, err = zone.New(zone.ConfigFrom(e.rt), f.clk, f.sc); err != nil {
			tb.Fatalf("combattest: %v", err)
		}
	}
	return f
}

func (f *fixture) newScene(opts Options) (*scene.Scene, error) {
	e := f.env
	res, err := resolve.New(resolve.Config{Combat: e.bundle.Combat.Params, Attr: e.bundle.Attr.Params, Streams: f.streams})
	if err != nil {
		return nil, err
	}
	g := groundOf(opts.Terrain)
	brain, err := ai.New(e.aiRules, g, straight{})
	if err != nil {
		return nil, err
	}
	sess, attrP := e.session, e.bundle.Attr.Params
	return scene.New(g, scene.Config{
		MapID: gmSession, TestRange: true, Downlink: sink{f},
		// Views as the runtime builds them: public events (BossPhaseChanged)
		// and entering entities reach the players that see the subject.
		AOI:  aoi.Config{Enter: int64(e.rt.AOIEnterRadius), Leave: int64(e.rt.AOILeaveRadius), Size: geom.Pt{X: aoiGrid, Y: aoiGrid}},
		Sync: wsync.Config{MapID: gmSession, Instance: gmSession, TickHz: uint32(e.rt.TickHz), BudgetBytes: syncBudget},
		Attr: &attrP, Skills: cast.New(f.book, cast.Config{DebugUnlock: true}), Resolver: res, Session: &sess,
		CombatScene: combat.ScenePVE, AI: brain, Behaviors: opts.Registry,
		CombatLog: func(t zone.Tick, d *resolve.Detail, _ bool) { f.logged(t, d) },
		Events:    func(at num.Millis, ev api.Event) { f.events = append(f.events, Event{At: at, Event: ev}) },
	})
}

func (f *fixture) logged(t zone.Tick, d *resolve.Detail) {
	c := d.Clone()
	f.details = append(f.details, c)
	f.hits = append(f.hits, Hit{At: t.At, Source: api.EntityID(c.Attacker), Ref: api.SettleRef{Skill: c.Skill, Effect: api.EffectID(c.Effect)},
		Report: api.DamageReport{Target: api.EntityID(c.Target), Hit: c.Hit, Applied: c.Applied, BaseCoefficient: c.BaseCoefficient,
			Mods: c.Mods}, idx: len(f.hits)})
}

func (f *fixture) fatalf(format string, a ...any) {
	f.tb.Helper()
	f.tb.Fatalf("combattest: "+format, a...)
}

func (f *fixture) ent(id api.EntityID) *entity.Entity {
	f.tb.Helper()
	e, ok := f.sc.Entities().Get(entity.ID(id))
	if !ok {
		f.fatalf("no entity %d", id)
	}
	return e
}

func (f *fixture) cur() zone.Tick { return zone.Tick{Seq: f.tick, At: f.at} }

func pt(v api.Vec2) geom.Pt { return geom.Pt{X: int64(v.X), Y: int64(v.Y)} }

// add puts e in the scene, its panel aggregated and HP and MP full.
func (f *fixture) add(e entity.Entity) *entity.Entity {
	f.tb.Helper()
	p, err := f.sc.Entities().Add(e)
	if err != nil {
		f.fatalf("%v", err)
	}
	ag, err := attrs.New(f.env.bundle.Attr.Params)
	if err != nil {
		f.fatalf("%v", err)
	}
	if _, err := ag.Refresh(p); err != nil {
		f.fatalf("%v", err)
	}
	attrs.Fill(p)
	return p
}

// Caster builds a player of spec.Class at spec.Node with its manual, the
// basic attack and spec.Skills on the bar under a debug unlock (TR-06:
// unlock rules ignored).
func (f *fixture) Caster(spec CasterSpec) api.EntityID {
	f.tb.Helper()
	if spec.Band != "" {
		f.fatalf("standard builds (CasterSpec.Band) arrive with TR-05 in P3")
	}
	class := build.ClassID(spec.Class)
	if class == "" {
		class = "qmj"
	}
	node := spec.Node
	if node == 0 {
		node = f.env.node
	}
	manual := build.ManualID(spec.Manual)
	if manual == "" {
		manual = f.env.manuals[class]
	}
	an, err := realm.Anchors(f.env.bundle.Realm.Params, node)
	if err != nil {
		f.fatalf("%v", err)
	}
	n := len(f.casts) + 1
	e := entity.Entity{Kind: entity.Player, Character: port.CharacterID(n), Conn: port.ConnID(fmt.Sprintf("c%d", n)), Alive: true,
		Move: move.NewMover(pt(spec.At), uint32(spec.Facing), f.at), Profile: entity.Profile{ClassID: string(class)}}
	e.Attrs.SetAnchors(an)
	e.Attrs.Put(attrs.Realm{Params: f.env.bundle.Realm.Params, Node: node, Class: class, Base: f.env.base})
	p := f.add(e)
	f.sc.SetLoadout(p, entity.Loadout{Class: class, Manual: manual, Node: node, Basic: f.book.Basic(class), Bar: spec.Skills})
	f.sc.UnlockSkills(f.cur(), p, port.GMCaller{SessionID: gmSession}, true, nil)
	id := api.EntityID(p.ID)
	f.casts[id] = 0
	if len(f.casts) == 1 {
		f.node = node
	}
	return id
}

// Dummy builds a training dummy (TR-02) at the first caster's node: HP
// (default the node's standard HP) and defense are set; one that moves or
// fights back walks and strikes with the dummy monster template.
func (f *fixture) Dummy(spec DummySpec) api.EntityID {
	f.tb.Helper()
	hp := spec.HPMax
	an, err := realm.Anchors(f.env.bundle.Realm.Params, f.node)
	if err != nil {
		f.fatalf("%v", err)
	}
	if hp == 0 {
		hp = an.HP
	}
	var e entity.Entity
	if spec.FightsBack || spec.Moves {
		e = f.monster(dummyTemplate, spec.At)
		if !spec.FightsBack {
			e.Mob.Skills = nil
		}
		if !spec.Moves {
			setBase(&e, attr.StatMoveSpeed, 0)
		}
		e.Home.ReturnRadius, e.Mob.Leash = dummyLeash, dummyLeash
	} else if e, err = f.env.factory.Dummy("dummy", pt(spec.At), f.node, hp); err != nil {
		f.fatalf("%v", err)
	}
	setBase(&e, attr.StatHPMax, hp)
	setBase(&e, attr.StatDef, spec.Defense)
	return api.EntityID(f.add(e).ID)
}

// setBase sets one stat of e's base panel (the dummy's settings).
func setBase(e *entity.Entity, id attr.StatID, v int64) {
	b, _ := e.Attrs.Base()
	i, _ := id.Index()
	b.Values[i] = v
	e.Attrs.SetBase(b)
	e.Stats = b
}

func (f *fixture) monster(id string, at api.Vec2) entity.Entity {
	f.tb.Helper()
	tpl, ok := f.env.tpls[id]
	if !ok {
		f.fatalf("unknown monster template %s", id)
	}
	e, err := f.env.factory.Monster(tpl, pt(at))
	if err != nil {
		f.fatalf("%v", err)
	}
	e.Home = entity.Home{Pos: pt(at), ReturnRadius: tpl.Leash}
	return e
}

// Monster places a monster from a template (its AI on).
func (f *fixture) Monster(templateID string, at api.Vec2) api.EntityID {
	f.tb.Helper()
	return api.EntityID(f.add(f.monster(templateID, at)).ID)
}

// Cast submits a cast now. A refused cast fails the test with its code.
// A skill not on the caster's bar is added to it.
func (f *fixture) Cast(caster api.EntityID, skill api.SkillID, aim Aim) {
	f.tb.Helper()
	e := f.ent(caster)
	if e.Kind != entity.Player {
		f.fatalf("entity %d is not a caster", caster)
	}
	f.equip(e, skill)
	f.casts[caster]++
	in := &pb.SkillSubmit{CastSeq: f.casts[caster], SkillId: string(skill), TargetEntityId: uint64(aim.Target),
		Facing: &pb.Direction{AngleMdeg: uint32(aim.Facing)}}
	if aim.Point != (api.Vec2{}) {
		in.TargetPosition = &pb.Vec2{XMm: int32(aim.Point.X), YMm: int32(aim.Point.Y)}
	}
	cmd := port.Command{Character: e.Character, Conn: e.Conn, Envelope: &pb.Envelope{RequestId: "combattest",
		Payload: &pb.Envelope_SkillSubmit{SkillSubmit: in}}}
	if f.z != nil {
		if err := f.z.Post(cmd); err != nil {
			f.fatalf("post: %v", err)
		}
		f.submitted(caster, skill)
		return
	}
	delete(f.replies, e.Conn)
	f.sc.Command(f.cur(), &cmd)
	if code, refused := f.replies[e.Conn]; refused {
		f.fatalf("cast %s refused: %s", skill, code)
	}
	f.submitted(caster, skill)
}

func (f *fixture) equip(e *entity.Entity, skill api.SkillID) {
	if skill == e.Skills.Basic {
		return
	}
	for _, id := range e.Skills.Bar {
		if id == skill {
			return
		}
	}
	e.Skills.Bar = append(e.Skills.Bar, skill)
}

// Move puts e at to (a server placement, like a teleport).
func (f *fixture) Move(id api.EntityID, to api.Vec2) { f.sc.Place(f.ent(id), pt(to)) }

// Advance runs the loop for d: every tick due in that time, in the loop's
// phase order.
func (f *fixture) Advance(d num.Millis) {
	f.tb.Helper()
	if f.z != nil {
		// The loop is woken every interval, as RunTicker does: a single
		// long advance would be a catch-up, whose ticks all carry the
		// clock's time (DEC-2026-142③).
		left := time.Duration(d) * time.Millisecond
		for left > 0 {
			dt := min(left, f.z.Interval())
			f.clk.Advance(dt)
			left -= dt
			for range f.z.Pump() {
				f.runAfter()
			}
		}
		f.at += d
		return
	}
	step := f.env.tickMillis()
	for end := f.at + d; f.at+step <= end; {
		f.tick++
		f.at += step
		t := f.cur()
		for p := zone.PhaseMovement; p <= zone.PhaseSync; p++ {
			f.sc.Phase(t, p)
		}
		f.runAfter()
	}
}

func (f *fixture) runAfter() {
	for _, fn := range f.after {
		fn()
	}
}

// Now is the fixture's time (the latest tick).
func (f *fixture) Now() num.Millis { return f.at }

func (f *fixture) HP(id api.EntityID) int64 { return f.ent(id).Combat.HP }

// Shield is the remaining total of e's shields.
func (f *fixture) Shield(id api.EntityID) int64 {
	var n int64
	for _, sh := range f.ent(id).Combat.Shields {
		n += sh.Remaining
	}
	return n
}

// SetHP sets e's current HP (a wounded ally for heal tests), within 1 and
// its max HP.
func (f *fixture) SetHP(id api.EntityID, hp int64) {
	e := f.ent(id)
	e.Combat.HP = min(max(hp, 1), f.Stat(id, attr.StatHPMax))
}
func (f *fixture) MP(id api.EntityID) int64 { return f.ent(id).Combat.MP }
func (f *fixture) Position(id api.EntityID) api.Vec2 {
	p := f.ent(id).Move.Pos()
	return api.Vec2{X: num.Millimetres(p.X), Y: num.Millimetres(p.Y)}
}
func (f *fixture) Stacks(id api.EntityID, s api.StatusID) int {
	return f.ent(id).StacksOf(string(s), 0)
}

// CooldownEnd is when skill is ready again (0: ready); the basic attack's
// is the next basic attack time.
func (f *fixture) CooldownEnd(id api.EntityID, skill api.SkillID) num.Millis {
	e := f.ent(id)
	if skill == e.Skills.Basic {
		return e.BasicReady
	}
	cd, _ := e.Combat.CooldownOf(string(skill))
	return cd.ReadyAt
}

// Stat is e's current combat panel value of stat.
func (f *fixture) Stat(id api.EntityID, stat attr.StatID) int64 {
	v, _ := f.ent(id).Stats.Get(stat)
	return v
}

func (f *fixture) Hits() []Hit     { return append([]Hit(nil), f.hits...) }
func (f *fixture) Events() []Event { return append([]Event(nil), f.events...) }

func (f *fixture) Fires(holder api.EntityID) []Fire {
	var out []Fire
	for _, x := range f.ent(holder).Combat.Fires {
		if x.Step {
			continue // a counting call that has not paid off (ISS-380)
		}
		out = append(out, Fire{Effect: api.EffectID(x.Effect), Target: api.EntityID(x.Target), Root: x.Root, At: x.At})
	}
	return out
}

func (f *fixture) TriggerSource(effect api.EffectID) (TriggerSource, bool) {
	s, ok := f.book.TriggerSource(string(effect))
	return TriggerSource{Event: s.Event, Condition: s.Condition, Interval: s.Interval, Declared: s.Declared,
		Self: s.Self, Counting: s.Counting}, ok
}

func (f *fixture) DerivedDropped() uint64 { return f.sc.DerivedDropped() }

func (f *fixture) ApplyEffect(src, tgt api.EntityID, effect api.EffectID) {
	f.tb.Helper()
	if err := f.sc.ApplyEffect(f.cur(), f.ent(src), f.ent(tgt), string(effect)); err != nil {
		f.fatalf("apply %s from %d to %d: %v", effect, src, tgt, err)
	}
}
