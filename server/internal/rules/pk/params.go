package pk

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Errors returned by pk.
var (
	ErrInvalidParams = errors.New("pk: invalid params")
	ErrInvalidInput  = errors.New("pk: invalid input")
)

// Scene is a PK and death scene of 02_requirements/12 §2 (scene_rules).
type Scene string

// SceneRule says whether a scene produces sin and which death risk applies.
type SceneRule struct {
	Scene       Scene
	Sin         bool // illegal attacks and kills produce sin
	RedNameRisk bool // red-name confiscation and soul drop apply on death
	CaveRisk    bool // the cave's soul-drop rule applies on death
}

// SinTier is one red-name tier (sin_rules.tiers; 12 §5).
type SinTier struct {
	Min      int64 // lowest sin value of the tier
	Status   string
	Penalty  num.BPS // spirit-stone confiscation share
	CapUnits int64   // confiscation cap in units of r of the character's realm
	SoulDrop num.BPS // qualified wild soul drop chance on death
}

// DecayRule is sin_rules.decay and hunt_task_reduction (12 §6).
type DecayRule struct {
	Interval   num.Millis // one decay step per interval (the caller ticks)
	Quiet      num.Millis // no illegal damage for this long
	Amount     int64
	DailyCap   int64 // per business day
	HuntAmount int64
	HuntDaily  int
}

// RealmRule maps a major realm to its order and economy multiplier.
type RealmRule struct {
	Realm    build.RealmID
	Order    int
	Radicand num.RealmRadicand
}

// CaveRule is one cave's entry and death rule (12 §2, §8; 10 §3.6).
type CaveRule struct {
	Cave     CaveID
	Tier     string        // HUANG, XUAN, DI, TIAN
	Realm    build.RealmID // realm of the cave's region
	MinGrade build.Grade   // minimum qualifying wild soul grade
	Drop     num.BPS       // soul drop and collateral forfeit chance
}

// Params are the pk parameters (sin_rules, scene_rules,
// risk_collateral_rules; the souls' category and slot names of 08 §16).
type Params struct {
	FormulaVersion string
	AttackPoints   int64
	AttackWindow   num.Millis // same victim not charged twice within it
	KillPoints     int64
	RealmGapStep   num.BPS // kill sin increase per major realm above the victim
	RealmGapCap    num.BPS
	Tiers          []SinTier // ascending Min, first is 0
	Decay          DecayRule
	Realms         []RealmRule
	Scenes         []SceneRule
	Caves          []CaveRule
	WildCategory   string // soul source_category of wild souls
	BuildSlot      string // equipped_slot of build slots
	NatalSlot      string // equipped_slot of the natal slot
}

// Validate checks the parameters.
func (p Params) Validate() error {
	switch {
	case p.FormulaVersion == "" || p.AttackPoints < 0 || p.KillPoints < 0 || p.AttackWindow < 0 || p.RealmGapStep < 0 || p.RealmGapCap < 0:
		return fmt.Errorf("%w: version or sin points", ErrInvalidParams)
	case len(p.Tiers) == 0 || p.Tiers[0].Min != 0:
		return fmt.Errorf("%w: tiers must start at 0", ErrInvalidParams)
	case p.Decay.Interval <= 0 || p.Decay.Amount < 0 || p.Decay.DailyCap < 0 || p.Decay.HuntAmount < 0 || p.Decay.HuntDaily < 0:
		return fmt.Errorf("%w: decay rule", ErrInvalidParams)
	case p.WildCategory == "" || p.BuildSlot == "":
		return fmt.Errorf("%w: wild category and build slot names required", ErrInvalidParams)
	}
	for i, t := range p.Tiers {
		if (i > 0 && t.Min <= p.Tiers[i-1].Min) || !t.Penalty.IsProbability() || !t.SoulDrop.IsProbability() || t.CapUnits < 0 {
			return fmt.Errorf("%w: tier %s", ErrInvalidParams, t.Status)
		}
	}
	for _, r := range p.Realms {
		if !r.Radicand.Valid() {
			return fmt.Errorf("%w: realm %s radicand", ErrInvalidParams, r.Realm)
		}
	}
	for _, c := range p.Caves {
		if !c.Drop.IsProbability() || c.MinGrade == "" {
			return fmt.Errorf("%w: cave %s", ErrInvalidParams, c.Cave)
		}
		if _, err := p.realm(c.Realm); err != nil {
			return fmt.Errorf("%w: cave %s: %w", ErrInvalidParams, c.Cave, err)
		}
	}
	return nil
}

func (p Params) realm(id build.RealmID) (RealmRule, error) {
	for _, r := range p.Realms {
		if r.Realm == id {
			return r, nil
		}
	}
	return RealmRule{}, fmt.Errorf("%w: unknown realm %q", ErrInvalidInput, id)
}

func (p Params) scene(s Scene) (SceneRule, error) {
	for _, r := range p.Scenes {
		if r.Scene == s {
			return r, nil
		}
	}
	return SceneRule{}, fmt.Errorf("%w: unknown scene %q", ErrInvalidInput, s)
}

func (p Params) cave(id CaveID) (CaveRule, error) {
	for _, c := range p.Caves {
		if c.Cave == id {
			return c, nil
		}
	}
	return CaveRule{}, fmt.Errorf("%w: unknown cave %q", ErrInvalidInput, id)
}
