package skill

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// ViolationKind is which bar rule a refused bar broke (P2-A09b; 04 §2.2,
// §2.4). Callers map it to their own codes; nothing here knows the
// protocol.
type ViolationKind uint8

// Bar rule violations.
const (
	_ ViolationKind = iota
	// ViolationSlotLocked: more skills or slots than the class has, or a
	// skill in a slot not yet unlocked at the node.
	ViolationSlotLocked
	// ViolationManualNotOfClass: the loadout's manual is not one of the
	// class (a manual switch matter; a bar never chooses its manual).
	ViolationManualNotOfClass
	// ViolationUnknownSkill: the skill is not in the skill table.
	ViolationUnknownSkill
	// ViolationOtherClass: the skill belongs to another class or owner.
	ViolationOtherClass
	// ViolationBasicAttack: the basic attack has its own slot.
	ViolationBasicAttack
	// ViolationSkillLocked: the skill unlocks at a later node.
	ViolationSkillLocked
	// ViolationDuplicate: the skill is on the bar twice.
	ViolationDuplicate
	// ViolationFinisherWrongManual: a finisher of a manual not current.
	ViolationFinisherWrongManual
	// ViolationCurrentManualLimit: more current-manual skills than allowed.
	ViolationCurrentManualLimit
	// ViolationOtherManualLimit: more other-manual shallow skills than
	// allowed.
	ViolationOtherManualLimit
)

// Violation is the first bar rule a bar breaks, in slot order. Skill is the
// offending skill (empty for slot and manual violations); Node is the
// unlock node of the locked slot or skill (0 when there is none, e.g. a
// slot past the class's last). It wraps ErrInvalidBar.
type Violation struct {
	Kind   ViolationKind
	Skill  build.SkillID
	Node   build.Node
	detail string
}

func (v *Violation) Error() string { return fmt.Sprintf("%v: %s", ErrInvalidBar, v.detail) }

// Unwrap makes errors.Is(err, ErrInvalidBar) hold.
func (v *Violation) Unwrap() error { return ErrInvalidBar }

func violation(k ViolationKind, id build.SkillID, node build.Node, format string, args ...any) *Violation {
	return &Violation{Kind: k, Skill: id, Node: node, detail: fmt.Sprintf(format, args...)}
}

// slotNode is the unlock node of slot i (0-based); 0 past the class's last.
func slotNode(p Params, i int) build.Node {
	if i < 0 || i >= len(p.SlotUnlockNodes) {
		return 0
	}
	return p.SlotUnlockNodes[i]
}
