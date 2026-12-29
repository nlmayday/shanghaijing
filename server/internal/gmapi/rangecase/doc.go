package rangecase

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/goccy/go-yaml"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// The case document, in schema field order (data/schema/testcase).
type caseDoc struct {
	Kind     string        `yaml:"kind"`
	ID       string        `yaml:"id"`
	Note     string        `yaml:"note,omitempty"`
	Config   caseConfig    `yaml:"config"`
	Arena    caseArena     `yaml:"arena"`
	Loadout  caseLoadout   `yaml:"loadout"`
	Seed     uint64        `yaml:"seed"`
	Controls *caseControls `yaml:"controls,omitempty"`
	Script   caseScript    `yaml:"script"`
	Expect   []caseExpect  `yaml:"expect"`
}

type caseConfig struct {
	ConfigHash     string `yaml:"config_hash"`
	FormulaVersion string `yaml:"formula_version"`
	OnMismatch     string `yaml:"on_mismatch"`
}

type caseArena struct {
	SceneType string       `yaml:"scene_type"`
	Targets   []caseTarget `yaml:"targets"`
}

type caseTarget struct {
	Name       string `yaml:"name"`
	Kind       string `yaml:"kind"`
	MonsterID  string `yaml:"monster_id,omitempty"`
	HP         int64  `yaml:"hp,omitempty"`
	Def        int64  `yaml:"def,omitempty"`
	FightsBack bool   `yaml:"fights_back,omitempty"`
	Moves      bool   `yaml:"moves,omitempty"`
	Distance   int64  `yaml:"distance_mm"`
}

type caseLoadout struct {
	Inline inlineLoadout `yaml:"inline"`
}

type inlineLoadout struct {
	Kind     string   `yaml:"kind"`
	ID       string   `yaml:"id"`
	TestMark bool     `yaml:"test_mark"`
	ClassID  string   `yaml:"class_id"`
	Node     int      `yaml:"node"`
	ManualID string   `yaml:"manual_id"`
	SkillBar []string `yaml:"skill_bar"`
}

type caseControls struct {
	Invulnerable bool `yaml:"invulnerable,omitempty"`
	NoCooldown   bool `yaml:"no_cooldown,omitempty"`
}

type caseScript struct {
	Actions []caseAction `yaml:"actions"`
}

type caseAction struct {
	At      int64  `yaml:"at_ms"`
	Op      string `yaml:"op"`
	SkillID string `yaml:"skill_id,omitempty"`
	Target  string `yaml:"target,omitempty"`
}

type caseSelect struct {
	Event  string `yaml:"event"`
	Index  int    `yaml:"index"`
	Target string `yaml:"target"`
	Field  string `yaml:"field"`
}

type caseExpect struct {
	Select        *caseSelect `yaml:"select,omitempty"`
	EqualsFormula string      `yaml:"equals_formula,omitempty"`
	Metric        string      `yaml:"metric,omitempty"`
	Target        string      `yaml:"target,omitempty"`
	Min           *int64      `yaml:"min,omitempty"`
	Max           *int64      `yaml:"max,omitempty"`
}

// header is the comment the saved file starts with.
const header = "# 试验场保存的用例（TR-25，P1-D17）。伤害期望写成“等于公式库结果”；dps 区间（若有）是保存时的观测值。\n"

func (d *caseDoc) marshal() ([]byte, error) {
	b, err := yaml.Marshal(d)
	if err != nil {
		return nil, err
	}
	return append([]byte(header), b...), nil
}

// targets lists the placed dummies and monsters with their distance from
// the caster, and names them by entity.
func (s *session) targets(c *caster) ([]caseTarget, map[uint64]string, error) {
	var out []caseTarget
	names := map[uint64]string{}
	count := map[string]int{}
	for i, sl := range s.slots {
		var t caseTarget
		var x, y int64
		switch sl.op {
		case opDummy:
			req, err := decode(&s.rec.Inputs[sl.input], &pb.PlaceDummyRequest{})
			if err != nil {
				return nil, nil, err
			}
			t = caseTarget{Kind: "dummy", HP: req.GetHpMax(), Def: req.GetDefense(), FightsBack: req.GetFightsBack(), Moves: req.GetMoves()}
			x, y = int64(req.GetPosition().GetXMm()), int64(req.GetPosition().GetYMm())
		case opSpawn:
			req, err := decode(&s.rec.Inputs[sl.input], &pb.SpawnMonsterRequest{})
			if err != nil {
				return nil, nil, err
			}
			t = caseTarget{Kind: "monster", MonsterID: req.GetTemplateId()}
			x, y = int64(req.GetPosition().GetXMm()), int64(req.GetPosition().GetYMm())
		default:
			continue
		}
		base := strings.ToLower(t.Kind)
		if t.Kind == "monster" {
			base = t.MonsterID
		}
		count[base]++
		t.Name = fmt.Sprintf("%s%d", base, count[base])
		t.Distance = distance(c.x, c.y, x, y)
		names[s.preset+uint64(i)+1] = t.Name
		out = append(out, t)
	}
	if len(out) == 0 {
		return nil, nil, invalid("no dummy or monster was placed in the range")
	}
	return out, names, nil
}

// script is the settled casts at their times from the first, and a closing
// wait one tick after the last hit; end is the wait's time.
func (s *session) script(names map[uint64]string) ([]caseAction, int64, error) {
	t0, _ := s.rec.at(s.casts[0].tick)
	var out []caseAction
	var end int64
	for _, c := range s.casts {
		at, _ := s.rec.at(c.tick)
		a := caseAction{At: at - t0, Op: "cast", SkillID: c.skill}
		if c.target != 0 {
			n, ok := names[c.target]
			if !ok {
				return nil, 0, invalid("cast of %s at tick %d targets entity %d, not a placed dummy or monster", c.skill, c.tick, c.target)
			}
			a.Target = n
		}
		out = append(out, a)
		end = max(end, a.At)
	}
	for _, h := range s.hits {
		end = max(end, h.GetAtUnixMs()-t0)
	}
	end += s.rec.tickMillis()
	return append(out, caseAction{At: end, Op: "wait"}), end, nil
}

// formulaExpectations checks every caster hit on a named target against the
// formula library, by its index on that target.
func (s *session) formulaExpectations(names map[uint64]string) []caseExpect {
	var out []caseExpect
	index := map[string]int{}
	for _, h := range s.hits {
		n, ok := names[h.GetTargetEntityId()]
		if !ok {
			continue
		}
		out = append(out, caseExpect{Select: &caseSelect{Event: "damage", Index: index[n], Target: n, Field: "hp_damage"},
			EqualsFormula: "combat.ResolveHit"})
		index[n]++
	}
	return out
}

// bands are the observed damage per second on each hit target ± bp.
func (s *session) bands(names map[uint64]string, end, bp int64) []caseExpect {
	total := map[string]int64{}
	var order []string
	for _, h := range s.hits {
		n, ok := names[h.GetTargetEntityId()]
		if !ok {
			continue
		}
		if _, seen := total[n]; !seen {
			order = append(order, n)
		}
		total[n] += h.GetHpDamage()
	}
	var out []caseExpect
	for _, n := range order {
		lo, hi := band(total[n], end, bp)
		out = append(out, caseExpect{Metric: "dps", Target: n, Min: &lo, Max: &hi})
	}
	return out
}

// band is floor and ceil of total·1000/end·(1 ∓ bp/10000).
func band(total, end, bp int64) (int64, int64) {
	den := big.NewInt(end * bpOne)
	scaled := new(big.Int).Mul(big.NewInt(total), big.NewInt(1000))
	lo := new(big.Int).Quo(new(big.Int).Mul(scaled, big.NewInt(bpOne-bp)), den)
	hiNum := new(big.Int).Mul(scaled, big.NewInt(bpOne+bp))
	hi, rem := new(big.Int).QuoRem(hiNum, den, new(big.Int))
	if rem.Sign() > 0 {
		hi.Add(hi, big.NewInt(1))
	}
	return lo.Int64(), hi.Int64()
}
