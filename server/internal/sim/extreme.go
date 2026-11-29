package sim

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// extremeKind is one of the four extremes of CBT-B03 (P1-D19): output,
// survival, cooldown and mana, and the manual's role optimum.
type extremeKind string

const (
	kindOutput   extremeKind = "OUTPUT"
	kindSurvival extremeKind = "SURVIVAL"
	kindTempo    extremeKind = "TEMPO"
	kindRole     extremeKind = "ROLE"
)

// extremeCeiling bounds the grade and aptitude of the generated pieces:
// the highest regular grade (23 §6: the G3 ruler grade) at the G3 aptitude
// floor, the same grade at the natural aptitude limit, and the top grade at
// the natural aptitude limit (the legal ceiling of 07 §4, §5).
type extremeCeiling string

const (
	ceilHighFloor extremeCeiling = "high_floor"
	ceilHighMax   extremeCeiling = "high_max"
	ceilTopMax    extremeCeiling = "top_max"
)

var (
	extremeKinds    = []extremeKind{kindOutput, kindSurvival, kindTempo, kindRole}
	extremeCeilings = []extremeCeiling{ceilHighFloor, ceilHighMax, ceilTopMax}
)

// kindExtreme is the replay-ID prefix of the extreme runs.
const kindExtreme = "extreme"

// slotUnique puts a unique item on a slot left loose by the set layout.
type slotUnique struct {
	Slot   build.SlotID
	Unique build.UniqueID
}

// extremeSpec identifies one extreme build; its key rebuilds it.
type extremeSpec struct {
	Manual  build.ManualID
	Ceiling extremeCeiling
	Kind    extremeKind
	Layout  string
	Uniques []slotUnique // in slot order
	GenSeed uint64       // RNG_GEN seed of the over-budget handling
}

// Key is <manual>/<ceiling>/<kind>/<layout>/<uniques>/g<seed>.
func (s extremeSpec) Key() string {
	u := make([]string, 0, len(s.Uniques))
	for _, x := range s.Uniques {
		u = append(u, string(x.Slot)+"="+string(x.Unique))
	}
	us := strings.Join(u, ",")
	if us == "" {
		us = "-"
	}
	return strings.Join([]string{string(s.Manual), string(s.Ceiling), string(s.Kind), s.Layout, us, "g" + strconv.FormatUint(s.GenSeed, 10)}, "/")
}

func parseExtremeKey(k string) (extremeSpec, error) {
	p := strings.Split(k, "/")
	if len(p) != 6 || !strings.HasPrefix(p[5], "g") {
		return extremeSpec{}, fmt.Errorf("sim: extreme key %q: want manual/ceiling/kind/layout/uniques/g<seed>", k)
	}
	seed, err := strconv.ParseUint(p[5][1:], 10, 64)
	if err != nil {
		return extremeSpec{}, fmt.Errorf("sim: extreme key %q: %w", k, err)
	}
	s := extremeSpec{Manual: build.ManualID(p[0]), Ceiling: extremeCeiling(p[1]), Kind: extremeKind(p[2]), Layout: p[3], GenSeed: seed}
	if p[4] != "-" {
		for _, x := range strings.Split(p[4], ",") {
			slot, u, ok := strings.Cut(x, "=")
			if !ok {
				return extremeSpec{}, fmt.Errorf("sim: extreme key %q: unique %q", k, x)
			}
			s.Uniques = append(s.Uniques, slotUnique{Slot: build.SlotID(slot), Unique: build.UniqueID(u)})
		}
	}
	return s, nil
}

func (s extremeSpec) unique(slot build.SlotID) build.UniqueID {
	for _, x := range s.Uniques {
		if x.Slot == slot {
			return x.Unique
		}
	}
	return ""
}

// extremeBuild is a selected extreme build and its loadout.
type extremeBuild struct {
	Spec    extremeSpec
	Loadout build.Loadout
}

// setLayout puts sets on slots; slots without a set are loose.
type setLayout struct {
	ID   string
	Sets map[build.SlotID]build.SetID
}

// layouts lists the legal set layouts of a manual's G3 build (23 §3 "6件
// 职业套，或4+3/4+2混搭"): the ruler layout (ruler_loadout), the class six,
// and for every generic set 2..n pieces placed on loose slots first, the
// class set keeping the rest of its slots when at least min_true_set_pieces
// remain. Identical layouts are dropped.
func (e *CombatEnv) layouts(m build.ManualID, class build.ClassID) ([]setLayout, error) {
	ruler := setLayout{ID: "ruler", Sets: map[build.SlotID]build.SetID{}}
	for _, sp := range e.Loadout.Sets[m][e.Extreme.Band] {
		for _, s := range sp.Slots {
			ruler.Sets[s] = sp.Set
		}
	}
	out := []setLayout{ruler}
	ip := e.Bundle.Item.Params
	ci := slices.IndexFunc(ip.Sets, func(s itemSetRow) bool { return s.Class == class })
	if ci < 0 {
		return nil, fmt.Errorf("sim: no class set for %s", class)
	}
	cs := ip.Sets[ci]
	out = append(out, layoutOf("c6", cs.Set, cs.Slots, "", nil))
	for _, g := range ip.Sets {
		if g.Class != "" {
			continue
		}
		order := genericOrder(g.Slots, cs.Slots)
		for n := 2; n <= len(order); n++ {
			gs := order[:n]
			var rest []build.SlotID
			for _, s := range cs.Slots {
				if !slices.Contains(gs, s) {
					rest = append(rest, s)
				}
			}
			if len(rest) < e.Extreme.MinTrue {
				continue
			}
			out = append(out, layoutOf(fmt.Sprintf("c%d+%s%d", len(rest), strings.TrimPrefix(string(g.Set), "set_"), n), cs.Set, rest, g.Set, gs))
		}
	}
	return dedupeLayouts(out), nil
}

// genericOrder puts a generic set's slots outside the class set first (in
// set order), then its class-set slots from the last class slot back.
func genericOrder(generic, class []build.SlotID) []build.SlotID {
	var out []build.SlotID
	for _, s := range generic {
		if !slices.Contains(class, s) {
			out = append(out, s)
		}
	}
	for i := len(class) - 1; i >= 0; i-- {
		if slices.Contains(generic, class[i]) {
			out = append(out, class[i])
		}
	}
	return out
}

func layoutOf(id string, cs build.SetID, cslots []build.SlotID, gs build.SetID, gslots []build.SlotID) setLayout {
	l := setLayout{ID: id, Sets: map[build.SlotID]build.SetID{}}
	for _, s := range cslots {
		l.Sets[s] = cs
	}
	for _, s := range gslots {
		l.Sets[s] = gs
	}
	return l
}

func dedupeLayouts(ls []setLayout) []setLayout {
	seen := map[string]bool{}
	var out []setLayout
	for _, l := range ls {
		keys := make([]string, 0, len(l.Sets))
		for s, set := range l.Sets {
			keys = append(keys, string(s)+"="+string(set))
		}
		sort.Strings(keys)
		sig := strings.Join(keys, ",")
		if !seen[sig] {
			seen[sig] = true
			out = append(out, l)
		}
	}
	return out
}

func (e *CombatEnv) layout(m build.ManualID, class build.ClassID, id string) (setLayout, error) {
	ls, err := e.layouts(m, class)
	if err != nil {
		return setLayout{}, err
	}
	for _, l := range ls {
		if l.ID == id {
			return l, nil
		}
	}
	return setLayout{}, fmt.Errorf("sim: manual %s has no set layout %q", m, id)
}

// ratioLimit is the band_ratio_limit row of a metric.
func (e *CombatEnv) ratioLimit(metric string) bind.RatioLimit {
	for _, l := range e.Ruler.RatioLimits {
		if l.Metric == metric {
			return l
		}
	}
	return bind.RatioLimit{}
}

// extremeBuilds selects every manual's extremes on every ceiling.
func (e *CombatEnv) extremeBuilds(o CombatOptions, manuals []build.ManualID) ([]extremeBuild, error) {
	if e.extremeErr != nil {
		return nil, e.extremeErr
	}
	type job struct {
		m build.ManualID
		c extremeCeiling
		k extremeKind
	}
	var jobs []job
	for _, m := range manuals {
		for _, c := range extremeCeilings {
			for _, k := range extremeKinds {
				jobs = append(jobs, job{m, c, k})
			}
		}
	}
	return parallel(o, len(jobs), func(i int) (extremeBuild, error) {
		return e.selectExtreme(jobs[i].m, jobs[i].c, jobs[i].k, o)
	})
}
