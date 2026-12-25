package combat

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Status dictionary errors.
var (
	ErrUnknownStatus    = errors.New("combat: status not registered in the status dictionary")
	ErrNothingToCleanse = errors.New("combat: no status a normal cleanse can remove")
	ErrNotConsumable    = errors.New("combat: status has no CONSUMED end rule")
)

// StatusCategory is status.category (06_data/04 §5.8; 02_requirements/05 §7.0.1).
type StatusCategory string

// The 13 categories of the formal status dictionary.
const (
	CategoryHardCC           StatusCategory = "HARD_CC"
	CategoryRoot             StatusCategory = "ROOT"
	CategoryKnockback        StatusCategory = "KNOCKBACK"
	CategoryBehaviorLimit    StatusCategory = "BEHAVIOR_LIMIT"
	CategorySlow             StatusCategory = "SLOW"
	CategoryAntiHeal         StatusCategory = "ANTI_HEAL"
	CategoryDOT              StatusCategory = "DOT"
	CategoryMark             StatusCategory = "MARK"
	CategoryShield           StatusCategory = "SHIELD"
	CategorySuperArmor       StatusCategory = "SUPER_ARMOR"
	CategoryBuffStat         StatusCategory = "BUFF_STAT"
	CategorySchoolResource   StatusCategory = "SCHOOL_RESOURCE"
	CategoryInstanceMechanic StatusCategory = "INSTANCE_MECHANIC"
	// CategoryStatDebuff is a lowered attribute on the holder (P2-A11,
	// ISS-302: W02's attack -10%). §7.0.1 has no stat debuff class
	// (BUFF_STAT only holds buffs, dispelled only by authorisation); the
	// controller ruled a 14th, cleansable one. Its STAT row is an attribute
	// source of the holder, like SLOW and ANTI_HEAL.
	CategoryStatDebuff StatusCategory = "STAT_DEBUFF"
)

// AllCategories lists the 13 categories of §7.0.1 in dictionary order,
// then STAT_DEBUFF (ISS-302).
func AllCategories() []StatusCategory {
	return []StatusCategory{
		CategoryHardCC, CategoryRoot, CategoryKnockback, CategoryBehaviorLimit,
		CategorySlow, CategoryAntiHeal, CategoryDOT, CategoryMark, CategoryShield,
		CategorySuperArmor, CategoryBuffStat, CategorySchoolResource, CategoryInstanceMechanic,
		CategoryStatDebuff,
	}
}

// StackRule is status.stack_rule: the "默认叠加" column of §7.0.1.
type StackRule string

// Stack rules.
const (
	StackDRGroup         StackRule = "DR_GROUP"                         // enters a DR group; the later expiry wins
	StackNone            StackRule = "NONE"                             // does not stack; the existing one stays
	StackHighest         StackRule = "HIGHEST"                          // same status keeps the highest value
	StackRefreshSource   StackRule = "REFRESH_SAME_SOURCE"              // same source refreshes; others need authorisation
	StackRefreshElseHigh StackRule = "SAME_SOURCE_REFRESH_ELSE_HIGHEST" // same source refreshes, other sources keep the highest
	StackLayers          StackRule = "LAYERS"                           // per source: adds layers up to MaxStacks and refreshes
	StackScript          StackRule = "SCRIPT"                           // mechanic script: the incoming one replaces
)

// DispelLevel is status.dispel_level.
type DispelLevel string

// Dispel levels.
const (
	DispelNone          DispelLevel = "NONE"
	DispelNormalCleanse DispelLevel = "NORMAL_CLEANSE"
	DispelBuffOnly      DispelLevel = "BUFF_DISPEL_ONLY"
)

// EndRule is one status.end_rules entry.
type EndRule string

// End rules (06_data/04 §5.8). Death and map change are separate
// (StatusDef.KeepOnDeath, KeepOnMapChange).
const (
	EndExpire           EndRule = "EXPIRE"
	EndCleanse          EndRule = "CLEANSE"
	EndDispel           EndRule = "DISPEL"
	EndConsumed         EndRule = "CONSUMED"
	EndDepleted         EndRule = "DEPLETED"
	EndSourceLost       EndRule = "SOURCE_LOST"
	EndLeaveArea        EndRule = "LEAVE_AREA"
	EndDisplacementDone EndRule = "DISPLACEMENT_DONE"
	EndWallHit          EndRule = "WALL_HIT"
	EndOutOfCombat      EndRule = "OUT_OF_COMBAT"
	EndMechanicEnd      EndRule = "MECHANIC_END"
)

// StatusDef is one status dictionary row.
type StatusDef struct {
	ID                string
	Category          StatusCategory
	Stack             StackRule
	Dispel            DispelLevel
	EndRules          []EndRule
	KeepOnDeath       bool // default REMOVE (DEC-2026-072)
	KeepOnMapChange   bool
	DRGroup           string // §7.1 group; required for DR_GROUP statuses
	InterruptPower    int    // §7.0 interrupt power of the status when it lands
	SuperArmorImmune  bool   // §7.1 super armor blocks it
	MaxStacks         int    // LAYERS only
	KnockbackDistance num.Millimetres
	KnockbackWindow   num.Millis // same-target window (KNOCKBACK only)
	InterruptsChannel bool       // breaks a channel with the cooldown, as hard control (ISS-274④; default false)
}

func validStack(s StackRule) bool {
	switch s {
	case StackDRGroup, StackNone, StackHighest, StackRefreshSource, StackRefreshElseHigh, StackLayers, StackScript:
		return true
	}
	return false
}

func validDispel(d DispelLevel) bool {
	return d == DispelNone || d == DispelNormalCleanse || d == DispelBuffOnly
}

func (d StatusDef) validate() error {
	switch {
	case d.ID == "":
		return fmt.Errorf("%w: status without ID", ErrInvalidParams)
	case !slices.Contains(AllCategories(), d.Category):
		return fmt.Errorf("%w: status %s: category %q", ErrInvalidParams, d.ID, d.Category)
	case !validStack(d.Stack) || !validDispel(d.Dispel):
		return fmt.Errorf("%w: status %s: stack %q or dispel %q", ErrInvalidParams, d.ID, d.Stack, d.Dispel)
	case d.Stack == StackDRGroup && d.DRGroup == "":
		return fmt.Errorf("%w: status %s: DR group required", ErrInvalidParams, d.ID)
	case d.Stack == StackLayers && d.MaxStacks < 1:
		return fmt.Errorf("%w: status %s: max stacks required", ErrInvalidParams, d.ID)
	case d.Category == CategoryKnockback && (d.KnockbackDistance <= 0 || d.KnockbackWindow <= 0):
		return fmt.Errorf("%w: status %s: knockback distance and window required", ErrInvalidParams, d.ID)
	case d.InterruptPower < 0:
		return fmt.Errorf("%w: status %s: negative interrupt power", ErrInvalidParams, d.ID)
	}
	return nil
}

// status looks up a dictionary row.
func (c ControlParams) status(id string) (StatusDef, error) {
	for _, d := range c.Statuses {
		if d.ID == id {
			return d, nil
		}
	}
	return StatusDef{}, fmt.Errorf("%w: %q", ErrUnknownStatus, id)
}

// ActiveStatus is one status instance on an entity (architecture §6). Expiry
// is an absolute time.
type ActiveStatus struct {
	StatusID string
	// Effect is the applying effect's ID (architecture §6 效果编号). For a
	// BUFF_STAT status it is the buff's name: §7.0.1 "同名同源刷新，同名异源
	// 取最高" compares instances of the same effect only, so two different
	// buffs (金身减伤, 不动壁格挡) coexist under the one dictionary row.
	Effect         string
	Source         string // source entity and skill or item
	Value          int64  // magnitude compared by HIGHEST rules (slow %, shield, buff)
	Stacks         int    // layers for LAYERS statuses
	ExpiresAt      num.Millis
	CreatedEvent   uint64 // creation event ID; cleanse tie-break
	MultiSource    bool   // the applying skill authorises coexisting sources (§7.0.1)
	MechanicLocked bool   // a hard mechanic forbids cleansing it
}

// StackStatus adds an incoming status to the current list following its
// stack rule (§7.0.1). The input list is not modified.
func StackStatus(p Params, cur []ActiveStatus, in ActiveStatus) ([]ActiveStatus, error) {
	def, err := p.Control.status(in.StatusID)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(cur)
	idx := matchStatus(out, in, def.Stack == StackLayers, def.Category == CategoryBuffStat)
	if idx < 0 {
		if def.Stack == StackLayers {
			in.Stacks = min(max(in.Stacks, 1), def.MaxStacks)
		}
		return append(out, in), nil
	}
	old := out[idx]
	sameSource := old.Source == in.Source
	switch def.Stack {
	case StackDRGroup:
		if in.ExpiresAt > old.ExpiresAt {
			out[idx] = in
		}
	case StackNone:
	case StackHighest:
		if in.Value > old.Value || (in.Value == old.Value && in.ExpiresAt > old.ExpiresAt) {
			out[idx] = in
		}
	case StackRefreshSource:
		switch {
		case sameSource:
			out[idx] = in
		case in.MultiSource:
			out = append(out, in)
		}
	case StackRefreshElseHigh:
		if sameSource || in.Value > old.Value {
			out[idx] = in
		}
	case StackLayers:
		in.Stacks = min(old.Stacks+max(in.Stacks, 1), def.MaxStacks)
		out[idx] = in
	case StackScript:
		out[idx] = in
	}
	return out, nil
}

// matchStatus finds the instance an incoming status stacks onto: the one from
// the same source, else the first of the same status. LAYERS keeps one group
// per source (DEC-2026-084), so only a same-source instance matches there.
// BUFF_STAT compares instances of the same effect only (§7.0.1 同名).
func matchStatus(cur []ActiveStatus, in ActiveStatus, perSource, perEffect bool) int {
	idx := -1
	for i, s := range cur {
		switch {
		case s.StatusID != in.StatusID || (perEffect && s.Effect != in.Effect):
		case s.Source == in.Source:
			return i
		case idx < 0 && !perSource:
			idx = i
		}
	}
	return idx
}

// EndEvent is something that can end statuses.
type EndEvent struct {
	Rule   EndRule
	Source string     // SOURCE_LOST: the lost source
	At     num.Millis // EXPIRE: the current time
}

// EndStatuses removes every status whose end rules include the event: for
// EXPIRE those with ExpiresAt ≤ At, for SOURCE_LOST those from Source.
func EndStatuses(p Params, cur []ActiveStatus, ev EndEvent) ([]ActiveStatus, error) {
	out := make([]ActiveStatus, 0, len(cur))
	for _, s := range cur {
		def, err := p.Control.status(s.StatusID)
		if err != nil {
			return nil, err
		}
		ends := slices.Contains(def.EndRules, ev.Rule)
		switch ev.Rule {
		case EndExpire:
			ends = ends && Expired(s.ExpiresAt, ev.At)
		case EndSourceLost:
			ends = ends && s.Source == ev.Source
		}
		if !ends {
			out = append(out, s)
		}
	}
	return out, nil
}

func (p Params) clearUnless(cur []ActiveStatus, keep func(StatusDef) bool) ([]ActiveStatus, error) {
	out := make([]ActiveStatus, 0, len(cur))
	for _, s := range cur {
		def, err := p.Control.status(s.StatusID)
		if err != nil {
			return nil, err
		}
		if keep(def) {
			out = append(out, s)
		}
	}
	return out, nil
}

// ClearOnDeath drops statuses removed on death.
func ClearOnDeath(p Params, cur []ActiveStatus) ([]ActiveStatus, error) {
	return p.clearUnless(cur, func(d StatusDef) bool { return d.KeepOnDeath })
}

// ClearOnMapChange drops statuses removed on a map change.
func ClearOnMapChange(p Params, cur []ActiveStatus) ([]ActiveStatus, error) {
	return p.clearUnless(cur, func(d StatusDef) bool { return d.KeepOnMapChange })
}

// Cleanse is the normal cleanse of §7.0.1: it removes one status, chosen by
// filtering mechanic-forbidden ones, then the longest remaining duration
// (latest expiry), then the smallest creation event ID. The client cannot
// pick a different target.
func Cleanse(p Params, cur []ActiveStatus) ([]ActiveStatus, ActiveStatus, error) {
	best := -1
	for i, s := range cur {
		def, err := p.Control.status(s.StatusID)
		if err != nil {
			return nil, ActiveStatus{}, err
		}
		if def.Dispel != DispelNormalCleanse || s.MechanicLocked {
			continue
		}
		if best < 0 || s.ExpiresAt > cur[best].ExpiresAt ||
			(s.ExpiresAt == cur[best].ExpiresAt && s.CreatedEvent < cur[best].CreatedEvent) {
			best = i
		}
	}
	if best < 0 {
		return cur, ActiveStatus{}, ErrNothingToCleanse
	}
	out := make([]ActiveStatus, 0, len(cur)-1)
	out = append(out, cur[:best]...)
	out = append(out, cur[best+1:]...)
	return out, cur[best], nil
}

// LookupStatus returns the dictionary row of a status (§7.0.1); callers read
// its category, stack rule and max stacks from here instead of keeping their
// own copy.
func LookupStatus(p Params, id string) (StatusDef, error) {
	return p.Control.status(id)
}

// ConsumeStatus removes the instance of statusID applied by source, whole
// (a skill consuming a resource or every 毒蚀 layer, 02_requirements/04
// §5.3, §7.3). Other sources' instances stay (DEC-2026-084). ok is false
// when that source has no instance; the list is then returned unchanged.
// Only statuses whose dictionary row ends by CONSUMED can be consumed
// (§7.0.1, DEC-2026-086); others return ErrNotConsumable. The input list is
// not modified.
func ConsumeStatus(p Params, cur []ActiveStatus, statusID, source string) (out []ActiveStatus, gone ActiveStatus, ok bool, err error) {
	def, err := p.Control.status(statusID)
	if err != nil {
		return nil, ActiveStatus{}, false, err
	}
	if !slices.Contains(def.EndRules, EndConsumed) {
		return nil, ActiveStatus{}, false, fmt.Errorf("%w: %s", ErrNotConsumable, statusID)
	}
	i := slices.IndexFunc(cur, func(s ActiveStatus) bool { return s.StatusID == statusID && s.Source == source })
	if i < 0 {
		return cur, ActiveStatus{}, false, nil
	}
	out = make([]ActiveStatus, 0, len(cur)-1)
	out = append(out, cur[:i]...)
	out = append(out, cur[i+1:]...)
	return out, cur[i], true, nil
}
