package sim

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Openings, terrains and strategies of the duel matrix (04 §10.3; P1-D18).
type (
	// Opening is the start: near (bodies touching) or far (COMBAT-MATRIX-V1
	// duels.far_start_m, DEC-2026-106⑦).
	Opening string
	// Terrain is open, obstacle or objective (geometry: COMBAT-MATRIX-V1
	// terrain.*, placeholders, ISS-175).
	Terrain string
	// Strategy is the fixed full-rhythm strategy of P0 or the high-level one.
	Strategy string
)

// Duel variant values.
const (
	OpeningNear      Opening  = "near"
	OpeningFar       Opening  = "far"
	TerrainOpen      Terrain  = "open"
	TerrainObstacle  Terrain  = "obstacle"
	TerrainObjective Terrain  = "objective"
	StrategyFixed    Strategy = "fixed"
	StrategyHigh     Strategy = "high"
)

// Openings, Terrains and Strategies list the values in report order.
var (
	Openings   = []Opening{OpeningNear, OpeningFar}
	Terrains   = []Terrain{TerrainOpen, TerrainObstacle, TerrainObjective}
	Strategies = []Strategy{StrategyFixed, StrategyHigh}
)

// DuelVariant is how a duel is fought. The zero value (near, open, fixed,
// same band) is the P0 duel: the P0 kernel without positions, the P0 run
// keys and seeds, so its results are the P0 duel report's byte for byte.
type DuelVariant struct {
	Opening  Opening
	Terrain  Terrain
	Strategy Strategy
	Start    num.Millimetres // far opening distance; 0: duels.far_start_m
	BandB    build.Band      // B's band in a cross-tier duel; "": A's band
}

func (v DuelVariant) norm() DuelVariant {
	if v.Opening == "" {
		v.Opening = OpeningNear
	}
	if v.Terrain == "" {
		v.Terrain = TerrainOpen
	}
	if v.Strategy == "" {
		v.Strategy = StrategyFixed
	}
	return v
}

// Legacy reports the P0 duel (its run keys carry no variant).
func (v DuelVariant) Legacy() bool {
	return !v.positional() && v.BandB == ""
}

// positional reports a variant fought with positions: all but the near
// start on open ground with the fixed strategy, which is the P0 kernel
// (also for a cross-tier duel).
func (v DuelVariant) positional() bool {
	n := v.norm()
	return n.Opening != OpeningNear || n.Terrain != TerrainOpen || n.Strategy != StrategyFixed
}

// Validate checks the variant's values.
func (v DuelVariant) Validate() error {
	n := v.norm()
	if !contains(Openings, n.Opening) || !contains(Terrains, n.Terrain) || !contains(Strategies, n.Strategy) || n.Start < 0 {
		return fmt.Errorf("sim: duel variant %+v", v)
	}
	return nil
}

func contains[T comparable](xs []T, x T) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// variantPrefix marks a variant run key: v.<opening>.<start mm>.<terrain>.<strategy>.<B band>.
const variantPrefix = "v."

func (v DuelVariant) prefix() string {
	n := v.norm()
	return fmt.Sprintf("%s%s.%d.%s.%s.%s", variantPrefix, n.Opening, n.Start, n.Terrain, n.Strategy, n.BandB)
}

// key is the run key of a duel game: the P0 key, behind the variant's
// prefix unless it is the P0 duel.
func (v DuelVariant) key(d matrix.Duel, order string) string {
	if v.Legacy() {
		return duelKey(d, order)
	}
	return v.prefix() + "/" + duelKey(d, order)
}

func parseVariant(s string) (DuelVariant, error) {
	p := strings.Split(strings.TrimPrefix(s, variantPrefix), ".")
	if len(p) != 5 {
		return DuelVariant{}, fmt.Errorf("sim: duel variant %q", s)
	}
	start, err := strconv.ParseInt(p[1], 10, 64)
	if err != nil {
		return DuelVariant{}, fmt.Errorf("sim: duel variant %q: %w", s, err)
	}
	v := DuelVariant{Opening: Opening(p[0]), Start: num.Millimetres(start), Terrain: Terrain(p[2]), Strategy: Strategy(p[3]), BandB: build.Band(p[4])}
	return v, v.Validate()
}

// splitVariant cuts a variant prefix off a duel run key.
func splitVariant(key string) (DuelVariant, string, error) {
	if !strings.HasPrefix(key, variantPrefix) {
		return DuelVariant{}, key, nil
	}
	head, rest, _ := strings.Cut(key, "/")
	v, err := parseVariant(head)
	return v, rest, err
}

// start is the opening distance: bodies touching for the near start, else
// the variant's or COMBAT-MATRIX-V1's far start.
func (e *CombatEnv) start(v DuelVariant) num.Millimetres {
	switch {
	case v.norm().Opening == OpeningNear:
		return 2 * e.BodyRadius
	case v.Start > 0:
		return v.Start
	}
	return e.Matrix.Duels.FarStart
}

// space is the variant's field (placeholder geometry, ISS-175).
func (e *CombatEnv) space(v DuelVariant) *timeline.Space {
	t, h := e.Ruler.Terrain, int64(e.Ruler.Terrain.FieldHalf)
	s := &timeline.Space{Start: e.start(v), BodyRadius: e.BodyRadius,
		Bounds: timeline.Box{Min: geom.Pt{X: -h, Y: -h}, Max: geom.Pt{X: h, Y: h}}}
	switch v.norm().Terrain {
	case TerrainObstacle:
		hx, hy := int64(t.ObstacleHalfX), int64(t.ObstacleHalfY)
		s.Obstacles = []timeline.Box{{Min: geom.Pt{X: -hx, Y: -hy}, Max: geom.Pt{X: hx, Y: hy}}}
	case TerrainObjective:
		s.Objective = timeline.Circle{Radius: t.ObjectiveRadius}
	}
	return s
}

// positional puts a duel's two combatants into the variant: the field,
// the opening (a near start in the obstacle terrain stands beside the
// obstacle, two body radii clear of its end, as the obstacle would
// otherwise hold both) and the strategy of both sides.
func (e *CombatEnv) positional(sc *timeline.Scenario, cs []timeline.Combatant, v DuelVariant) {
	if !v.positional() {
		return
	}
	sc.Space = e.space(v)
	if v.norm().Opening == OpeningNear && v.norm().Terrain == TerrainObstacle {
		start, y := int64(sc.Space.Start), -int64(e.Ruler.Terrain.ObstacleHalfY)-2*int64(e.BodyRadius)
		for i := range cs {
			p, f := geom.Pt{X: -start / 2, Y: y}, uint32(0)
			if cs[i].Side != 0 {
				p, f = geom.Pt{X: start - start/2, Y: y}, 180_000
			}
			cs[i].Pos, cs[i].Facing = &p, f
		}
	}
	if v.norm().Strategy != StrategyHigh {
		return
	}
	plans := make([]highPlan, len(cs))
	for i := range cs {
		plans[i] = newHighPlan(cs[i], cs[1-i], e.Kit.Params.Step, e.BodyRadius, geom.Pt{})
	}
	for i := range cs {
		cs[i].Policy = plans[i].policy(highPriority(cs[i], cs[1-i], plans[i].Kite))
	}
}
