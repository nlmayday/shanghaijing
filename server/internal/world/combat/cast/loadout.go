package cast

import (
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// DebugActive reports whether e's debug unlock counts now: the build
// allows debug unlocks, one is open, and e is on a GM session or in a
// test range (DEC-2026-106①).
func (m *Machine) DebugActive(w World, e *entity.Entity) bool {
	return m.cfg.DebugUnlock && e.Skills.Debug.Open() && (e.GMSession || w.TestRange())
}

// Unlocked reports whether e may use skill id: a skill of its class at or
// below its node (unlock_node, 04 §2.2), or covered by an active debug
// unlock.
func (m *Machine) Unlocked(w World, e *entity.Entity, id build.SkillID) bool {
	en, ok := m.book.Entry(id)
	if !ok || en.Contract.Owner != string(e.Skills.Class) {
		return false
	}
	if en.Contract.UnlockNode <= e.Skills.Node {
		return true
	}
	return m.DebugActive(w, e) && e.Skills.Debug.Unlocks(id)
}

// Manual is e's effective manual (a GM switch while the debug unlock
// counts).
func (m *Machine) Manual(e *entity.Entity) build.ManualID {
	if d := e.Skills.Debug; d.Open() && d.Manual != "" {
		return d.Manual
	}
	return e.Skills.Manual
}

// Bar is e's effective active bar.
func (m *Machine) Bar(e *entity.Entity) []build.SkillID {
	if d := e.Skills.Debug; d.Open() && d.HasBar {
		return d.Bar
	}
	return e.Skills.Bar
}

// Equip sets e's active bar. Every skill must be unlocked; the bar rules
// of 04 §2.2 (rules/skill.ValidateSlots: slots, current-manual and
// other-manual counts, finishers only with their manual) hold under a
// debug unlock too, with the slots and unlocks it grants. With a debug
// unlock open the bar is session state; otherwise it is the persistent
// bar.
func (m *Machine) Equip(w World, e *entity.Entity, bar []build.SkillID) pb.ErrorCode {
	node := e.Skills.Node
	debug := m.DebugActive(w, e)
	for _, id := range bar {
		if id == "" {
			continue // an empty slot (SkillLoadoutSet, P2-A09)
		}
		en, ok := m.book.Entry(id)
		switch {
		case !ok:
			return pb.ErrorCode_ERROR_CODE_SKILL_UNKNOWN
		case !m.Unlocked(w, e, id):
			return pb.ErrorCode_ERROR_CODE_SKILL_NOT_UNLOCKED
		}
		node = max(node, en.Contract.UnlockNode)
	}
	if debug && len(m.book.skill.SlotUnlockNodes) > 0 {
		node = max(node, m.book.skill.SlotUnlockNodes[len(m.book.skill.SlotUnlockNodes)-1])
	}
	lo := build.Loadout{Node: node, Class: e.Skills.Class, Manual: m.Manual(e), SkillBar: bar}
	if err := skill.ValidateSlots(m.book.skill, lo); err != nil {
		return pb.ErrorCode_ERROR_CODE_SKILL_LOADOUT_INVALID
	}
	if e.Skills.Debug.Open() {
		e.Skills.Debug.Bar, e.Skills.Debug.HasBar = slices.Clone(bar), true
	} else {
		e.Skills.Bar = slices.Clone(bar)
	}
	return 0
}

// OpenDebug opens (or widens) a debug unlock for e from GM session; the
// bar starts as the persistent one.
func (m *Machine) OpenDebug(e *entity.Entity, session string, all bool, ids []build.SkillID) {
	d := &e.Skills.Debug
	if d.Session != session {
		*d = entity.DebugUnlock{Session: session}
	}
	d.All = d.All || all
	for _, id := range ids {
		if !slices.Contains(d.Skills, id) {
			d.Skills = append(d.Skills, id)
		}
	}
}

// SwitchManual switches e's manual for the debug session (GM 切功法): the
// manual must be one of e's class; the current bar must still pass the bar
// rules under it, else the bar is cleared.
func (m *Machine) SwitchManual(w World, e *entity.Entity, session string, manual build.ManualID) pb.ErrorCode {
	if !m.DebugActive(w, e) || e.Skills.Debug.Session != session {
		return pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED
	}
	if !m.manualOfClass(e.Skills.Class, manual) {
		return pb.ErrorCode_ERROR_CODE_SKILL_LOADOUT_INVALID
	}
	bar := slices.Clone(m.Bar(e))
	e.Skills.Debug.Manual = manual
	if m.Equip(w, e, bar) != 0 {
		e.Skills.Debug.Bar, e.Skills.Debug.HasBar = nil, true
	}
	return 0
}

func (m *Machine) manualOfClass(c build.ClassID, manual build.ManualID) bool {
	mk, ok := m.book.kit.Manuals[manual]
	return ok && mk.Class == c
}

// CloseDebug closes e's debug unlock if session opened it (GM session
// ended) and reports whether it did; the persistent manual and bar apply
// again at once.
func (m *Machine) CloseDebug(e *entity.Entity, session string) bool {
	if !e.Skills.Debug.Open() || e.Skills.Debug.Session != session {
		return false
	}
	e.Skills.Debug = entity.DebugUnlock{}
	return true
}

// UnlockedSkills lists the class skills e may equip (not the basic
// attack), in skill table order.
func (m *Machine) UnlockedSkills(w World, e *entity.Entity) []build.SkillID {
	var out []build.SkillID
	for _, c := range m.book.skill.Skills {
		if c.Route != skill.RouteBasic && m.Unlocked(w, e, c.SkillID) {
			out = append(out, c.SkillID)
		}
	}
	return out
}

// Displays are e's SkillDisplay rows (read only; shared messages except
// the ones carrying e's damage range): basic attack, the bar in slot
// order, then the other unlocked skills.
func (m *Machine) Displays(w World, e *entity.Entity) []*pb.SkillDisplay {
	var out []*pb.SkillDisplay
	add := func(id build.SkillID) {
		if en, ok := m.book.Entry(id); ok {
			out = append(out, m.displayFor(e, en))
		}
	}
	add(e.Skills.Basic)
	bar := m.Bar(e)
	for _, id := range bar {
		add(id)
	}
	for _, id := range m.UnlockedSkills(w, e) {
		if !slices.Contains(bar, id) {
			add(id)
		}
	}
	return out
}
