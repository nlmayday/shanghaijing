package sim

import (
	"fmt"
	"maps"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// The fragment supply and demand model (P0-G08 待核项“兽魂碎片的供需”;
// DEC-2026-088 补充). Its death rates, salvage shares and play combination
// are player-behaviour assumptions, not game rules: they come from the
// SIM-FRAGMENT-V1 parameter set and are printed in the report header.

// FragmentInput is the model's input: the configured drop, salvage, repair
// (with its cap) and wash rules, the build slot count and the assumptions.
type FragmentInput struct {
	Loot          loot.Params
	Soul          soul.Params
	KillsPerHour  int64
	Params        FragmentParams
	Cap           RepairCapInput // valuation, fragment value and cave risks of the repair cap
	EquippedSouls int            // configured build slots (08 §4)
	Realm         build.RealmID  // realm the flows are priced in (r_soul)
	DeathScale    float64        // death-rate multiplier (sensitivity)
	SoulDropScale float64        // 1 = configured soul drop chance; 0 = no soul source
}

// FragmentFlow is one scene's fragments per effective hour.
type FragmentFlow struct {
	Scene           string
	Realm           build.RealmID
	DeathsPerHour   float64
	WornGrade       build.Grade
	DropsPerHour    float64
	TopDropsPerHour float64
	Supply          float64 // salvaged souls × fragments by grade (08 §14)
	Repair          float64 // deaths × worn souls × capped repair fragments of the cave's loss (08 §15; 24 §5)
	RepairList      float64 // the same at the uncapped SOUL-REPAIR-V1 price, for reference
	Wash            float64 // kept washable souls × wash count × wash fragments (08 §13)
	Demand          float64
	Net             float64
}

// FragmentFlows lists the field and every cave tier at in.Realm.
func FragmentFlows(in FragmentInput) ([]FragmentFlow, error) {
	p := in.Loot
	if len(p.Tiers) == 0 || len(p.Grades) == 0 {
		return nil, fmt.Errorf("sim: loot params empty")
	}
	if in.Realm == "" {
		return nil, fmt.Errorf("sim: fragment flows need a realm")
	}
	tp := p.Tiers[0]
	drops := float64(in.KillsPerHour) * float64(tp.SoulRolls) * tp.SoulChance.Float64() * in.SoulDropScale
	scenes := append([]string{""}, caveTiers(p)...)
	out := make([]FragmentFlow, 0, len(scenes))
	for _, cave := range scenes {
		f, err := sceneFlow(in, cave, drops)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

func sceneFlow(in FragmentInput, cave string, drops float64) (FragmentFlow, error) {
	w := soulWeights(in.Loot, loot.DeathEvent{CaveTier: cave})
	f := FragmentFlow{Scene: sceneName(cave), Realm: in.Realm, DropsPerHour: drops}
	craft := in.Soul.Craft
	for gi, g := range in.Loot.Grades {
		sh := share(w, gi)
		if sh == 0 {
			continue
		}
		salv, err := soul.Salvage(in.Soul, build.SoulInstance{Grade: g, SoulRealm: in.Realm})
		if err != nil {
			return f, err
		}
		share := in.Params.SalvageShare[g]
		f.Supply += drops * sh * share * float64(salv.Fragments)
		if slices.Contains(craft.WashGrades, g) {
			top := drops * sh
			f.TopDropsPerHour += top
			f.Wash += top * (1 - share) * float64(craft.WashMaxCount) * float64(craft.WashFragments[g])
		}
	}
	if cave != "" {
		f.DeathsPerHour = in.Params.DeathRate[cave] * in.DeathScale
		grade, charged, list, err := repairPerDeath(in, cave, w)
		if err != nil {
			return f, err
		}
		f.WornGrade = grade
		f.Repair = f.DeathsPerHour * float64(in.EquippedSouls) * charged
		f.RepairList = f.DeathsPerHour * float64(in.EquippedSouls) * list
	}
	f.Demand = f.Repair + f.Wash
	f.Net = f.Supply - f.Demand
	return f, nil
}

// repairPerDeath is the fragments to repair one worn soul after one death
// in the cave: the soul is the cave pool's most common grade, at least the
// cave's minimum qualifying grade (08 §16.1); the loss is the cave's
// affinity loss; the price is soul.CappedRepairCost with the cap at the
// system minimum valuation and the cave's drop rate (24 §5; DEC-2026-088).
func repairPerDeath(in FragmentInput, cave string, w []uint64) (build.Grade, float64, float64, error) {
	loss, ok := in.Soul.Craft.DeathLoss[cave]
	if !ok || loss == 0 || len(w) == 0 {
		return "", 0, 0, nil
	}
	gi := 0
	for i, x := range w {
		if x > w[gi] {
			gi = i
		}
	}
	risk, ok := caveRisk(in.Cap, cave)
	if !ok {
		return "", 0, 0, fmt.Errorf("sim: no soul risk for cave %s", cave)
	}
	if mi := slices.Index(in.Loot.Grades, risk.MinGrade); mi > gi {
		gi = mi
	}
	g := in.Loot.Grades[gi]
	inst := build.SoulInstance{Grade: g, SoulRealm: in.Realm, Compatibility: in.Soul.Craft.Repair.Cap - loss}
	basis := soul.RepairCapBasis{Valuation: in.Cap.Valuation[g], DropRate: risk.DropRate, FragmentValue: in.Cap.FragmentValue}
	r, err := soul.CappedRepairCost(in.Soul, inst, soul.CategoryWild, loss, basis)
	if err != nil {
		return g, 0, 0, err
	}
	return g, float64(r.Fragments), float64(r.List.Fragments), nil
}

func sceneName(cave string) string {
	if cave == "" {
		return "FIELD"
	}
	return "CAVE_" + cave
}

// FragmentCombo is one major realm's typical play at one death-rate
// multiplier: FieldShare of the hour in the field, CaveShare in its cave.
type FragmentCombo struct {
	Realm       build.RealmID
	CaveTier    string
	Scale       float64
	Field, Cave FragmentFlow
	Supply      float64
	Repair      float64
	RepairList  float64
	Wash        float64
	Demand      float64
	Net         float64
	CutTo       int64 // per-unit xian and shen repair fragments that balance a short combo; -1 when balanced or none does
	CutOK       bool
	NetAtZero   float64 // net of a short combo with xian and shen repair fragments at 0
}

// Balanced reports whether supply covers repair and wash demand.
func (c FragmentCombo) Balanced() bool { return c.Net >= 0 }

// FragmentCombos runs every realm combination at every death-rate
// multiplier; for short ones it searches the repair fragment cut.
func FragmentCombos(in FragmentInput) ([]FragmentCombo, error) {
	var out []FragmentCombo
	for _, rc := range in.Params.Combos {
		for _, s := range in.Params.Sensitivity {
			c, err := comboAt(in, rc, s)
			if err != nil {
				return nil, err
			}
			if c, err = withCut(in, c); err != nil {
				return nil, err
			}
			out = append(out, c)
		}
	}
	return out, nil
}

func comboAt(in FragmentInput, rc RealmCave, scale float64) (FragmentCombo, error) {
	in.Realm, in.DeathScale = rc.Realm, scale
	flows, err := FragmentFlows(in)
	if err != nil {
		return FragmentCombo{}, err
	}
	c := FragmentCombo{Realm: rc.Realm, CaveTier: rc.Cave, Scale: scale, CutTo: -1}
	found := false
	for _, f := range flows {
		switch f.Scene {
		case sceneName(""):
			c.Field = f
		case sceneName(rc.Cave):
			c.Cave, found = f, true
		}
	}
	if !found {
		return c, fmt.Errorf("sim: realm %s cave %s has no loot scene", rc.Realm, rc.Cave)
	}
	fs, cs := in.Params.FieldShare, in.Params.CaveShare
	mix := func(a, b float64) float64 { return fs*a + cs*b }
	c.Supply, c.Repair, c.RepairList = mix(c.Field.Supply, c.Cave.Supply), mix(c.Field.Repair, c.Cave.Repair), mix(c.Field.RepairList, c.Cave.RepairList)
	c.Wash, c.Demand = mix(c.Field.Wash, c.Cave.Wash), mix(c.Field.Demand, c.Cave.Demand)
	c.Net = c.Supply - c.Demand
	return c, nil
}

// withCut finds, for a short combination, the largest per-unit repair
// fragment count k such that capping the top grades' (xian, shen) counts at
// k balances it.
func withCut(in FragmentInput, c FragmentCombo) (FragmentCombo, error) {
	if c.Balanced() {
		return c, nil
	}
	var top int64
	for _, g := range in.Loot.TopGrades {
		top = max(top, in.Soul.Craft.Repair.Fragments[g])
	}
	for k := top - 1; k >= 0; k-- {
		cut, err := withTopRepairFragments(in, k)
		if err != nil {
			return c, err
		}
		cc, err := comboAt(cut, RealmCave{c.Realm, c.CaveTier}, c.Scale)
		if err != nil {
			return c, err
		}
		if k == 0 {
			c.NetAtZero = cc.Net
		}
		if cc.Balanced() {
			c.CutTo, c.CutOK = k, true
			return c, nil
		}
	}
	return c, nil
}

// withTopRepairFragments returns in with the top grades' per-unit repair
// fragments capped at k (a copy; in is unchanged).
func withTopRepairFragments(in FragmentInput, k int64) (FragmentInput, error) {
	if k < 0 {
		return in, fmt.Errorf("sim: repair fragments %d", k)
	}
	frag := maps.Clone(in.Soul.Craft.Repair.Fragments)
	for _, g := range in.Loot.TopGrades {
		if v, ok := frag[g]; ok {
			frag[g] = min(v, k)
		}
	}
	in.Soul.Craft.Repair.Fragments = frag
	return in, nil
}
