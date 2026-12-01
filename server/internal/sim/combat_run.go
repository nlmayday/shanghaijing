package sim

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Run kinds: the prefix of a replay ID.
const (
	kindMatrix   = "matrix"
	kindSustain  = "sustain" // G3/G1 scan: 60 s on an unkillable PVE target
	kindDuel     = "duel"
	kindRotation = "rotation"
)

// runSpec identifies one run; its ID is the replay ID
// (<kind>:<cell key>:<scenario seed>).
type runSpec struct {
	Kind, Key string
	Seed      uint64
}

func (s runSpec) ID() string { return s.Kind + ":" + s.Key + ":" + strconv.FormatUint(s.Seed, 10) }

func parseRunID(id string) (runSpec, error) {
	kind, rest, ok := strings.Cut(id, ":")
	i := strings.LastIndex(rest, ":")
	if !ok || i < 0 {
		return runSpec{}, fmt.Errorf("sim: replay ID %q: want <kind>:<cell>:<seed>", id)
	}
	seed, err := strconv.ParseUint(rest[i+1:], 10, 64)
	if err != nil {
		return runSpec{}, fmt.Errorf("sim: replay ID %q: seed: %w", id, err)
	}
	return runSpec{Kind: kind, Key: rest[:i], Seed: seed}, nil
}

// setup builds the scenario and combatants of a run.
func (e *CombatEnv) setup(s runSpec) (timeline.Scenario, []timeline.Combatant, error) {
	switch s.Kind {
	case kindMatrix, kindSustain:
		return e.cellSetup(s)
	case kindDuel:
		return e.duelSetup(s)
	case kindRotation:
		return e.rotationSetup(s)
	case kindExtreme:
		return e.extremeSetup(s)
	}
	return timeline.Scenario{}, nil, fmt.Errorf("sim: unknown run kind %q", s.Kind)
}

// run executes one run through the timeline kernel.
func (e *CombatEnv) run(s runSpec) (timeline.Result, []timeline.Combatant, error) {
	sc, cs, err := e.setup(s)
	if err != nil {
		return timeline.Result{}, nil, err
	}
	r, err := timeline.Run(e.Kit.Params, sc, cs)
	if err != nil {
		return r, cs, fmt.Errorf("sim: %s: %w", s.ID(), err)
	}
	return r, cs, nil
}

func (e *CombatEnv) findCell(id string) (matrix.Cell, error) {
	for _, c := range matrix.Cells(e.Matrix) {
		if c.ID == id {
			return c, nil
		}
	}
	return matrix.Cell{}, fmt.Errorf("sim: unknown matrix cell %q", id)
}

// cellSetup: the manual's ruler body (mid of its band) against the cell's
// opponents — PVE: one monster of the single tier, or group_targets of the
// group tier; PVP: the mirror, one on one or group_targets a side
// (ISS-118). A sustain run fights one unkillable single-tier monster for
// the PVE limit.
func (e *CombatEnv) cellSetup(s runSpec) (timeline.Scenario, []timeline.Combatant, error) {
	c, err := e.findCell(s.Key)
	if err != nil {
		return timeline.Scenario{}, nil, err
	}
	sc := e.scenario(timeline.ScenarioKind(s.Kind), c.Scene, c.TimeLimit, c.TargetCount, s.Seed)
	n := c.TargetCount
	if c.Scene != combat.ScenePVE {
		var cs []timeline.Combatant
		for side := range 2 {
			for i := range n {
				f, err := e.fighter(c.Manual, c.Band, endMid, fighterID(side, i), side)
				if err != nil {
					return sc, nil, err
				}
				cs = append(cs, f)
			}
		}
		return sc, cs, nil
	}
	a, err := e.fighter(c.Manual, c.Band, endMid, "a", 0)
	if err != nil {
		return sc, nil, err
	}
	tier := e.Ruler.PVEGroupTier
	if n <= 1 {
		tier = e.Ruler.PVESingleTier
	}
	ms, err := e.monsters(tier, n)
	if err != nil {
		return sc, nil, err
	}
	if s.Kind == kindSustain {
		ms[0] = withStats(ms[0], map[attr.StatID]int64{attr.StatHPMax: unkillable})
	}
	return sc, append([]timeline.Combatant{a}, ms...), nil
}

// unkillable is the HP of targets that only measure output.
const unkillable = int64(1) << 50

func fighterID(side, i int) string {
	if i == 0 {
		return []string{"a", "b"}[side]
	}
	return fmt.Sprintf("%s%d", []string{"a", "b"}[side], i)
}

// withStats returns c with the given panel values (a copy; the snapshot is
// dropped so the panel is what the kernel reads — the ruler bodies carry no
// conditional sources, so panel and snapshot agree).
func withStats(c timeline.Combatant, set map[attr.StatID]int64) timeline.Combatant {
	stats := make(map[attr.StatID]attr.StatValue, len(c.Panel.Stats))
	for k, v := range c.Panel.Stats {
		stats[k] = v
	}
	for k, v := range set {
		stats[k] = attr.StatValue{Stat: k, Effective: v}
	}
	out := c
	out.Panel = attr.Panel{Version: c.Panel.Version, Layer: c.Panel.Layer, Stats: stats}
	out.Snapshot = nil
	return out
}

// duelSetup: key <band>/<end>/<A>/<B>/<ab|ba>[/<ttk_ab|ttk_ba>]. "ab" puts
// A on side 0 with ID "a", "ba" puts A on side 1 with ID "b" (B takes the
// other); the kernel orders nothing by side or ID (DEC-2026-098). ttk_ab
// makes A undying (the run is the one-way kill time A→B, 04 §3.1), ttk_ba
// makes B undying.
//
// A variant key (P1-D18) carries the variant in front
// (v.<opening>.<start>.<terrain>.<strategy>.<B band>/<P0 key>): B fights
// at the variant's band when it names one (cross-tier), and the duel
// takes the variant's field, opening and strategy.
func (e *CombatEnv) duelSetup(s runSpec) (timeline.Scenario, []timeline.Combatant, error) {
	v, key, err := splitVariant(s.Key)
	if err != nil {
		return timeline.Scenario{}, nil, err
	}
	p := strings.Split(key, "/")
	if (len(p) != 5 && len(p) != 6) || (p[4] != "ab" && p[4] != "ba") || (len(p) == 6 && p[5] != oneWayAB && p[5] != oneWayBA) {
		return timeline.Scenario{}, nil, fmt.Errorf("sim: duel key %q", s.Key)
	}
	sc := e.scenario(kindDuel, combat.ScenePVP, e.Matrix.Duels.Limit, 1, s.Seed)
	ids, sides := [2]string{"a", "b"}, [2]int{0, 1}
	if p[4] == "ba" {
		ids, sides = [2]string{"b", "a"}, [2]int{1, 0}
	}
	bandB := build.Band(p[0])
	if v.BandB != "" {
		bandB = v.BandB
	}
	a, err := e.fighter(build.ManualID(p[2]), build.Band(p[0]), matrix.BandEnd(p[1]), ids[0], sides[0])
	if err != nil {
		return sc, nil, err
	}
	b, err := e.fighter(build.ManualID(p[3]), bandB, matrix.BandEnd(p[1]), ids[1], sides[1])
	if err != nil {
		return sc, nil, err
	}
	if len(p) == 6 {
		a.Undying, b.Undying = p[5] == oneWayAB, p[5] == oneWayBA
	}
	cs := []timeline.Combatant{a, b}
	e.positional(&sc, cs, v)
	return sc, cs, nil
}

func breakdownOf(r timeline.Result, id string) timeline.Breakdown {
	for _, b := range r.Breakdown {
		if b.CombatantID == id {
			return b
		}
	}
	return timeline.Breakdown{}
}

// eventHash fingerprints an event stream.
func eventHash(r timeline.Result) string {
	h := sha256.New()
	for _, ev := range r.Events {
		fmt.Fprintf(h, "%+v\n", ev)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// nearestRank is the nearest-rank percentile of sorted values.
func nearestRank[T int64 | float64 | num.Millis](sorted []T, q float64) T {
	if len(sorted) == 0 {
		return 0
	}
	i := int(math.Ceil(q*float64(len(sorted)))) - 1
	return sorted[min(max(i, 0), len(sorted)-1)]
}

func sortedCopy[T int64 | float64 | num.Millis](xs []T) []T {
	out := slices.Clone(xs)
	slices.Sort(out)
	return out
}

func secs(ms num.Millis) string {
	return strconv.FormatFloat(float64(ms)/num.MillisPerSecond, 'f', 1, 64)
}

func f1(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }

func f4(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }

func pctStr(v float64) string { return strconv.FormatFloat(v*100, 'f', 1, 64) + "%" }

// coverage is the header line of a combat report.
func coverage(parts ...string) string { return "覆盖项：" + strings.Join(parts, "；") }

// gapNotes turns the environment gaps into report notes.
func (e *CombatEnv) gapNotes() []string {
	out := make([]string, 0, len(e.Gaps))
	for _, g := range e.Gaps {
		out = append(out, "未计入："+g)
	}
	return out
}

// anchors are the matrix node's anchors.
func (e *CombatEnv) anchors() (attr.NodeAnchors, error) {
	return bodyKit{e: e}.Anchors(e.Ruler.Node)
}
