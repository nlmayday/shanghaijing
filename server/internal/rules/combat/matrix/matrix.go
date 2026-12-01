// Package matrix is the scenario library of the combat matrix (P0-A16):
// monster stat model, loadout assembly into timeline combatants, the 128
// matrix cells, the ordered PVP duel pairs, the static PVP duration
// estimator and the duration judgement (07_qa/02 §4.1, §4.3;
// 02_requirements/10 §2; 04 §3.1, §10.3; 23 §6, §9; 00 §9).
//
// Owner: A line. P0-D11 walks Cells and DuelPairs and runs them with the
// timeline kernel; it never assembles builds itself.
package matrix

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/timeline"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// ErrInvalid is returned for invalid parameters or inputs.
var ErrInvalid = errors.New("matrix: invalid input")

// MonsterTier is one row of 10 §2: stats as multiples of the node attack
// anchor A, basic attack interval, and the §2.1 utilisation and party size.
type MonsterTier struct {
	Tier        string
	HP, DEF     num.RatioFP // × A, rounded to nearest
	Attack      num.RatioFP // average attack × A
	Interval    num.Millis
	Utilization num.BPS // §2.1 hit utilisation
	Players     int64   // §2.1 players assumed against the tier
}

// StaticPlayer is the §2.1 standard player: K/A, hits per second and crit
// expectation.
type StaticPlayer struct {
	KOverA          num.RatioFP
	HitsPerSecond   num.RatioFP
	CritExpectation num.RatioFP
}

// ManualInfo is one of the eight manuals with its class, role and duel class.
type ManualInfo struct {
	Manual   build.ManualID
	Class    build.ClassID
	Role     string
	LongDuel bool // body cultivators and 回春: long duels (DEC-2026-012)
}

// CellSpec spans the matrix: bands × scenes × single/group target.
type CellSpec struct {
	Bands        []build.Band
	Scenes       []combat.SceneType
	GroupTargets int
	PVELimit     num.Millis // 04 §10.2: 60 s PVE
	PVPLimit     num.Millis // 120 s PVP
}

// BandEnd is a side of the attribute band (04 §3.1: 攻 / 中 / 防).
type BandEnd string

// DuelSpec spans the duel pairs: bands × band ends × ordered manual pairs.
type DuelSpec struct {
	Bands []build.Band
	Ends  []BandEnd
	Limit num.Millis
	// FarStart is the far-start opening distance (04 §10.3 远距离开局;
	// COMBAT-MATRIX-V1 duels.far_start_m, 10 m, DEC-2026-106⑦), the
	// timeline Space.Start of a far-start duel.
	FarStart num.Millimetres
}

// DurationLine is one duel class's observation and blocking lines (00 §9 #1).
type DurationLine struct {
	ObserveMin, ObserveMax num.Millis
	BlockMin               num.Millis // 0 = no lower blocking line
	BlockMax               num.Millis
}

// Params are the matrix parameters.
type Params struct {
	Monsters       []MonsterTier
	MonsterSpread  num.BPS // single attack spread around the average (±)
	Static         StaticPlayer
	Manuals        []ManualInfo
	Cells          CellSpec
	Duels          DuelSpec
	Short, Long    DurationLine
	TableTolerance num.BPS     // estimator vs table difference listed above this
	Attr           attr.Params // aggregation of assembled loadouts
}

// Validate checks the parameters.
func (p Params) Validate() error {
	switch {
	case len(p.Monsters) == 0 || len(p.Manuals) == 0 || !p.MonsterSpread.IsProbability():
		return fmt.Errorf("%w: monsters, manuals and spread required", ErrInvalid)
	case p.Cells.GroupTargets < 2 || p.Cells.PVELimit <= 0 || p.Cells.PVPLimit <= 0 || p.Duels.Limit <= 0 || p.Duels.FarStart < 0:
		return fmt.Errorf("%w: cell or duel spec", ErrInvalid)
	case p.Short.BlockMax <= 0 || p.Long.BlockMax <= 0 || p.TableTolerance < 0:
		return fmt.Errorf("%w: duration lines", ErrInvalid)
	}
	for _, m := range p.Monsters {
		if m.Tier == "" || m.HP <= 0 || m.Interval <= 0 || m.Players < 1 {
			return fmt.Errorf("%w: monster tier %q", ErrInvalid, m.Tier)
		}
	}
	return nil
}

func (p Params) tier(id string) (MonsterTier, error) {
	i := slices.IndexFunc(p.Monsters, func(m MonsterTier) bool { return m.Tier == id })
	if i < 0 {
		return MonsterTier{}, fmt.Errorf("%w: unknown monster tier %q", ErrInvalid, id)
	}
	return p.Monsters[i], nil
}

func (p Params) manual(id build.ManualID) ManualInfo {
	for _, m := range p.Manuals {
		if m.Manual == id {
			return m
		}
	}
	return ManualInfo{}
}

// MonsterStats are a monster's panel values at a node.
type MonsterStats struct {
	HP, DEF              int64
	AttackMin, AttackMax int64 // average × (1 ∓ spread), rounded to nearest
	Interval             num.Millis
}

// MonsterPanel computes 10 §2 at a node: HP and DEF round to nearest; the
// attack interval bounds are the average × (1 ∓ spread), rounded to nearest
// so that the integer interval keeps its average; the damage formula floors
// at its end.
func MonsterPanel(p Params, tier string, a attr.NodeAnchors) (MonsterStats, error) {
	m, err := p.tier(tier)
	if err != nil {
		return MonsterStats{}, err
	}
	if a.Attack <= 0 {
		return MonsterStats{}, fmt.Errorf("%w: node anchors", ErrInvalid)
	}
	hp, err := m.HP.Apply(a.Attack, num.HalfUp)
	if err != nil {
		return MonsterStats{}, err
	}
	def, err := m.DEF.Apply(a.Attack, num.HalfUp)
	if err != nil {
		return MonsterStats{}, err
	}
	scale := int64(num.RatioScale) * num.BPSScale
	lo, err := num.MulDiv(a.Attack*int64(m.Attack), num.BPSScale-int64(p.MonsterSpread), scale, num.HalfUp)
	if err != nil {
		return MonsterStats{}, err
	}
	hi, err := num.MulDiv(a.Attack*int64(m.Attack), num.BPSScale+int64(p.MonsterSpread), scale, num.HalfUp)
	if err != nil {
		return MonsterStats{}, err
	}
	return MonsterStats{HP: hp, DEF: def, AttackMin: lo, AttackMax: hi, Interval: m.Interval}, nil
}

// MonsterCombatant turns a monster panel into a timeline combatant with a
// basic attack at its interval. Monsters have no crit, penetration or
// lifesteal (10 §2).
func MonsterCombatant(p Params, tier string, a attr.NodeAnchors, id string, side int) (timeline.Combatant, error) {
	m, err := MonsterPanel(p, tier, a)
	if err != nil {
		return timeline.Combatant{}, err
	}
	stats := map[attr.StatID]attr.StatValue{}
	for _, s := range attr.AllStats() {
		stats[s] = attr.StatValue{Stat: s}
	}
	set := func(s attr.StatID, v int64) { stats[s] = attr.StatValue{Stat: s, Effective: v} }
	set(attr.StatHPMax, m.HP)
	set(attr.StatDef, m.DEF)
	set(attr.StatAtkMin, m.AttackMin)
	set(attr.StatAtkMax, m.AttackMax)
	return timeline.Combatant{
		ID: id, Side: side, Anchors: a,
		Panel:       attr.Panel{Version: 1, Layer: attr.LayerCombat, Stats: stats},
		BasicAttack: skill.Contract{SkillID: build.SkillID("monster-" + tier), Route: skill.RouteBasic, Cooldown: m.Interval, Coefficient: num.RatioOne, ChargeCount: 1},
		Policy:      timeline.Policy{Kind: timeline.PolicyPriority},
	}, nil
}

// StaticTTK is one row of the 10 §2.1 inverse table, in units of A.
type StaticTTK struct {
	EffectiveDPS float64 // per player, × A
	TTKSeconds   float64
}

// MonsterStatic reproduces 10 §2.1: effective DPS = hits/s × utilisation ×
// crit expectation × K/(K + DEF) with K = (K/A)·A; TTK = HP / (players × DPS).
func MonsterStatic(p Params, tier string) (StaticTTK, error) {
	m, err := p.tier(tier)
	if err != nil {
		return StaticTTK{}, err
	}
	k := p.Static.KOverA.Float64()
	dps := num.ProductF(p.Static.HitsPerSecond.Float64(), m.Utilization.Float64(), p.Static.CritExpectation.Float64(), k/(k+m.DEF.Float64()))
	return StaticTTK{EffectiveDPS: dps, TTKSeconds: m.HP.Float64() / (float64(m.Players) * dps)}, nil
}
