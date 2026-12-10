package lootplan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidPlan, fmt.Sprintf(format, args...))
}

// Validate checks the plan's structure: required fields, owner shapes, the
// draw sequence table, each drop's instance shape and the links between
// drops and audit rows. It does not check configuration (template exists,
// grade allowed for the source): the kernel does that against the config
// snapshot inside the settlement transaction (P2-B06).
func (p Plan) Validate() error {
	if err := p.validateHeader(); err != nil {
		return err
	}
	if err := p.Attribution.validate(); err != nil {
		return err
	}
	if err := validateGrants(p.Grants); err != nil {
		return err
	}
	drops, err := p.validateDrops()
	if err != nil {
		return err
	}
	return validateRolls(p.Rolls, drops)
}

func (p Plan) validateHeader() error {
	s := p.Source
	switch {
	case p.DeathEvent == 0 || uint64(p.DeathEvent) > 1<<63-1:
		return invalid("death event %d", p.DeathEvent)
	case p.KilledAtUnixMs <= 0:
		return invalid("kill time %d", p.KilledAtUnixMs)
	case s.MapID == "" || s.MapInstance == "" || s.MonsterTemplateID == "" || s.Tier == "":
		return invalid("source %+v", s)
	case s.Node < 1:
		return invalid("node %d", s.Node)
	case p.SeedVersion == "" || p.ConfigHash == "" || p.FormulaVersion == "":
		return invalid("seed version %q, config hash %q, formula version %q", p.SeedVersion, p.ConfigHash, p.FormulaVersion)
	}
	return nil
}

func (o Owner) validate() error {
	ok := false
	switch o.Kind {
	case OwnerNone:
		ok = o.CharacterID == 0 && o.PartyID == 0
	case OwnerCharacter:
		ok = o.CharacterID > 0 && o.PartyID == 0
	case OwnerParty:
		ok = o.PartyID > 0 && o.CharacterID == 0
	}
	if !ok {
		return invalid("owner %+v", o)
	}
	return nil
}

func (a Attribution) validate() error {
	if a.Rule != RuleFirstHit && a.Rule != RuleContribution {
		return invalid("attribution rule %q", a.Rule)
	}
	return a.Owner.validate()
}

func validateGrants(gs []Grant) error {
	seen := make(map[int64]bool, len(gs))
	for _, g := range gs {
		switch {
		case g.CharacterID <= 0 || seen[g.CharacterID]:
			return invalid("grant recipient %d", g.CharacterID)
		case g.SpiritStone < 0 || g.Cultivation < 0:
			return invalid("grant %+v", g)
		case g.SpiritStone > 0 && g.CurrencyID == "":
			return invalid("grant %d without currency", g.CharacterID)
		}
		seen[g.CharacterID] = true
	}
	return nil
}

// validateDrops returns the drop IDs of the plan.
func (p Plan) validateDrops() (map[int64]bool, error) {
	drops := make(map[int64]bool, len(p.Drops))
	items := make(map[int64]bool, len(p.Drops))
	seqs := make(map[uint64]bool, len(p.Drops))
	for _, d := range p.Drops {
		if err := p.validateDrop(d); err != nil {
			return nil, err
		}
		if drops[d.DropID] || items[d.Item.ID] || seqs[d.DrawSeq] {
			return nil, invalid("drop %d item %d seq %d repeated", d.DropID, d.Item.ID, d.DrawSeq)
		}
		drops[d.DropID], items[d.Item.ID], seqs[d.DrawSeq] = true, true, true
	}
	return drops, nil
}

func (p Plan) validateDrop(d Drop) error {
	if d.Kind == RollSoul {
		return fmt.Errorf("%w: drop %d", ErrSoulReserved, d.DropID)
	}
	if k, ok := KindOfSeq(d.DrawSeq); !ok || k != d.Kind || (k != RollEquipment && k != RollMaterial) {
		return invalid("drop %d kind %q at seq %d", d.DropID, d.Kind, d.DrawSeq)
	}
	if err := d.Owner.validate(); err != nil {
		return err
	}
	switch {
	case d.DropID <= 0 || d.Item.ID <= 0 || d.Item.TemplateID == "" || d.Item.Amount <= 0:
		return invalid("drop %d item %d template %q amount %d", d.DropID, d.Item.ID, d.Item.TemplateID, d.Item.Amount)
	case d.Item.RootEventID != p.DeathEvent.RootEvent() || d.Item.Source.EventID != p.DeathEvent.String():
		return invalid("drop %d root %q source event %q", d.DropID, d.Item.RootEventID, d.Item.Source.EventID)
	case d.Item.Source.Class == "":
		return invalid("drop %d without source class", d.DropID)
	case d.Item.Place != instance.AtRef(instance.LocGround, d.DropID, 0):
		return invalid("drop %d place %+v", d.DropID, d.Item.Place)
	case d.VendorLiability < 0:
		return invalid("drop %d vendor liability %d", d.DropID, d.VendorLiability)
	}
	if err := d.validateShape(); err != nil {
		return err
	}
	return p.validateTimes(d)
}

func (d Drop) validateShape() error {
	equip := d.Kind == RollEquipment
	if equip != (d.Item.Kind == instance.KindEquipment) || equip != (d.Equipment != nil) {
		return invalid("drop %d kind %q item kind %q generation input %v", d.DropID, d.Kind, d.Item.Kind, d.Equipment != nil)
	}
	if equip && d.Item.Amount != 1 {
		return invalid("equipment drop %d amount %d", d.DropID, d.Item.Amount)
	}
	return nil
}

func (p Plan) validateTimes(d Drop) error {
	switch {
	case d.ExpiresAtUnixMs <= p.KilledAtUnixMs:
		return invalid("drop %d expires %d at or before the kill %d", d.DropID, d.ExpiresAtUnixMs, p.KilledAtUnixMs)
	case d.ProtectedUntilUnixMs < 0 || d.ProtectedUntilUnixMs > d.ExpiresAtUnixMs:
		return invalid("drop %d protected until %d", d.DropID, d.ProtectedUntilUnixMs)
	case d.ProtectedUntilUnixMs > 0 && d.Owner.Kind == OwnerNone:
		return invalid("drop %d protected without an owner", d.DropID)
	}
	return nil
}

func validateRolls(rs []RollAudit, drops map[int64]bool) error {
	seen := make(map[uint64]bool, len(rs))
	for _, r := range rs {
		k, ok := KindOfSeq(r.DrawSeq)
		switch {
		case !ok || k != r.Kind || k == RollEssence:
			return invalid("roll kind %q at seq %d", r.Kind, r.DrawSeq)
		case seen[r.DrawSeq]:
			return invalid("roll seq %d repeated", r.DrawSeq)
		case r.DropID != 0 && !drops[r.DropID]:
			return invalid("roll seq %d names drop %d not in the plan", r.DrawSeq, r.DropID)
		}
		seen[r.DrawSeq] = true
	}
	return nil
}

// Hash is the plan's hash (kill_settlements.plan_hash): SHA-256 hex of the
// JSON encoding with PlanHash cleared. encoding/json writes struct fields
// in declaration order, so equal plans hash equally.
func (p Plan) Hash() (string, error) {
	p.PlanHash = ""
	b, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("lootplan: hash death %s: %w", p.DeathEvent, err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
