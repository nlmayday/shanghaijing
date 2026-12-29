package sim

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ttkPlayer is the player combatant's ID in ttkCombatants.
const ttkPlayer = "a"

// EliteFight is one seeded run of a monster's kill-time cell, timed from
// the player's first damaging hit to the kill (P2-A10 completion
// criterion: "first hit to kill").
type EliteFight struct {
	Class    build.ClassID
	Manual   build.ManualID
	Seed     uint64
	FirstHit num.Millis // the player's first damage event
	End      num.Millis // the run's end (kill or time limit)
	Duration num.Millis // End - FirstHit
	Killed   bool
}

// EliteFights runs `seeds` seeded fights of the field monster at its spawn
// node against the G1 ruler (23 §6, the standard build of 10 §2) at
// playerNode, for every class's first manual: the same cell the shj-sim
// ttk field-monster section reports as P50, here run by run. The seeds
// depend on the monster, nodes and class only, so every mode replays the
// same seeds.
func EliteFights(e *CombatEnv, monster string, spawn, playerNode build.Node, mode FightMode, o CombatOptions) ([]EliteFight, error) {
	if e.ttkErr != nil {
		return nil, e.ttkErr
	}
	m, err := e.fieldMonster(monster, spawn)
	if err != nil {
		return nil, err
	}
	d, err := e.fightDowntime(m, mode)
	if err != nil {
		return nil, err
	}
	key := func(c ttkClass) string { return fmt.Sprintf("a10/%s/%d/%d/%s", monster, spawn, playerNode, c.Class) }
	return e.eliteFightsOf(m, playerNode, mode, d, o, e.ttk.Classes, key)
}

// ManualEliteFights is EliteFights for the given manuals (each with its
// class's starter kit), seeded per manual (ISS-393①: CBT-B05's kill-time
// ratio per manual).
func ManualEliteFights(e *CombatEnv, monster string, spawn, playerNode build.Node, mode FightMode, o CombatOptions, units []ttkClass) ([]EliteFight, error) {
	if e.ttkErr != nil {
		return nil, e.ttkErr
	}
	m, err := e.fieldMonster(monster, spawn)
	if err != nil {
		return nil, err
	}
	d, err := e.fightDowntime(m, mode)
	if err != nil {
		return nil, err
	}
	key := func(c ttkClass) string {
		return fmt.Sprintf("a10/%s/%d/%d/%s/%s", monster, spawn, playerNode, c.Class, c.Manual)
	}
	return e.eliteFightsOf(m, playerNode, mode, d, o, units, key)
}

// fieldMonster is the field monster spawned at spawn.
func (e *CombatEnv) fieldMonster(monster string, spawn build.Node) (ttkMonster, error) {
	for _, m := range e.ttk.Monsters {
		if m.ID == monster && m.Spawn == spawn {
			return m, nil
		}
	}
	return ttkMonster{}, fmt.Errorf("sim: %s is no field monster spawned at node %d", monster, spawn)
}

// eliteFightsOf runs o.Seeds fights per unit, seeded by key(unit).
func (e *CombatEnv) eliteFightsOf(m ttkMonster, playerNode build.Node, mode FightMode, d downtime, o CombatOptions, units []ttkClass,
	keyOf func(ttkClass) string) ([]EliteFight, error) {
	var out []EliteFight
	for _, c := range units {
		cell := ttkCell{Node: playerNode, MonsterNode: m.Spawn, Tier: m.Rank, Loadout: loadG1, Class: c}
		key := keyOf(c)
		for i := range max(o.Seeds, 1) {
			f, err := e.eliteFight(cell, mode, d, runSeed(o.Seed, key, i))
			if err != nil {
				return nil, fmt.Errorf("sim: %s: %w", key, err)
			}
			out = append(out, f)
		}
	}
	return out, nil
}

func (e *CombatEnv) eliteFight(c ttkCell, mode FightMode, d downtime, seed uint64) (EliteFight, error) {
	cs, err := e.ttkCombatants(c)
	if err != nil {
		return EliteFight{}, err
	}
	sc := e.scenario(kindTTK, combat.ScenePVE, e.Matrix.Cells.PVELimit, 1, seed)
	e.place(&sc, cs, mode, d)
	res, err := timeline.Run(e.Kit.Params, sc, cs)
	if err != nil {
		return EliteFight{}, err
	}
	return fightOf(res, c.Class, seed), nil
}

// fightOf times a run from the player's first damage event to its end.
func fightOf(res timeline.Result, c ttkClass, seed uint64) EliteFight {
	f := EliteFight{Class: c.Class, Manual: c.Manual, Seed: seed, End: res.Duration, Killed: res.EndReason == timeline.EndKill}
	if at, ok := firstHitAt(res.Events, ttkPlayer); ok {
		f.FirstHit = at
	}
	f.Duration = f.End - f.FirstHit
	return f
}

// firstHitAt is the time of source's first hit that deals damage.
func firstHitAt(evs []timeline.Event, source string) (num.Millis, bool) {
	for _, ev := range evs {
		if ev.Kind == timeline.EventHit && ev.Source == source && ev.Hit.Final > 0 {
			return ev.At, true
		}
	}
	return 0, false
}

// medianMillis is the median of ds (the mean of the middle two, floored,
// for an even count); 0 for none.
func medianMillis(ds []num.Millis) num.Millis {
	if len(ds) == 0 {
		return 0
	}
	s := sortedCopy(ds)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
