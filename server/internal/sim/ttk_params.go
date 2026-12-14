package sim

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// ttkParams is what shj-sim ttk reads besides the combat environment
// (ISS-305①): the starter weapons, each class's first manual and the
// 10 §2.1 normal-tier kill-time targets (COMBAT-MATRIX-V1 ttk.<tier>.*).
type ttkParams struct {
	Kits    bind.StarterKits
	Classes []ttkClass
	// Tiers are the normal monster tiers with a target, in name order.
	Tiers   []string
	Targets map[string][2]num.Millis
}

type ttkClass struct {
	Class  build.ClassID
	Manual build.ManualID
}

const (
	ttkSet    = "COMBAT-MATRIX-V1"
	ttkPrefix = "ttk."
)

// bindTTK reads the kill-time regression input.
func bindTTK(src bind.Source, p item.Params) (ttkParams, error) {
	kits, err := bind.BindStarter(src, p)
	if err != nil {
		return ttkParams{}, err
	}
	out := ttkParams{Kits: kits, Targets: map[string][2]num.Millis{}}
	for _, r := range src.ActiveRows("class/classes") {
		class := build.ClassID(str(r["class_id"]))
		ms := list(r["manual_ids"])
		if _, ok := kits[class]; ok && len(ms) > 0 {
			out.Classes = append(out.Classes, ttkClass{Class: class, Manual: build.ManualID(str(ms[0]))})
		}
	}
	slices.SortFunc(out.Classes, func(a, b ttkClass) int { return strings.Compare(string(a.Class), string(b.Class)) })
	ps, ok := src.ParamSet(ttkSet)
	if !ok {
		return out, fmt.Errorf("sim: no parameter set %s", ttkSet)
	}
	for key, v := range ps.Params {
		tier, ok := strings.CutSuffix(strings.TrimPrefix(key, ttkPrefix), ".min_ms")
		if !strings.HasPrefix(key, ttkPrefix) || !ok {
			continue
		}
		lo, _ := v.Value.(int64)
		hi, _ := ps.Params[ttkPrefix+tier+".max_ms"].Value.(int64)
		if lo <= 0 || hi < lo {
			return out, fmt.Errorf("sim: %s target %d–%d ms", tier, lo, hi)
		}
		up := strings.ToUpper(tier)
		out.Tiers = append(out.Tiers, up)
		out.Targets[up] = [2]num.Millis{num.Millis(lo), num.Millis(hi)}
	}
	slices.Sort(out.Tiers)
	if len(out.Classes) == 0 || len(out.Tiers) == 0 {
		return out, fmt.Errorf("sim: kill-time regression has %d classes and %d tiers", len(out.Classes), len(out.Tiers))
	}
	return out, nil
}

// starterNodes are the nodes of the starter weapon's realm.
func starterNodes(p item.Params, start build.Node) []build.Node {
	var realm build.RealmID
	for _, a := range p.Anchors {
		if a.Node == start {
			realm = a.Realm
		}
	}
	var out []build.Node
	for _, a := range p.Anchors {
		if a.Realm == realm {
			out = append(out, a.Node)
		}
	}
	return out
}
