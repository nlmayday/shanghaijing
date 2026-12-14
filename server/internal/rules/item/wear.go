package item

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// Wear refusals (P2-B07). Both are EQUIP_REQUIREMENT_UNMET to the player.
var (
	// ErrWearClass: a class weapon (allowed_classes) worn by another class
	// (07 §2: 武器按门派类型，其余通用).
	ErrWearClass = errors.New("item: weapon of another class")
	// ErrWearNode: the piece's growth node (ceil(item_level/5), 21 §1) is
	// above the wearer's realm node (15 §7 穿戴境界). The design names the
	// requirement but not its comparison; the piece node not above the
	// wearer's node is this task's reading (reported with P2-B07).
	ErrWearNode = errors.New("item: piece node above the wearer's")
)

// WearCheck checks a template at an item level against a wearer's class
// and realm node.
func WearCheck(p Params, template build.TemplateID, itemLevel int, class build.ClassID, node build.Node) error {
	t, err := p.template(template)
	if err != nil {
		return err
	}
	if len(t.Classes) > 0 && !slices.Contains(t.Classes, class) {
		return fmt.Errorf("%w: %s is for %v, not %s", ErrWearClass, template, t.Classes, class)
	}
	n, err := NodeOfLevel(p, itemLevel)
	if err != nil {
		return err
	}
	if n > node {
		return fmt.Errorf("%w: %s at level %d is node %d, wearer node %d", ErrWearNode, template, itemLevel, n, node)
	}
	return nil
}

// EquipSlots are the equip slots a template may be worn in, in the order
// an equip without a named slot tries them. Every slot row is one equip
// slot named by its slot ID (07 §2: eight slots, no second ring).
func EquipSlots(p Params, template build.TemplateID) ([]string, error) {
	t, err := p.template(template)
	if err != nil {
		return nil, err
	}
	if _, err := p.slot(t.Slot); err != nil {
		return nil, err
	}
	return []string{string(t.Slot)}, nil
}

// AllEquipSlots are every equip slot, in slot table order.
func AllEquipSlots(p Params) []string {
	out := make([]string, len(p.Slots))
	for i, s := range p.Slots {
		out[i] = string(s.Slot)
	}
	return out
}
