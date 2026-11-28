package pk

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Risk rule kinds: exactly one applies to a death (12 §7 step 5).
const (
	RiskNone    = "NONE"
	RiskRedName = "RED_NAME"
	RiskCave    = "CAVE"
)

// RiskInput is the frozen death situation the rule is chosen from.
type RiskInput struct {
	Scene Scene
	Cave  CaveID // CAVE scenes
	Sin   int64
}

// RiskRule is the single death-risk rule of a death.
type RiskRule struct {
	Kind     string
	Cave     CaveID
	SoulDrop num.BPS // qualified wild soul drop (and collateral forfeit in caves)
	Penalty  num.BPS // red-name spirit-stone confiscation share
	CapUnits int64   // red-name confiscation cap in r units
	Status   string  // red-name tier
}

// SelectRisk chooses the one risk rule of a death (12 §2, §7): in a cave
// only the cave's rule, never stacked with red-name penalties; in the field
// the red-name tier; elsewhere none.
func SelectRisk(p Params, in RiskInput) (RiskRule, error) {
	sc, err := p.scene(in.Scene)
	if err != nil {
		return RiskRule{}, err
	}
	switch {
	case sc.CaveRisk:
		c, err := p.cave(in.Cave)
		if err != nil {
			return RiskRule{}, err
		}
		return RiskRule{Kind: RiskCave, Cave: c.Cave, SoulDrop: c.Drop}, nil
	case sc.RedNameRisk:
		t := TierOf(p, in.Sin)
		return RiskRule{Kind: RiskRedName, SoulDrop: t.SoulDrop, Penalty: t.Penalty, CapUnits: t.CapUnits, Status: t.Status}, nil
	}
	return RiskRule{Kind: RiskNone}, nil
}

// SoulSlot is an owned soul. Its source category is the instance's own
// SourceCategory (DEC-2026-052); Category is only the fallback when that is
// empty (instances created before the field existed).
type SoulSlot struct {
	Instance build.SoulInstance
	Category string
}

// QualifiedDropCandidates returns the drop pool of 08 §16: the equipped,
// unbound, wild soul enabled as the second active ability (a build-slot
// soul with ActiveEnabled). Natal, bound, third-slot and bag souls never
// enter it. More than one candidate breaks the slot rules and is an error.
func QualifiedDropCandidates(p Params, souls []SoulSlot) ([]SoulSlot, error) {
	var out []SoulSlot
	active := 0
	for _, s := range souls {
		if s.Instance.EquippedSlot != p.BuildSlot || !s.Instance.ActiveEnabled {
			continue
		}
		active++
		cat := string(s.Instance.SourceCategory)
		if cat == "" {
			cat = s.Category // legacy wrapper or parameter mapping
		}
		if cat == p.WildCategory && !s.Instance.Binding {
			out = append(out, s)
		}
	}
	if active > 1 {
		return nil, fmt.Errorf("%w: %d build-slot souls enabled, at most 1 (08 §4)", ErrInvalidInput, active)
	}
	return out, nil
}

// CollateralForfeit judges a collateral death once (12 §8): one draw on the
// given stream; true forfeits the whole collateral.
func CollateralForfeit(p Params, cave CaveID, s rng.Stream) (bool, error) {
	c, err := p.cave(cave)
	if err != nil {
		return false, err
	}
	return s.Chance(uint64(c.Drop), num.BPSScale), nil
}

// QuoteCollateral prices one collateral share for a cave (12 §8): the
// system minimum valuation of a wild soul of the cave's minimum qualifying
// grade in the cave region's realm, read through the injected valuer. A
// missing valuation denies the entry.
func QuoteCollateral(p Params, cave CaveID, v QualifyingSoulValuer) (CollateralQuote, error) {
	c, err := p.cave(cave)
	if err != nil {
		return CollateralQuote{}, err
	}
	amount, err := v.MinQualifyingSoulValuation(c.MinGrade, c.Realm)
	if err != nil {
		return CollateralQuote{}, fmt.Errorf("pk: valuation of %s %s: %w", c.MinGrade, c.Realm, err)
	}
	if amount <= 0 {
		return CollateralQuote{}, fmt.Errorf("%w: no valuation for %s %s", ErrInvalidInput, c.MinGrade, c.Realm)
	}
	return CollateralQuote{FormulaVersion: p.FormulaVersion, Cave: c.Cave, Grade: c.MinGrade, Realm: c.Realm, Amount: amount}, nil
}
