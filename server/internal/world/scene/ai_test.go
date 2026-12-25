package scene_test

import (
	"errors"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// testAIRules are the AI parameters of these tests (WORLD-RUNTIME-V1's
// current values).
var testAIRules = ai.Rules{
	Threat:    combat.ThreatParams{DecayBPS: 200, DecayInterval: 1000, SwitchBPS: 1000},
	OutOfZone: 3000, Stuck: 3000, Repath: 500, Budget: 64,
}

// aiRig is a scene with the cast machine, the resolver, the combat state
// and the monster AI: a swordsman (character 9) at (start, start), a
// second player (character 8) far away, and one monster whose home is
// 12 m east of the swordsman (outside the 8 m aggro radius).
type aiRig struct {
	sc     *scene.Scene
	fr     *frames
	brain  *ai.Brain
	pl, p2 *entity.Entity
	mob    *entity.Entity
	home   geom.Pt
	log    []resolve.Detail
	n      uint64
	seq    uint32
}

type aiOpts struct {
	terr     move.Terrain
	template string
	skill    build.SkillID
	homeDX   int64
	pather   ai.Pather
	speed    int64
	radius   num.Millimetres
	// rules replaces testAIRules (nil keeps them); guard turns the formal
	// movement check on (trial-play reproductions).
	rules *ai.Rules
	guard bool
	// mut adjusts the scene configuration before the scene is built (P2-S07e).
	mut func(*scene.Config)
}

func newAIRig(t *testing.T, o aiOpts) *aiRig {
	t.Helper()
	bk, b, _ := combatKit(t)
	if o.terr == nil {
		o.terr = flat{}
	}
	if o.template == "" {
		o.template, o.skill = "m101", "n01_bite"
	}
	if o.homeDX == 0 {
		o.homeDX = 12_000
	}
	if o.speed == 0 {
		o.speed = 3000
	}
	if o.radius == 0 {
		o.radius = 20_000
	}
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	aiRules := testAIRules
	if o.rules != nil {
		aiRules = *o.rules
	}
	brain, err := ai.New(aiRules, o.terr, o.pather)
	if err != nil {
		t.Fatal(err)
	}
	r := &aiRig{fr: &frames{}, brain: brain, home: geom.Pt{X: start + o.homeDX, Y: start}}
	rules := testSession
	var guard *move.GuardRules
	if o.guard {
		guard = guardRules(t)
	}
	cfg := scene.Config{MapID: "w01", Skills: cast.New(bk, cast.Config{}), Resolver: res, Session: &rules, Guard: guard,
		AI: brain, Downlink: r.fr, Telemetry: &events{},
		AOI:       aoi.Config{Enter: 40_000, Leave: 44_000, Size: geom.Pt{X: 1_000_000, Y: 1_000_000}},
		Sync:      wsync.Config{MapID: "w01", TickHz: 20, BudgetBytes: 2048},
		DamageLog: func(d *resolve.Detail) { r.log = append(r.log, d.Clone()) }}
	if o.mut != nil {
		o.mut(&cfg)
	}
	r.sc = newScene(t, o.terr, cfg)
	add := func(e entity.Entity) *entity.Entity {
		e.Alive = true
		p, err := r.sc.Entities().Add(e)
		if err != nil {
			t.Fatal(err)
		}
		setStat(p, attr.StatHPMax, 1_000_000)
		setStat(p, attr.StatAtkMin, 100)
		setStat(p, attr.StatAtkMax, 100)
		setStat(p, attr.StatMPMax, 90)
		setStat(p, attr.StatCritMult, 15000)
		p.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
		p.Combat.HP, p.Combat.MP = 1_000_000, 90
		return p
	}
	r.pl = add(entity.Entity{Kind: entity.Player, Character: 9, Conn: "c9", Move: move.NewMover(geom.Pt{X: start, Y: start}, 0, 0)})
	r.p2 = add(entity.Entity{Kind: entity.Player, Character: 8, Conn: "c8", Move: move.NewMover(geom.Pt{X: start, Y: start + 100_000}, 0, 0)})
	r.mob = add(entity.Entity{Kind: entity.Monster, Template: o.template, Profile: entity.Profile{Rank: "NORMAL_MELEE"},
		Home: entity.Home{Pool: "p", Pos: r.home, ReturnRadius: o.radius},
		Mob:  entity.Mob{Aggro: 8000, Leash: 20_000, Skills: skillsOf(o.skill)},
		Move: move.NewMover(r.home, 180_000, 0)})
	setStat(r.mob, attr.StatMoveSpeed, o.speed)
	r.mob.Combat.Interval = 1600
	for _, p := range []*entity.Entity{r.pl, r.p2} {
		r.sc.SetLoadout(p, entity.Loadout{Class: "qmj", Manual: "qmj_sha", Node: 3, Basic: "qmj_a0"})
	}
	r.tick()
	r.fr.take()
	return r
}

func (r *aiRig) at() num.Millis { return num.Millis(50 * r.n) }

func (r *aiRig) tick(cmds ...*pb.Envelope) {
	r.n++
	tk := zone.Tick{Seq: r.n, At: r.at()}
	for _, env := range cmds {
		r.sc.Command(tk, &port.Command{Character: 9, Conn: "c9", Envelope: env})
	}
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
}

func (r *aiRig) ticks(n int) {
	for range n {
		r.tick()
	}
}

func (r *aiRig) basic(target entity.ID) *pb.Envelope {
	r.seq++
	return &pb.Envelope{RequestId: "b", Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{
		CastSeq: r.seq, SkillId: "qmj_a0", TargetEntityId: uint64(target), Facing: &pb.Direction{}}}}
}

func (r *aiRig) place(e *entity.Entity, dx, dy int64) {
	r.sc.Place(e, geom.Pt{X: r.home.X + dx, Y: r.home.Y + dy})
}

func threatOf(m *entity.Entity, src entity.ID) (int64, bool) {
	for _, en := range m.Mob.Threat {
		if en.Source == src {
			return en.Threat, true
		}
	}
	return 0, false
}

// damageBy lists the settled hits of attacker since mark.
func (r *aiRig) damageBy(attacker entity.ID, mark int) []resolve.Detail {
	var out []resolve.Detail
	for _, d := range r.log[mark:] {
		if d.Attacker == attacker {
			out = append(out, d)
		}
	}
	return out
}

// A player inside the 8 m aggro radius pulls the monster: it enters
// combat, puts the player in its threat table and in combat, and walks
// at it; outside the radius it is left alone.
func TestMobAggroRadius(t *testing.T) {
	r := newAIRig(t, aiOpts{})
	r.ticks(20)
	if r.mob.Mob.State != entity.MobIdle || len(r.mob.Mob.Threat) != 0 || r.mob.Move.Pos() != r.home {
		t.Fatalf("monster reacted to a player 12 m away: %+v at %v", r.mob.Mob, r.mob.Move.Pos())
	}
	r.place(r.pl, -7900, 0)
	r.tick()
	if r.mob.Mob.State != entity.MobChase || r.mob.Mob.Target != r.pl.ID {
		t.Fatalf("monster did not take the player 7.9 m away: %+v", r.mob.Mob)
	}
	if _, ok := threatOf(r.mob, r.pl.ID); !ok || !r.sc.InCombat(r.pl) {
		t.Fatal("player not in the threat table or not in combat")
	}
	r.ticks(10)
	if d := geom.Dist2(r.mob.Move.Pos(), r.pl.Move.Pos()); d >= 7900*7900 {
		t.Fatalf("monster did not close in: %v", r.mob.Move.Pos())
	}
}

// Threat is the effective HP damage dealt; it decays 2% a second; a new
// target needs more than 110% of the current target's threat.
func TestMobThreat(t *testing.T) {
	r := newAIRig(t, aiOpts{})
	r.place(r.pl, -2000, 0)
	mark := len(r.log)
	r.tick(r.basic(r.mob.ID))
	r.ticks(2) // the basic attack's 100 ms windup (DEC-2026-148⑥)
	hits := r.damageBy(r.pl.ID, mark)
	if len(hits) != 1 {
		t.Fatalf("basic attack hits %d", len(hits))
	}
	if h, _ := threatOf(r.mob, r.pl.ID); h != combat.ThreatOfDamage(hits[0].Applied.HPDamage) {
		t.Fatalf("threat %d after %d damage", h, hits[0].Applied.HPDamage)
	}
	if r.mob.Mob.FirstHit != r.pl.ID {
		t.Fatalf("first hit %d", r.mob.Mob.FirstHit)
	}
	h0, _ := threatOf(r.mob, r.pl.ID)
	r.ticks(20)
	if h, _ := threatOf(r.mob, r.pl.ID); h != combat.DecayThreat(testAIRules.Threat, h0, 1) {
		t.Fatalf("threat %d one second after %d", h, h0)
	}

	// Hysteresis between two players (direct threat input).
	q := newAIRig(t, aiOpts{})
	q.place(q.pl, -3000, 0)
	q.place(q.p2, 0, 3000)
	q.brain.Hit(q.sc, q.mob, q.pl, 100, q.at())
	q.tick()
	if q.mob.Mob.Target != q.pl.ID {
		t.Fatalf("target %d, want the first attacker", q.mob.Mob.Target)
	}
	q.brain.Hit(q.sc, q.mob, q.p2, 105, q.at())
	q.tick()
	if q.mob.Mob.Target != q.pl.ID {
		t.Fatal("105% of the threat took the target over")
	}
	q.brain.Hit(q.sc, q.mob, q.p2, 7, q.at())
	q.tick()
	if q.mob.Mob.Target != q.p2.ID {
		t.Fatal("112% of the threat did not take the target over")
	}
}

// castsOf counts a caster's CastStarted and SkillResolved seen by players.
func (r *aiRig) castsOf(list []*pb.Envelope, id entity.ID) (started, resolved int) {
	for _, u := range updates(list) {
		for _, e := range u.GetEvents() {
			if c := e.GetCastStarted(); c != nil && c.CasterEntityId == uint64(id) {
				started++
			}
			if x := e.GetSkillResolved(); x != nil && x.CasterEntityId == uint64(id) {
				resolved++
			}
		}
	}
	return started, resolved
}

// N01 strikes within 2 m: windup and recovery are the configured 350 ms
// each, the next strike comes after the 1.6 s attack interval; a target
// that steps out during the windup is missed.
func TestMobN01(t *testing.T) {
	r := newAIRig(t, aiOpts{})
	r.place(r.pl, -7000, 0)
	var t0 num.Millis
	for i := 0; i < 200 && t0 == 0; i++ {
		r.tick()
		if r.mob.Cast.Active {
			t0 = r.at()
		}
	}
	if t0 == 0 {
		t.Fatal("monster never cast")
	}
	if d := geom.Dist2(r.mob.Move.Pos(), r.pl.Move.Pos()); d > 2000*2000 {
		t.Fatalf("cast from %v, more than 2 m", r.mob.Move.Pos())
	}
	if r.mob.Cast.Skill != "n01_bite" {
		t.Fatalf("skill %s", r.mob.Cast.Skill)
	}
	mark := len(r.log)
	for r.at() < t0+350 {
		r.tick()
	}
	if hits := r.damageBy(r.mob.ID, mark); len(hits) != 1 || hits[0].Skill != "n01_bite" {
		t.Fatalf("hits at the commit point %+v", hits)
	}
	r.ticks(6) // t0 + 650
	if !r.mob.Cast.Active {
		t.Fatal("recovery ended before 350 ms")
	}
	r.tick() // t0 + 700
	if r.mob.Cast.Active {
		t.Fatal("recovery longer than 350 ms")
	}
	if started, resolved := r.castsOf(r.fr.take(), r.mob.ID); started != 1 || resolved != 1 {
		t.Fatalf("player saw %d CastStarted and %d SkillResolved of the monster", started, resolved)
	}
	var t1 num.Millis
	for i := 0; i < 60 && t1 == 0; i++ {
		r.tick()
		if r.mob.Cast.Active {
			t1 = r.at()
		}
	}
	if t1-t0 != 1600 {
		t.Fatalf("second strike %d ms after the first", t1-t0)
	}
	// Step out during the windup: missed.
	mark = len(r.log)
	r.sc.Place(r.pl, geom.Pt{X: r.mob.Move.Pos().X - 5000, Y: r.mob.Move.Pos().Y})
	for r.at() < t1+700 {
		r.tick()
	}
	if hits := r.damageBy(r.mob.ID, mark); len(hits) != 0 {
		t.Fatalf("dodged strike hit: %+v", hits)
	}
}

// wall blocks every segment crossing x = start + 2500.
type wall struct{ flat }

func (wall) SegmentBlocked(a, b geom.Pt) bool {
	x := int64(start + 2500)
	return (a.X < x) != (b.X < x)
}

// N02 casts from 6 m; the venom flies at 10 m/s and lands after the
// flight time, then the young snake's poison ticks the configured 3 times;
// behind a blocker the projectile does not hit.
func TestMobN02(t *testing.T) {
	r := newAIRig(t, aiOpts{template: "m103", skill: "n02_venom", homeDX: 5000})
	r.mob.BasicReady = 1 << 40 // a single cast (the first started with the rig)
	r.place(r.pl, -5000, 0)
	var t0 num.Millis
	for i := 0; i < 40 && t0 == 0; i++ {
		r.tick()
		if r.mob.Cast.Active {
			t0 = r.mob.Cast.State.StartedAt
		}
	}
	if t0 == 0 || r.mob.Move.Pos() != r.home {
		t.Fatalf("monster did not cast from 5 m (t0 %d, at %v)", t0, r.mob.Move.Pos())
	}
	mark := len(r.log)
	for r.at() < t0+450+450 {
		r.tick()
	}
	if hits := r.damageBy(r.mob.ID, mark); len(hits) != 0 {
		t.Fatalf("venom landed before its 500 ms flight: %+v", hits)
	}
	for r.at() < t0+450+500 {
		r.tick()
	}
	hits := r.damageBy(r.mob.ID, mark)
	if len(hits) != 1 || hits[0].Skill != "n02_venom" || hits[0].HitSeq != 1 {
		t.Fatalf("venom at landing %+v", hits)
	}
	land := r.at()
	if len(r.pl.Combat.Effects) != 1 || r.pl.Combat.Effects[0].Dot.TotalTicks() != 3 {
		t.Fatalf("poison on the player %+v", r.pl.Combat.Effects)
	}
	for r.at() < land+5000 {
		r.tick()
	}
	if got := len(r.damageBy(r.mob.ID, mark)); got != 1+3 {
		t.Fatalf("venom and poison hits %d, want 1 + 3", got)
	}
	if len(r.pl.Combat.Effects) != 0 {
		t.Fatal("expired poison still on the player")
	}

	w := newAIRig(t, aiOpts{terr: wall{}, template: "m103", skill: "n02_venom", homeDX: 5000})
	w.mob.BasicReady = 1 << 40
	w.place(w.pl, -5000, 0)
	mark = len(w.log)
	for range 60 {
		w.tick()
	}
	if hits := w.damageBy(w.mob.ID, mark); len(hits) != 0 {
		t.Fatalf("venom went through the blocker: %+v", hits)
	}
}

// Beyond the chase distance the monster gives up: it walks home at full
// HP with an empty threat table, takes no damage on the way, and is idle
// again at home.
func TestMobLeashReturn(t *testing.T) {
	r := newAIRig(t, aiOpts{})
	r.place(r.pl, -7000, 0)
	r.ticks(10)
	r.mob.Combat.HP = 400_000
	r.place(r.pl, -21_000, 0)
	r.tick()
	if r.mob.Mob.State != entity.MobReturn || len(r.mob.Mob.Threat) != 0 || r.mob.Combat.HP != 1_000_000 {
		t.Fatalf("not returning at full HP: %+v HP %d", r.mob.Mob, r.mob.Combat.HP)
	}
	r.sc.Place(r.pl, geom.Pt{X: r.mob.Move.Pos().X - 1500, Y: r.mob.Move.Pos().Y})
	mark := len(r.log)
	r.tick(r.basic(r.mob.ID))
	r.ticks(2)
	if r.mob.Combat.HP != 1_000_000 || len(r.damageBy(r.pl.ID, mark)) != 0 || len(r.mob.Mob.Threat) != 0 {
		t.Fatalf("returning monster took damage or threat: HP %d", r.mob.Combat.HP)
	}
	r.sc.Place(r.pl, geom.Pt{X: start - 50_000, Y: start})
	for i := 0; i < 200 && r.mob.Mob.State != entity.MobIdle; i++ {
		r.tick()
	}
	if r.mob.Mob.State != entity.MobIdle || r.mob.Move.Pos() != r.home {
		t.Fatalf("not idle at home: %+v at %v", r.mob.Mob, r.mob.Move.Pos())
	}
}

// P1-C14 e2e step 12: the monster is damaged, gives up, walks home for a
// while, and only then is hit again by the player standing near it. Every
// way a hit can land (basic attack, a second cast, a later cast while it is
// still walking) must leave its HP alone; at home it is full and a new
// fight starts normally.
func TestMobReturnWalkTakesNoDamage(t *testing.T) {
	r := newAIRig(t, aiOpts{})
	r.place(r.pl, -7000, 0)
	r.ticks(2)
	r.place(r.pl, -15_000, 0)
	r.ticks(80)
	r.mob.Combat.HP = 400_000
	r.place(r.pl, -21_000, 0)
	r.tick()
	if r.mob.Mob.State != entity.MobReturn {
		t.Fatalf("not returning: %+v", r.mob.Mob)
	}
	full := r.mob.Combat.HP
	walked := false
	for i := 0; i < 400 && r.mob.Mob.State == entity.MobReturn; i++ {
		r.tick()
		if geom.Dist2(r.mob.Move.Pos(), r.home) < 3000*3000 || r.mob.Mob.State != entity.MobReturn {
			break
		}
		if i >= 20 { // walking for a second at least
			walked = true
			// the player steps next to it and strikes
			r.sc.Place(r.pl, geom.Pt{X: r.mob.Move.Pos().X - 1500, Y: r.mob.Move.Pos().Y})
			mark := len(r.log)
			r.tick(r.basic(r.mob.ID))
			r.ticks(12)
			if r.mob.Mob.State == entity.MobReturn && (r.mob.Combat.HP != full || len(r.damageBy(r.pl.ID, mark)) != 0) {
				t.Fatalf("hit while walking home: HP %d/%d, hits %d", r.mob.Combat.HP, full, len(r.damageBy(r.pl.ID, mark)))
			}
			if r.mob.Mob.State != entity.MobReturn {
				t.Fatalf("a hit on a returning monster pulled it back into combat: %+v", r.mob.Mob)
			}
			break
		}
	}
	if !walked {
		t.Fatal("never observed the walk home")
	}
}

// pulledAway returns a rig whose monster chased a player 15 m west of its
// home, was hurt, and has just given up (the player went beyond the chase
// distance): it is in the return state at that very tick.
func pulledAway(t *testing.T) *aiRig {
	t.Helper()
	r := newAIRig(t, aiOpts{})
	r.place(r.pl, -7000, 0)
	r.ticks(2)
	r.place(r.pl, -15_000, 0)
	r.ticks(80)
	r.mob.Combat.HP = 400_000
	r.place(r.pl, -21_000, 0)
	r.tick()
	if r.mob.Mob.State != entity.MobReturn {
		t.Fatalf("not returning: %+v", r.mob.Mob)
	}
	return r
}

// Giving up leaves combat at once: the monster turns round and walks home,
// it does not first finish the chase path towards the player it gave up on
// (the monster was seen walking on, away from home, for a second or more
// after its HP was already full again).
func TestMobReturnHeadsHomeAtOnce(t *testing.T) {
	r := pulledAway(t)
	far := geom.Dist2(r.mob.Move.Pos(), r.home)
	for i := 0; i < 40 && r.mob.Mob.State == entity.MobReturn; i++ {
		r.tick()
		d := geom.Dist2(r.mob.Move.Pos(), r.home)
		if d > far {
			t.Fatalf("tick %d: walked away from home while returning (%d -> %d mm²)", i, far, d)
		}
		far = d
	}
}

// A damage-over-time instance of the player that ends up on a returning
// monster (applied by a hit that was still in flight, a ground zone, a
// handler) lands nothing: the whole walk home is free of damage (10 §4).
func TestMobReturnIgnoresDamageOverTime(t *testing.T) {
	r := pulledAway(t)
	full := r.mob.Combat.HP
	r.mob.Combat.Effects = append(r.mob.Combat.Effects, entity.Effect{Effect: "test_dot", Status: "poison_dot", Source: r.pl.ID, Root: 1, Seq: 1,
		Stacks: 1, AppliedAt: r.at(), ExpiresAt: r.at() + 5000, Periodic: true,
		Dot: combat.NewDot("pl", "poison_dot", r.pl.Stats, 10000, 5000, r.at(), 5000, 1000)})
	mark := len(r.log)
	r.ticks(60)
	if r.mob.Mob.State != entity.MobReturn {
		t.Fatalf("state %d", r.mob.Mob.State)
	}
	if r.mob.Combat.HP != full || len(r.damageBy(r.pl.ID, mark)) != 0 {
		t.Fatalf("poison hurt a returning monster: HP %d/%d, hits %d", r.mob.Combat.HP, full, len(r.damageBy(r.pl.ID, mark)))
	}
}

// At home the monster is idle at full HP and a new fight starts normally:
// the player hits it, it takes damage, gathers threat and fights back.
func TestMobReturnEndsAtHomeThenFightsAgain(t *testing.T) {
	r := pulledAway(t)
	for i := 0; i < 300 && r.mob.Mob.State == entity.MobReturn; i++ {
		r.tick()
	}
	if r.mob.Mob.State != entity.MobIdle || r.mob.Move.Pos() != r.home || r.mob.Combat.HP != 1_000_000 {
		t.Fatalf("not idle at home at full HP: %+v HP %d", r.mob.Mob, r.mob.Combat.HP)
	}
	r.place(r.pl, -1500, 0)
	mark := len(r.log)
	r.tick(r.basic(r.mob.ID))
	r.ticks(10)
	if r.mob.Combat.HP >= 1_000_000 || len(r.damageBy(r.pl.ID, mark)) == 0 {
		t.Fatalf("a new fight did not start: HP %d", r.mob.Combat.HP)
	}
	if r.mob.Mob.State != entity.MobChase {
		t.Fatalf("state %d after being hit at home", r.mob.Mob.State)
	}
}

// Outside the legal zone (the pool's return circle) for 3 s, the monster
// returns, even with its target within chase distance.
func TestMobOutOfZone(t *testing.T) {
	r := newAIRig(t, aiOpts{radius: 3000})
	r.place(r.pl, -7500, 0)
	var out num.Millis
	for i := 0; i < 400 && r.mob.Mob.State != entity.MobReturn; i++ {
		r.tick()
		if out == 0 && geom.Dist2(r.mob.Move.Pos(), r.home) > 3000*3000 {
			out = r.at()
		}
	}
	if out == 0 || r.mob.Mob.State != entity.MobReturn {
		t.Fatalf("never returned (left the zone at %d)", out)
	}
	if d := r.at() - out; d < 3000 || d > 3050 {
		t.Fatalf("returned %d ms after leaving the zone, want 3 s", d)
	}
}

type noPath struct{}

func (noPath) Path(a, b geom.Pt, dst []geom.Pt) ([]geom.Pt, error) {
	return dst, errors.New("unreachable")
}

// A failed path sends the monster home at once; a chase that makes no
// progress for the stuck time does too, without moving on the spot.
func TestMobStuckOrNoPath(t *testing.T) {
	r := newAIRig(t, aiOpts{pather: noPath{}})
	r.place(r.pl, -7000, 0)
	r.tick()
	r.tick()
	if r.mob.Mob.State == entity.MobChase {
		t.Fatalf("still chasing without a path: %+v", r.mob.Mob)
	}

	s := newAIRig(t, aiOpts{speed: -1})
	setStat(s.mob, attr.StatMoveSpeed, 0)
	s.place(s.pl, -7000, 0)
	s.tick()
	start := s.at()
	for i := 0; i < 100 && s.mob.Mob.State == entity.MobChase; i++ {
		s.tick()
		if s.mob.Move.Pos() != s.home {
			t.Fatalf("stuck monster moved to %v", s.mob.Move.Pos())
		}
	}
	if d := s.at() - start; s.mob.Mob.State == entity.MobChase || d < 3000 || d > 3100 {
		t.Fatalf("stuck monster gave up after %d ms (state %d)", d, s.mob.Mob.State)
	}
	s.place(s.pl, -30_000, 0)
	s.ticks(2)
	if s.mob.Mob.State != entity.MobIdle || s.mob.Move.Pos() != s.home || len(s.mob.Mob.Threat) != 0 {
		t.Fatalf("stuck monster not idle at home: %+v", s.mob.Mob)
	}
}

// When the target dies or leaves the map the next one on the threat table
// is taken; with nobody left the monster returns.
func TestMobTargetGone(t *testing.T) {
	r := newAIRig(t, aiOpts{})
	r.place(r.pl, -3000, 0)
	r.place(r.p2, 0, 3000)
	r.brain.Hit(r.sc, r.mob, r.pl, 100, r.at())
	r.brain.Hit(r.sc, r.mob, r.p2, 50, r.at())
	r.tick()
	if r.mob.Mob.Target != r.pl.ID {
		t.Fatalf("target %d", r.mob.Mob.Target)
	}
	r.sc.Entities().Remove(r.pl.ID)
	r.tick()
	if r.mob.Mob.Target != r.p2.ID {
		t.Fatalf("target %d after the first left the map", r.mob.Mob.Target)
	}
	r.p2.Alive = false
	r.tick()
	if r.mob.Mob.State != entity.MobReturn {
		t.Fatalf("state %d with no living target", r.mob.Mob.State)
	}
}

// skillsOf is a template skill list of one skill (none when empty).
func skillsOf(id build.SkillID) []build.SkillID {
	if id == "" {
		return nil
	}
	return []build.SkillID{id}
}
