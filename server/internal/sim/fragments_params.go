package sim

import (
	"fmt"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Parameter sets the fragment model reads: the player-behaviour
// assumptions (simulation only) and the soul slot rule (08 §4).
const (
	fragmentSet  = "SIM-FRAGMENT-V1"
	soulSlotsSet = "SOUL-SLOTS-V1"
	fpScale      = 10000.0
)

// RealmCave is one major realm's typical play: ordinary field plus the
// cave tier of its level.
type RealmCave struct {
	Realm build.RealmID
	Cave  string
}

// FragmentParams are the fragment model's player-behaviour assumptions
// (DEC-2026-088 补充). They are not game rules: they live in the
// SIM-FRAGMENT-V1 parameter set, which only the simulation reads.
type FragmentParams struct {
	DeathRate    map[string]float64      // deaths per effective cave hour by cave tier
	Sensitivity  []float64               // death-rate multipliers
	SalvageShare map[build.Grade]float64 // share of dropped souls salvaged; the rest are kept
	FieldShare   float64                 // share of an effective hour in the ordinary field
	CaveShare    float64                 // share in the realm's cave
	Combos       []RealmCave
}

// BindFragmentParams reads SIM-FRAGMENT-V1; grades name the salvage keys.
func BindFragmentParams(src bind.Source, grades []build.Grade) (FragmentParams, error) {
	r := bind.Resolver{Src: src}
	num := func(key string, scale float64) (float64, error) {
		v, err := r.Int("param:" + fragmentSet + "/" + key)
		return float64(v) / scale, err
	}
	p := FragmentParams{DeathRate: map[string]float64{}, SalvageShare: map[build.Grade]float64{}}
	var err error
	for _, tier := range []string{"HUANG", "XUAN", "DI", "TIAN"} {
		if p.DeathRate[tier], err = num("death_rate_fp."+strings.ToLower(tier), fpScale); err != nil {
			return p, err
		}
	}
	for _, k := range []string{"low", "base", "high"} {
		v, err := num("sensitivity_fp."+k, fpScale)
		if err != nil {
			return p, err
		}
		p.Sensitivity = append(p.Sensitivity, v)
	}
	for _, g := range grades {
		if p.SalvageShare[g], err = num("salvage_share_bps."+string(g), fpScale); err != nil {
			return p, err
		}
	}
	if p.FieldShare, err = num("combo.field_share_bps", fpScale); err != nil {
		return p, err
	}
	if p.CaveShare, err = num("combo.cave_share_bps", fpScale); err != nil {
		return p, err
	}
	p.Combos, err = bindCombos(r)
	return p, err
}

func bindCombos(r bind.Resolver) ([]RealmCave, error) {
	v, err := r.Value("param:" + fragmentSet + "/combo.realms")
	if err != nil {
		return nil, err
	}
	realms, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s/combo.realms: want a list, got %T", fragmentSet, v)
	}
	out := make([]RealmCave, 0, len(realms))
	for _, x := range realms {
		realm, _ := x.(string)
		c, err := r.Value("param:" + fragmentSet + "/combo.cave." + realm)
		if err != nil {
			return nil, err
		}
		cave, ok := c.(string)
		if !ok {
			return nil, fmt.Errorf("%s/combo.cave.%s: want an id, got %T", fragmentSet, realm, c)
		}
		out = append(out, RealmCave{Realm: build.RealmID(realm), Cave: cave})
	}
	return out, nil
}

// BuildSlots is the configured number of build soul slots (08 §4): the
// worn souls whose compatibility a cave death reduces.
func BuildSlots(src bind.Source) (int, error) {
	n, err := bind.Resolver{Src: src}.Int("param:" + soulSlotsSet + "/build_slots")
	if err != nil {
		return 0, err
	}
	if n < 0 {
		return 0, fmt.Errorf("%s/build_slots: %d", soulSlotsSet, n)
	}
	return int(n), nil
}

// NewFragmentInput collects the fragment model's input: the bound loot,
// soul and economy rules, the repair-cap inputs, the build slots and the
// SIM-FRAGMENT-V1 assumptions.
func NewFragmentInput(b bind.Bundle, src bind.Source) (FragmentInput, error) {
	if err := b.Err(bind.Loot); err != nil {
		return FragmentInput{}, err
	}
	rc, err := NewRepairCapInput(b, src)
	if err != nil {
		return FragmentInput{}, err
	}
	params, err := BindFragmentParams(src, b.Loot.Params.Grades)
	if err != nil {
		return FragmentInput{}, err
	}
	slots, err := BuildSlots(src)
	if err != nil {
		return FragmentInput{}, err
	}
	return FragmentInput{Loot: b.Loot.Params, Soul: b.Soul.Params, KillsPerHour: b.Econ.Params.Trade.Baseline.KillsPerHour,
		Params: params, Cap: rc, EquippedSouls: slots, DeathScale: 1, SoulDropScale: 1}, nil
}
