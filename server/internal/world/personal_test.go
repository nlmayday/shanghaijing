package world

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/personal"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-A20 on the assembled world (travel harness, test_marsh): personal
// quest units from configuration rows (test values, not formal data). A
// character whose objective waits for (KILL, m_test_personal) and who
// stands within 5 m of pu_marsh_den (48, 30) gets a monster of the
// quest_personal template m_test_personal there, seen, targeted and
// attacked by that character only. Beyond 12 m from the centre, off the
// map or without the objective the unit leaves. Its defeat hands out a
// KILL fact of its template and nothing else (no kill settlement).

const (
	puTemplate  = "m_test_personal"
	puTemplate2 = "m_test_personal_b"
	puID        = "pu_test_den"
	puID2       = "pu_test_den2"
)

var (
	puCenter = geom.Pt{X: 48_000, Y: 30_000}
	puInside = geom.Pt{X: 48_000, Y: 33_000} // 3 m from the centre
	puNear   = geom.Pt{X: 48_000, Y: 38_000} // 8 m: outside the circle, inside the leave radius
	puFar    = geom.Pt{X: 48_000, Y: 45_000} // 15 m: beyond the leave radius
	puOther  = geom.Pt{X: 46_000, Y: 31_000} // character 10, inside the circle too
)

// personalTemplate is a copy of m101 as the quest_personal template id
// (aggro 0: it only fights back, so the tests' players stay alive).
func personalTemplate(src fixtureSource, id string) map[string]any {
	for _, r := range src.Snapshot.ActiveRows("monster/monster_templates") {
		if r["id"] == "m101" {
			c := maps.Clone(r)
			c["id"], c["monster_id"], c["tags"], c["aggro_m"] = id, id, []any{personal.Tag}, int64(0)
			return c
		}
	}
	panic("m101 not configured")
}

func personalRow(id, marker, tpl string) map[string]any {
	return map[string]any{"id": id, "unit_id": id, "map_id": "test_marsh", "monster_id": tpl, "status": "active",
		"trigger_marker_id": marker, "trigger_radius_m": 5.0, "leave_radius_m": 12.0,
		"objective_event_type": "KILL", "objective_ref": tpl}
}

func personalRows(src fixtureSource) {
	src.extra["monster/monster_templates"] = append(src.extra["monster/monster_templates"],
		personalTemplate(src, puTemplate), personalTemplate(src, puTemplate2))
	src.extra[personal.Table] = append(src.extra[personal.Table],
		personalRow(puID, "pu_marsh_den", puTemplate), personalRow(puID2, "pu_marsh_den2", puTemplate2))
}

func killWatch(v int64, templates ...string) port.QuestLog {
	l := port.QuestLog{Version: v}
	for _, tpl := range templates {
		l.Watches = append(l.Watches, port.QuestWatch{Kind: port.QuestKill, Ref: tpl})
	}
	return l
}

// personalRig is the travel harness with the personal unit rows and
// character 9 on test_marsh outside the circle, its log watching a kill of
// m_test_personal.
func personalRig(t *testing.T) (*travelRig, *fakeQuests) {
	t.Helper()
	f := &fakeQuests{log: killWatch(1, puTemplate)}
	r := travelHarnessDeps(t, personalRows, func(d *Deps) { d.Quests = f })
	r.toMarsh()
	r.placeAt(marshMap, 9, puFar)
	r.settle(2)
	return r, f
}

// personalUnits are the personal monsters on test_marsh.
func (r *travelRig) personalUnits() []entity.Entity {
	var out []entity.Entity
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) {
		for _, e := range sc.Entities().All() {
			if e.Kind == entity.Monster && e.OnlyFor != 0 {
				out = append(out, *e)
			}
		}
	})
	return out
}

func (r *travelRig) entityOf(c port.CharacterID) entity.ID {
	var id entity.ID
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) {
		if e, ok := sc.Entities().ByCharacter(c); ok {
			id = e.ID
		}
	})
	return id
}

func (r *travelRig) joinMarsh(c port.CharacterID, at geom.Pt) {
	r.t.Helper()
	r.store.rows[c] = port.CharacterState{Character: c, Map: marshMap, PosXMM: int32(at.X), PosYMM: int32(at.Y),
		HP: 1000, MP: 1000, SnapshotUnixMs: 1}
	if _, err := r.join(c, port.ConnID(fmt.Sprintf("c-%d", c))); err != nil {
		r.t.Fatal(err)
	}
	r.placeAt(marshMap, c, at)
	r.settle(3)
}

func TestPersonalUnitSpawnsInTheCircleForTheOwner(t *testing.T) {
	r, _ := personalRig(t)
	r.settle(5)
	if got := r.personalUnits(); len(got) != 0 {
		t.Fatalf("unit outside the circle: %+v", got)
	}
	r.placeAt(marshMap, 9, puInside)
	r.settle(3)
	got := r.personalUnits()
	if len(got) != 1 {
		t.Fatalf("%d personal units in the circle", len(got))
	}
	u := got[0]
	if u.OnlyFor != r.entityOf(9) || u.Template != puTemplate || u.Move.Pos() != puCenter || u.Home.Pool != "" ||
		u.Home.Pos != puCenter || !u.Alive {
		t.Fatalf("unit %+v at %v", u.Template, u.Move.Pos())
	}
}

func TestPersonalUnitNeedsTheObjective(t *testing.T) {
	r, f := personalRig(t)
	f.set(port.QuestLog{Version: 2})
	r.s.reloadQuests(9)
	r.settle(10)
	r.placeAt(marshMap, 9, puInside)
	r.settle(5)
	if got := r.personalUnits(); len(got) != 0 {
		t.Fatalf("unit without the objective: %+v", got)
	}
}

// The unit is the owner's alone: a second character with the same
// objective in the same circle gets its own; neither sees, targets or is
// pulled by the other's unit.
func TestPersonalUnitIsTheOwnersAlone(t *testing.T) {
	r, _ := personalRig(t)
	r.placeAt(marshMap, 9, puInside)
	r.joinMarsh(10, puOther)
	r.settle(3)
	units := r.personalUnits()
	if len(units) != 2 {
		t.Fatalf("%d units for two characters", len(units))
	}
	p9, p10 := r.entityOf(9), r.entityOf(10)
	mine := map[entity.ID]entity.ID{}
	for _, u := range units {
		mine[u.OnlyFor] = u.ID
	}
	u9, u10 := mine[p9], mine[p10]
	if u9 == 0 || u10 == 0 {
		t.Fatalf("owners %v, players %d %d", mine, p9, p10)
	}
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) {
		e9, _ := sc.Entities().Get(p9)
		e10, _ := sc.Entities().Get(p10)
		x9, _ := sc.Entities().Get(u9)
		v9, v10 := sc.Visible(e9), sc.Visible(e10)
		if !slices.Contains(v9, aoi.ID(u9)) || slices.Contains(v9, aoi.ID(u10)) {
			t.Errorf("character 9 sees %v (own %d, other %d)", v9, u9, u10)
		}
		if !slices.Contains(v10, aoi.ID(u10)) || slices.Contains(v10, aoi.ID(u9)) {
			t.Errorf("character 10 sees %v (own %d, other %d)", v10, u10, u9)
		}
		if !hit.Hostile(e9, x9) || hit.Hostile(e10, x9) || hit.Hostile(x9, e10) || !hit.Hostile(x9, e9) {
			t.Error("character 9's unit fights someone else")
		}
		x9.Mob.Aggro = 20_000 // pull everyone in reach on the next AI phase
	})
	r.settle(2)
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) {
		x9, _ := sc.Entities().Get(u9)
		for _, th := range x9.Mob.Threat {
			if th.Source != p9 {
				t.Errorf("character 9's unit has %d in its threat table", th.Source)
			}
		}
		if len(x9.Mob.Threat) == 0 {
			t.Error("character 9's unit did not pull its owner")
		}
	})
}

// The unit leaves when its owner walks beyond the leave radius (not when
// only out of the circle), leaves the map or no longer has the objective.
func TestPersonalUnitLeaves(t *testing.T) {
	r, f := personalRig(t)
	r.placeAt(marshMap, 9, puInside)
	r.settle(3)
	r.placeAt(marshMap, 9, puNear)
	r.settle(3)
	if len(r.personalUnits()) != 1 {
		t.Fatal("unit gone inside the leave radius")
	}
	r.placeAt(marshMap, 9, puFar)
	r.settle(3)
	if got := r.personalUnits(); len(got) != 0 {
		t.Fatalf("unit on beyond the leave radius: %+v", got)
	}

	r.placeAt(marshMap, 9, puInside)
	r.settle(3)
	if _, err := r.leave(9, "c-9", port.LeaveDisconnect); err != nil {
		t.Fatal(err)
	}
	r.settle(3)
	if got := r.personalUnits(); len(got) != 0 {
		t.Fatalf("unit on after its owner left: %+v", got)
	}
	if _, err := r.join(9, "c-9b"); err != nil {
		t.Fatal(err)
	}
	if !r.waitMap(9, marshMap, 100) {
		t.Fatalf("rejoined on %s", r.mapOf(9))
	}
	r.placeAt(marshMap, 9, puInside)
	r.settle(3)
	if len(r.personalUnits()) != 1 {
		t.Fatal("no unit after the rejoin")
	}
	f.set(port.QuestLog{Version: 5})
	r.s.reloadQuests(9)
	r.settle(10)
	if got := r.personalUnits(); len(got) != 0 {
		t.Fatalf("unit on after the objective was done: %+v", got)
	}
}

// One personal unit per character: two circles overlapping, both watched,
// give one unit.
func TestPersonalUnitOnePerCharacter(t *testing.T) {
	r, f := personalRig(t)
	f.set(killWatch(2, puTemplate, puTemplate2))
	r.s.reloadQuests(9)
	r.settle(10)
	r.placeAt(marshMap, 9, geom.Pt{X: 49_000, Y: 31_000})
	r.settle(5)
	if got := r.personalUnits(); len(got) != 1 {
		t.Fatalf("%d units for one character", len(got))
	}
}

// The defeat hands the owner one KILL fact of the template and no kill
// settlement; the unit does not come back while the log is unchanged and
// the owner stays in the circle; walking out and back brings a new one.
func TestPersonalUnitDefeatHandsOutAKill(t *testing.T) {
	kills := &fakeKills{answer: func(int) (lootplan.SettleResult, error) { return lootplan.SettleResult{}, nil }}
	f := &fakeQuests{log: killWatch(1, puTemplate)}
	r := travelHarnessDeps(t, personalRows, func(d *Deps) { d.Quests, d.Kills = f, kills })
	r.toMarsh()
	r.placeAt(marshMap, 9, puInside)
	r.settle(3)
	units := r.personalUnits()
	if len(units) != 1 {
		t.Fatalf("%d units", len(units))
	}
	owner := r.entityOf(9)
	r.onMap(marshMap, func(tk zone.Tick, sc *scene.Scene) { lethal(sc, units[0].ID, owner, tk) })
	r.settle(10)
	if got := r.personalUnits(); len(got) != 0 {
		t.Fatalf("unit back at once: %+v", got)
	}
	_, recs := f.state()
	if len(recs) != 1 || recs[0].Kind != port.QuestKill || recs[0].Ref != puTemplate || recs[0].Character != 9 ||
		recs[0].MapID != "test_marsh" {
		t.Fatalf("quest records %+v", recs)
	}
	kills.mu.Lock()
	plans := len(kills.plans)
	kills.mu.Unlock()
	if plans != 0 {
		t.Fatalf("%d kill settlements for a personal unit", plans)
	}
	r.placeAt(marshMap, 9, puNear)
	r.settle(3)
	r.placeAt(marshMap, 9, puInside)
	r.settle(3)
	if got := r.personalUnits(); len(got) != 1 {
		t.Fatalf("%d units after walking out and back", len(got))
	}
}

// The unit's stats are its template's at its node by the rank formula,
// whole (the weakened variant is its own template row, no discount in
// code).
func TestPersonalUnitStatsFromTemplate(t *testing.T) {
	r, _ := personalRig(t)
	r.placeAt(marshMap, 9, puInside)
	r.settle(3)
	units := r.personalUnits()
	if len(units) != 1 {
		t.Fatalf("%d units", len(units))
	}
	want, err := r.rt.factory.Monster(r.rt.tpls[puTemplate], puCenter)
	if err != nil {
		t.Fatal(err)
	}
	u := units[0]
	hpMax, _ := want.Stats.Get(attr.StatHPMax)
	if u.Stats.Values != want.Stats.Values || u.Combat.HP != hpMax || u.Combat.Interval != want.Combat.Interval {
		t.Fatalf("unit stats %v hp %d, want %v hp %d", u.Stats.Values, u.Combat.HP, want.Stats.Values, hpMax)
	}
}

// ISS-365②: the owner dying does not take the unit off; the unit gives up
// its dead target and goes home by the ordinary monster rule, back at full
// HP, so an owner revived near the circle (within the leave radius) meets
// the same unit whole and may attack it again.
func TestPersonalUnitOwnerDeathLeavesItWhole(t *testing.T) {
	r, _ := personalRig(t)
	r.placeAt(marshMap, 9, puInside)
	r.settle(3)
	units := r.personalUnits()
	if len(units) != 1 {
		t.Fatalf("%d units", len(units))
	}
	id := units[0].ID
	var hpMax int64
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) {
		u, _ := sc.Entities().Get(id)
		hpMax, _ = u.Stats.Get(attr.StatHPMax)
		u.Combat.HP = hpMax / 2 // wounded in the fight
		u.Mob.Aggro = 20_000    // and fighting its owner on the next AI phase
	})
	r.settle(3)
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) {
		u, _ := sc.Entities().Get(id)
		if len(u.Mob.Threat) == 0 || u.Combat.HP >= hpMax {
			t.Fatalf("unit not fighting wounded: threat %v HP %d/%d", u.Mob.Threat, u.Combat.HP, hpMax)
		}
		u.Mob.Aggro = 0
		kill(sc, 9)
	})
	r.settle(40) // gives up the dead owner and walks the 3 m home
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) {
		if p, ok := sc.Entities().ByCharacter(9); ok { // revived where it fell
			p.Alive, p.Life = true, entity.LifeAlive
		}
	})
	r.settle(3)
	r.onMap(marshMap, func(_ zone.Tick, sc *scene.Scene) {
		u, ok := sc.Entities().Get(id)
		p, _ := sc.Entities().ByCharacter(9)
		if !ok {
			t.Fatal("the owner's death took the unit off")
		}
		if u.Combat.HP != hpMax || len(u.Mob.Threat) != 0 {
			t.Fatalf("unit after its owner's death: HP %d/%d, threat %v", u.Combat.HP, hpMax, u.Mob.Threat)
		}
		if !hit.Hostile(p, u) {
			t.Fatal("the revived owner cannot attack its unit")
		}
	})
}

// Assembly refuses a unit whose template is not quest_personal or whose
// trigger is not an EVENT marker of its map.
func TestAssembleRejectsBadPersonalUnit(t *testing.T) {
	for name, mutate := range map[string]func(fixtureSource){
		"untagged": func(src fixtureSource) {
			src.extra[personal.Table][0]["monster_id"], src.extra[personal.Table][0]["objective_ref"] = "m101", "m101"
		},
		"marker": func(src fixtureSource) { src.extra[personal.Table][0]["trigger_marker_id"] = "pu_missing" },
		"npc marker": func(src fixtureSource) {
			src.extra[personal.Table][0]["trigger_marker_id"] = "npc_marsh_escort_stand"
		},
	} {
		src, maps := handoffFixture(t)
		personalRows(src)
		mutate(src)
		if _, err := Assemble(src, Options{Maps: maps}); !errors.Is(err, personal.ErrConfig) {
			t.Errorf("%s: Assemble %v, want personal.ErrConfig", name, err)
		}
	}
}

// lethal brings unit id to zero HP by attacker as a lethal settlement
// does (a test stand-in for the owner's killing blow); the death phase
// finishes it.
func lethal(sc *scene.Scene, id, attacker entity.ID, tk zone.Tick) {
	if e, ok := sc.Entities().Get(id); ok {
		e.Combat.HP = 0
		death.Lock(e, attacker, 4242, tk.At)
	}
}
