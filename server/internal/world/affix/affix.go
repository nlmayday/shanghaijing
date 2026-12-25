// Package affix is the variant affixes of rare monsters (P2-A10;
// 02_requirements/10 §6, monster/variant_affixes, ISS-296): the table, the
// legal pool of a monster (the rows whose banned targets do not match it),
// the draw at spawn, and the affix's attribute sources (combat-and-items.md
// rule D3 way 1). The affix's triggers (every Nth basic attack, on hit, on
// death) are registered by the scene from the modifiers' kinds (way 2); no
// code branches on an affix ID. An affix never changes the loot: the table
// refuses a row with extra_loot_rolls other than 0 (10 §6 last paragraph)
// and the death settlement has no affix input.
package affix

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Table is the configuration table of the affixes.
const Table = "monster/variant_affixes"

// ErrConfig: an affix row the runtime cannot use.
var ErrConfig = errors.New("affix: invalid configuration")

// Kind is a modifier kind (variant_affixes.modifiers[].kind).
type Kind string

// Modifier kinds (schema monster/variant_affixes).
const (
	StatRatio      Kind = "STAT_RATIO"
	AttackInterval Kind = "ATTACK_INTERVAL_RATIO"
	NthBasicHit    Kind = "NTH_BASIC_EXTRA_HIT"
	OnHitStatus    Kind = "ON_HIT_STATUS"
	OnDeathArea    Kind = "ON_DEATH_AREA"
	SameAffixAura  Kind = "SAME_AFFIX_AURA"
	providerID          = "affix"
	sourceGroup         = attr.Group("affix")
	extraLootRolls      = "extra_loot_rolls"
)

// Banned-target codes (ISS-296).
const (
	BanTeamBoss        = "team_boss"
	BanShieldPhaseBoss = "boss_with_shield_phase"
	BanNormalRanged    = "normal_ranged"
	BanNewbieNode1     = "newbie_node_1"
	BanCaveExtraction  = "cave_extraction_zone"
	BanSoloBoss        = "solo_boss"
)

// Monster ranks the banned-target codes read (monster_templates.rank).
const (
	rankTeamBoss     = "TEAM_BOSS"
	rankNormalRanged = "NORMAL_RANGED"
)

// newbieNode is the node of newbie_node_1.
const newbieNode build.Node = 1

// Modifier is one modifier of an affix; the fields its kind uses are set.
type Modifier struct {
	Kind Kind
	// Stat and ValueBPS: STAT_RATIO (the ratio), ATTACK_INTERVAL_RATIO
	// (ValueBPS only), ON_HIT_STATUS (the debuff's stat and value).
	Stat     attr.StatID
	ValueBPS int64
	// EveryN, Coef, Radius, MaxTargets, Delay and Telegraph: the extra
	// hit of NTH_BASIC_EXTRA_HIT (Delay = warning_ms) and the area of
	// ON_DEATH_AREA (Delay = delay_ms).
	EveryN     int
	Coef       num.RatioFP
	Radius     num.Millimetres
	MaxTargets int
	Delay      num.Millis
	Telegraph  string
	// Effect, Duration and Stackable: ON_HIT_STATUS's effects row (the
	// status it lands carries the value) and its declared duration.
	Effect    string
	Duration  num.Millis
	Stackable bool
	// PerUnitBPS and CapBPS: SAME_AFFIX_AURA (with Stat and Radius).
	PerUnitBPS, CapBPS int64
}

// Affix is one variant affix.
type Affix struct {
	ID        string
	NameKey   string
	VisualTag string
	Mods      []Modifier
	Banned    []string
}

// Mod returns the affix's first modifier of kind k.
func (a *Affix) Mod(k Kind) (Modifier, bool) {
	if a == nil {
		return Modifier{}, false
	}
	for _, m := range a.Mods {
		if m.Kind == k {
			return m, true
		}
	}
	return Modifier{}, false
}

// Set is the affix table in ID order (the draw order).
type Set struct{ rows []*Affix }

// SetFrom parses the variant_affixes rows.
func SetFrom(rows []map[string]any) (*Set, error) {
	s := &Set{}
	for _, r := range rows {
		a, err := affixFrom(r)
		if err != nil {
			return nil, err
		}
		s.rows = append(s.rows, a)
	}
	slices.SortFunc(s.rows, func(a, b *Affix) int {
		switch {
		case a.ID < b.ID:
			return -1
		case a.ID > b.ID:
			return 1
		}
		return 0
	})
	return s, nil
}

func affixFrom(r map[string]any) (*Affix, error) {
	id, _ := r["affix_id"].(string)
	if id == "" {
		return nil, fmt.Errorf("%w: %s row without affix_id", ErrConfig, Table)
	}
	if n, _ := r[extraLootRolls].(int64); n != 0 {
		return nil, fmt.Errorf("%w: affix %s extra_loot_rolls %d: affixes add no loot rolls (10 §6)", ErrConfig, id, n)
	}
	a := &Affix{ID: id, Banned: strings(r["banned_targets"])}
	a.NameKey, _ = r["name_key"].(string)
	a.VisualTag, _ = r["visual_tag"].(string)
	mods, _ := r["modifiers"].([]any)
	for i, m := range mods {
		o, _ := m.(map[string]any)
		md, err := modifierFrom(o)
		if err != nil {
			return nil, fmt.Errorf("%w: affix %s modifier %d: %w", ErrConfig, id, i, err)
		}
		a.Mods = append(a.Mods, md)
	}
	if len(a.Mods) == 0 {
		return nil, fmt.Errorf("%w: affix %s has no modifier", ErrConfig, id)
	}
	return a, nil
}

func modifierFrom(o map[string]any) (Modifier, error) {
	k, _ := o["kind"].(string)
	m := Modifier{Kind: Kind(k)}
	st, _ := o["stat_id"].(string)
	m.Stat = attr.StatID(st)
	m.ValueBPS = i64(o["value_bps"])
	m.EveryN = int(i64(o["every_n"]))
	m.Coef = num.RatioFP(i64(o["coefficient_fp"]))
	m.MaxTargets = int(i64(o["max_targets"]))
	m.Telegraph, _ = o["telegraph_asset"].(string)
	m.Effect, _ = o["effect_id"].(string)
	m.Duration = num.Millis(i64(o["duration_ms"]))
	m.Stackable, _ = o["stackable"].(bool)
	m.PerUnitBPS, m.CapBPS = i64(o["per_unit_bps"]), i64(o["cap_bps"])
	if r, ok := o["radius_m"]; ok && r != nil {
		mm, ok := mapsrc.MM(r)
		if !ok {
			return m, fmt.Errorf("radius_m %v", r)
		}
		m.Radius = num.Millimetres(mm)
	}
	switch m.Kind {
	case NthBasicHit:
		m.Delay = num.Millis(i64(o["warning_ms"]))
	case OnDeathArea:
		m.Delay = num.Millis(i64(o["delay_ms"]))
	}
	return m, m.validate()
}

func (m Modifier) validate() error {
	switch m.Kind {
	case StatRatio:
		if _, ok := m.Stat.Index(); !ok {
			return fmt.Errorf("stat %q", m.Stat)
		}
	case AttackInterval:
		if m.ValueBPS <= -num.BPSScale {
			return fmt.Errorf("attack interval %d bps", m.ValueBPS)
		}
	case NthBasicHit, OnDeathArea:
		if (m.Kind == NthBasicHit && m.EveryN < 2) || m.Radius <= 0 || m.MaxTargets <= 0 || m.Delay <= 0 || m.Coef < 0 {
			return fmt.Errorf("%s needs every_n, radius, targets and a delay", m.Kind)
		}
	case OnHitStatus:
		if m.Effect == "" {
			return fmt.Errorf("%s needs effect_id", m.Kind)
		}
	case SameAffixAura:
		if _, ok := m.Stat.Index(); !ok || m.Radius <= 0 || m.PerUnitBPS < 0 || m.CapBPS < 0 {
			return fmt.Errorf("aura %+v", m)
		}
	default:
		return fmt.Errorf("unknown kind %q", m.Kind)
	}
	return nil
}

// All lists the affixes in ID order (shared, read only).
func (s *Set) All() []*Affix { return s.rows }

// Get finds an affix by ID.
func (s *Set) Get(id string) (*Affix, bool) {
	for _, a := range s.rows {
		if a.ID == id {
			return a, true
		}
	}
	return nil, false
}

// Subject is what the banned-target codes read of a monster about to draw.
type Subject struct {
	Rank string
	Node build.Node
	// ShieldPhase: a boss with a G03 shield phase; SoloBoss: a boss
	// without escorts; NearCaveExtraction: spawning near a cave
	// extraction point. None of them holds for an open-world rare (P2).
	ShieldPhase, SoloBoss, NearCaveExtraction bool
}

// banned reports whether code bans s.
func (s Subject) banned(code string) bool {
	switch code {
	case BanTeamBoss:
		return s.Rank == rankTeamBoss
	case BanShieldPhaseBoss:
		return s.ShieldPhase
	case BanNormalRanged:
		return s.Rank == rankNormalRanged
	case BanNewbieNode1:
		return s.Node == newbieNode
	case BanCaveExtraction:
		return s.NearCaveExtraction
	case BanSoloBoss:
		return s.SoloBoss
	}
	return true // an unknown code bans: never hand out an unchecked affix
}

// Legal appends to dst the affixes s may draw (no banned target of theirs
// matches s), in ID order, and returns it.
func (s *Set) Legal(sub Subject, dst []*Affix) []*Affix {
	for _, a := range s.rows {
		if !slices.ContainsFunc(a.Banned, sub.banned) {
			dst = append(dst, a)
		}
	}
	return dst
}

// Draw picks one affix of the legal pool uniformly (10 §6 gives no
// weights) from r, an RNG_GEN stream; false when the pool is empty.
func (s *Set) Draw(sub Subject, r *rng.Source, scratch []*Affix) (*Affix, []*Affix, bool) {
	scratch = s.Legal(sub, scratch[:0])
	if len(scratch) == 0 {
		return nil, scratch, false
	}
	return scratch[r.IntN(len(scratch))], scratch, true
}

func i64(v any) int64 {
	n, _ := v.(int64)
	return n
}

func strings(v any) []string {
	items, _ := v.([]any)
	out := make([]string, 0, len(items))
	for _, it := range items {
		if s, ok := it.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
