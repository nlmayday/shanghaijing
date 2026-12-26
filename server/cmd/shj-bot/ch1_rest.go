package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// Resting out of aggro (test-tool values, not gameplay numbers). Standing
// still inside a spawn cluster keeps aggressive monsters pulling the bot,
// so out-of-combat regeneration never starts: a resting bot first walks
// to the nearest point no living monster and no spawn point can reach.
const (
	restMarginMm   = 4000  // kept beyond an aggro radius
	restRingStepMm = 2000  // the rest spot search walks rings this far apart
	restSearchMm   = 60000 // and gives up beyond this
	restDirs       = 16    // directions per ring
	restArriveMm   = 1000  // close enough to the rest spot
)

// hazard is a point that can pull the bot into combat within reach.
type hazard struct {
	at    geom.Pt
	reach int64
}

// monsterSeen is a living monster in view.
type monsterSeen struct {
	template string
	at       geom.Pt
}

// restAct is what a resting bot does this step.
type restAct int

const (
	restFight restAct = iota // something hits it: fight back
	restStand                // nothing can pull it here: stand and regenerate
	restWalk                 // walk to the rest spot first
	restHome                 // no rest spot in range: walk to the respawn point
)

func (a restAct) String() string {
	return [...]string{"fight", "stand", "walk", "home"}[a]
}

// restAction decides a resting step. Fighting back beats running: the
// chapter's melee monsters move as fast as the bot and chase it to their
// return radius, hitting it all the way, while a single one is an easy
// kill even at low HP.
func restAction(hit, safeHere, spotFound bool) restAct {
	switch {
	case hit:
		return restFight
	case safeHere:
		return restStand
	case spotFound:
		return restWalk
	}
	return restHome
}

// restSafe reports that no hazard reaches p.
func restSafe(p geom.Pt, hz []hazard) bool {
	for _, h := range hz {
		if geom.Dist2(p, h.at) < h.reach*h.reach {
			return false
		}
	}
	return true
}

// restSpot is from when it is safe, else the first standable safe point
// on rings around it (nearest ring first, a fixed direction order).
func restSpot(from geom.Pt, hz []hazard, standable func(geom.Pt) bool) (geom.Pt, bool) {
	if restSafe(from, hz) {
		return from, true
	}
	for r := int64(restRingStepMm); r <= restSearchMm; r += restRingStepMm {
		for i := 0; i < restDirs; i++ {
			a := float64(i) * 2 * math.Pi / restDirs
			q := geom.Pt{X: from.X + int64(float64(r)*math.Cos(a)), Y: from.Y + int64(float64(r)*math.Sin(a))}
			if restSafe(q, hz) && standable(q) {
				return q, true
			}
		}
	}
	return geom.Pt{}, false
}

// aggroOf is template's aggro radius; unknown templates get the largest.
func (d *ch1Data) aggroOf(template string) int64 {
	if a, ok := d.aggroMm[template]; ok {
		return a
	}
	return d.maxAggroMm
}

// restHazards are the living aggressive monsters and the spawn circles
// whose monsters are aggressive (a killed monster comes back there within
// seconds, sooner than a rest ends).
func restHazards(d *ch1Data, monsters []monsterSeen, circles []mapdata.Circle) []hazard {
	var hz []hazard
	for _, m := range monsters {
		if a := d.aggroOf(m.template); a > 0 {
			hz = append(hz, hazard{at: m.at, reach: a + restMarginMm})
		}
	}
	for _, c := range circles {
		a, ok := d.circleAggroMm[c.ID]
		if d.circleAggroMm == nil {
			a, ok = d.maxAggroMm, true
		}
		if c.Enabled && ok && a > 0 {
			hz = append(hz, hazard{at: c.Center, reach: c.RadiusMM + a + restMarginMm})
		}
	}
	return hz
}

// grindAvoided reports a monster of a dev or tutorial spawn.
func (d *ch1Data) grindAvoided(template string, at geom.Pt) bool {
	if d.avoidTemplates[template] {
		return true
	}
	for _, z := range d.avoidZones {
		if geom.Dist2(at, z.at) < z.reach*z.reach {
			return true
		}
	}
	return false
}

// bindRestData reads the aggro radii (monster/monster_templates) and the
// spawn groups (world/spawn_groups): which circles hold aggressive
// monsters, and which spawns are dev or tutorial only.
func bindRestData(d *ch1Data, rows func(string) []gamedata.Row, m *mapdata.Map) {
	d.aggroMm, d.circleAggroMm, d.avoidCircle, d.avoidTemplates = map[string]int64{}, map[string]int64{}, map[string]bool{}, map[string]bool{}
	for _, r := range rows("monster/monster_templates") {
		a := metresMm(r.Data["aggro_m"])
		d.aggroMm[str(r.Data["monster_id"])] = a
		d.maxAggroMm = max(d.maxAggroMm, a)
	}
	circles := map[string]mapdata.Circle{}
	for _, c := range m.SpawnCircles() {
		circles[c.ID] = c
	}
	normal := map[string]bool{}
	var special []string
	for _, r := range rows("world/spawn_groups") {
		tags, pool := strs(r.Data["tags"]), strs(r.Data["monster_pool"])
		avoid := slices.Contains(tags, "dev_only") || slices.Contains(tags, "tutorial_only")
		for _, t := range pool {
			if avoid {
				special = append(special, t)
			} else {
				normal[t] = true
			}
		}
		if str(r.Data["map_id"]) != m.ID() {
			continue
		}
		bindSpawnPoints(d, strs(r.Data["points"]), pool, avoid, metresMm(r.Data["return_radius_m"]), circles)
	}
	for _, t := range special {
		if !normal[t] {
			d.avoidTemplates[t] = true
		}
	}
}

func bindSpawnPoints(d *ch1Data, points, pool []string, avoid bool, returnMm int64, circles map[string]mapdata.Circle) {
	var aggro int64
	for _, t := range pool {
		aggro = max(aggro, d.aggroOf(t))
	}
	for _, id := range points {
		d.circleAggroMm[id] = max(d.circleAggroMm[id], aggro)
		if !avoid {
			continue
		}
		d.avoidCircle[id] = true
		if c, ok := circles[id]; ok {
			d.avoidZones = append(d.avoidZones, hazard{at: c.Center, reach: c.RadiusMM + returnMm})
		}
	}
}

// metresMm reads a configuration length in metres (integer or decimal).
func metresMm(v any) int64 {
	f, err := strconv.ParseFloat(fmt.Sprint(v), 64)
	if err != nil {
		return 0
	}
	return int64(math.Round(f * mmPerM))
}

// rest waits for out-of-combat regeneration between fights when HP is
// low: it fights back whatever hits it, otherwise walks out of every
// monster's and spawn point's aggro and stands there. True while resting.
func (b *ch1Bot) rest(now time.Time) bool {
	hp, hpMax := b.s.st.hp, b.c.hpMax
	if hpMax <= 0 {
		return false
	}
	if b.target != 0 && !b.resting {
		if v := b.s.st.entities[b.target]; v != nil && v.alive {
			return false // finish the current fight
		}
	}
	was := b.resting
	b.resting = restDecision(hp, hpMax, b.restBelow, b.restUntil, b.resting)
	if b.resting && !was && b.potionHandlesLow(now) {
		b.resting = false // potion first: the drink in this think step stands in for the rest
		return false
	}
	switch {
	case b.resting && !was:
		b.rec.restBegan(now)
		b.restCalm = false
	case !b.resting && was:
		b.rec.restEnded(now)
	}
	if !b.resting {
		return false
	}
	hit := false
	if v := b.s.st.entities[b.c.hitBy]; v != nil && v.alive && now.Sub(b.c.hitAt) < combatHitMemory {
		hit = true
	}
	var circles []mapdata.Circle
	if b.e.nv != nil { // offline tests run without a map
		circles = b.e.nv.m.SpawnCircles()
	}
	hz := restHazards(b.d, b.livingMonsters(), circles)
	safe := restSafe(b.s.st.pos, hz)
	spot, found := b.s.st.pos, safe
	if !hit && !safe && b.e.nv != nil {
		spot, found = restSpot(b.s.st.pos, hz, b.e.nv.m.Standable)
	}
	act := restAction(hit, safe, found)
	b.restStep(act, spot, now)
	return true
}

// restStep carries out one resting action.
func (b *ch1Bot) restStep(act restAct, spot geom.Pt, now time.Time) {
	if act == restFight {
		if b.restCalm {
			b.rec.restInterrupted()
			b.restCalm = false
		}
		b.engage(b.c.hitBy, false, false, now)
		return
	}
	b.restCalm = true
	b.target = 0
	switch act {
	case restStand:
		b.br.mv.halt(b.s)
	case restWalk:
		b.goNear(spot, restArriveMm, now)
	case restHome:
		b.settleCombat(now)
	}
}

// livingMonsters are the monsters in view that are alive.
func (b *ch1Bot) livingMonsters() []monsterSeen {
	var out []monsterSeen
	for id, e := range b.s.st.entities {
		if e.kind == pb.EntityKind_ENTITY_KIND_MONSTER && e.alive {
			out = append(out, monsterSeen{template: b.c.templateOf(id), at: e.pos})
		}
	}
	return out
}

// potionHandlesLow: with potion-first a ready potion replaces starting a
// rest (not while a refusal put the cached potions in doubt).
func (b *ch1Bot) potionHandlesLow(now time.Time) bool {
	if len(b.d.hpPotions) == 0 || !b.potionsTrusted(now) {
		return false
	}
	st, _ := b.c.potionStack(b.d.hpPotions)
	return potionHandlesLow(b.potionFirst, st != nil, b.s.st.readyAt[b.d.potionGroup], b.s.serverNowMs(), b.assetBusy(now))
}
