package entity

import (
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Loadout is what a player can cast (P1-A09): class, manual, realm node,
// basic attack and active bar. Class, Manual, Node and Bar are the
// persistent inputs; Debug is session state and never saved.
type Loadout struct {
	Class  build.ClassID
	Manual build.ManualID
	Node   build.Node
	Basic  build.SkillID
	Bar    []build.SkillID
	Debug  DebugUnlock
	// Switch is the manual switch record (first trial, the realm whose
	// free switch is used, the absolute end of the cooldown) and
	// LoadoutVersion the version of the committed loadout Manual, Bar and
	// Switch were read from (P2-A09); LoadoutSaved is false while the
	// character has none (its bar is filled on entering).
	Switch         realm.SwitchState
	LoadoutVersion uint64
	LoadoutSaved   bool
	// Gear is the worn equipment the attribute providers were built from
	// (P2-B07): read from the database on entering the world and after a
	// committed equip change, carried along on map changes like the rest
	// of the loadout. Loaded is false until the first read arrived.
	Gear       port.Gear
	GearLoaded bool
	// Progress is the realm node and cultivation read from the database
	// (P2-B09) on entering the world and after a committed cultivation
	// entry or breakthrough; Node follows Progress.Node once it is loaded.
	Progress       port.Progress
	ProgressLoaded bool
	// NextUnlocks are the next node's realm_nodes.unlock_ids of this
	// class (CultivationState.next_unlock_ids), set with the node.
	NextUnlocks []string
	// Quests is the quest log read from the database (P2-B13) on entering
	// the world and after a committed change an objective waited for;
	// QuestsLoaded is false until the first read arrived.
	Quests       port.QuestLog
	QuestsLoaded bool
	// Tutorial is the active tutorial read from the database (P2-B15) on
	// entering the world and after each committed change; TutorialLoaded
	// is false until the first read arrived. TutorialHits are the monster
	// entities this player hit with a non-basic skill during a skill-kill
	// step and TutorialAt is set once an ENTER_RADIUS step's circle was
	// reported; both reset when the step changes and are never saved.
	Tutorial       port.TutorialState
	TutorialLoaded bool
	TutorialHits   []uint64
	TutorialAt     bool
	// Regions are the discovered regions (world/maps region_id, sorted,
	// deduplicated; ISS-321): read from the database before a join with
	// the joined map's region added, and the destination's region added on
	// every map change, outside the loop. WorldSnapshot carries them. The
	// slice is replaced, never edited in place. Maps are the maps entered
	// the regions come from (same rules).
	Regions []string
	Maps    []string
	// Waystones are the waystones the character activated (landmark_id,
	// sorted; P2-S07h): read from the database before a join, a committed
	// activation added on the loop, carried across map changes. The slice
	// is replaced, never edited in place.
	Waystones []string
	// AttrDetail is the character window's AttributeDetailView
	// subscription (AttributeDetailRequest, P2-S07c, UI-CHAR-002): memory
	// only, it travels with the loadout on a map change (the proto's 换图后
	// 服务端自动恢复订阅) and is never saved, so entering the world again
	// after a disconnect starts unsubscribed (the client subscribes again).
	AttrDetail bool
}

// DebugUnlock is a GM debug unlock (DEC-2026-106①): it lives only as long
// as the GM session that opened it, is never persisted, and only counts on
// a GM session or in a test range instance. Manual and Bar override the
// persistent ones while it is open (GM 切功法、装配).
type DebugUnlock struct {
	Session string // GM session that opened it; empty = closed
	All     bool
	Skills  []build.SkillID
	Manual  build.ManualID
	Bar     []build.SkillID
	HasBar  bool
}

// Open reports whether a debug unlock is open.
func (d DebugUnlock) Open() bool { return d.Session != "" }

// Unlocks reports whether the open debug unlock covers id.
func (d DebugUnlock) Unlocks(id build.SkillID) bool {
	return d.Open() && (d.All || slices.Contains(d.Skills, id))
}

// Persistent is the loadout without its session state: what a save keeps.
func (l Loadout) Persistent() Loadout {
	l.Debug = DebugUnlock{}
	l.AttrDetail = false
	l.Bar = slices.Clone(l.Bar)
	return l
}

// Casting is the entity's cast in progress (P1-A09); Active is false when
// there is none. One active skill at a time per entity.
type Casting struct {
	Active bool
	Basic  bool
	Skill  build.SkillID
	Seq    uint32 // the caster's SkillSubmit.cast_seq
	Root   uint64 // root event ID of this cast
	State  skill.CastState
	// Contract is the cast's skill contract, fixed at the start.
	Contract skill.Contract
	Target   ID
	Point    geom.Pt // ground point
	Facing   uint32  // millidegrees
	// Interruptible is the contract's interruptible flag for this cast.
	Interruptible bool
	// Heavy is the skill's HeavyCast (CastStarted.heavy).
	Heavy bool
	// Anim is the skill's sprite action (CastStarted.anim), empty for the
	// client's default attack.
	Anim string
	// TestMarked: the cast relies on a debug unlock or runs in a test
	// range; its records carry the test mark (DEC-2026-106①).
	TestMarked bool
	// Warning is the warning shape fixed at the start; the commit judges
	// hits with exactly this shape (P1-A10). Shared, read only.
	Warning *pb.WarningShape
	// Marker is a ring drawn around a monster caster whose skill has no hit
	// shape (NONE) but a windup: shown in CastStarted.warning, never judged
	// (nil with a Warning, and for every player and soul skill).
	Marker *pb.WarningShape
	// Watched are the targets inside the warning at the start (the first
	// NWatched of the fixed buffer, filled without allocating on the loop,
	// P2-S07e; targets past MaxWatched are not watched); Hits the targets
	// hit at the commit point, in selection order (P1-A10).
	Watched  [MaxWatched]ID
	NWatched int
	Hits     []ID
	// Landing is where a displacement skill (movement_rule DASH,
	// DASH_TO_TARGET) was predicted at the start to land; Warning is drawn
	// there (DEC-2026-140②). Judged is the shape the commit judged with
	// when the caster landed elsewhere (nil: exactly Warning).
	Dash    bool
	Landing geom.Pt
	Judged  *pb.WarningShape
	// DashStop is the enemy that stopped the dash at the commit (0: none,
	// or the terrain stopped it): a directional single-target dash hits it
	// (DEC-2026-143).
	DashStop ID
	// Stage2 is the second stage of a two-stage skill (P2-F04): its window
	// closed and its cooldown started at the submission; at the commit the
	// caster returns to Return when it may (cast.Machine).
	Stage2 bool
	Return geom.Pt
}

// MaxWatched is the most targets a cast watches for a dodge (the targets
// inside its warning at the start; P1-A10, P2-S07e). An engine capacity,
// not a game value: a crowd larger than this leaves the rest unwatched.
const MaxWatched = 32

// Watch adds target id to the watched targets; false when the buffer is
// full.
func (c *Casting) Watch(id ID) bool {
	if c.NWatched >= MaxWatched {
		return false
	}
	c.Watched[c.NWatched] = id
	c.NWatched++
	return true
}

// WatchedIDs are the watched targets (a view of the buffer: valid until
// the cast changes).
func (c *Casting) WatchedIDs() []ID { return c.Watched[:c.NWatched] }

// CommitAt is the absolute commit time of the cast.
func (c *Casting) CommitAt() num.Millis { return c.State.StartedAt + c.Contract.CommitAt }

// EndAt is the absolute end of the cast's recovery.
func (c *Casting) EndAt() num.Millis { return c.CommitAt() + c.Contract.Recovery }

// MoveLock reasons as bits (MoveLockReason in world.proto).
const (
	LockCasting uint8 = 1 << iota
	LockNotAlive
	LockHardControl
)

// MoveLocks is the set of reasons the entity cannot move (DEC-2026-120①).
func (e *Entity) MoveLocks() uint8 {
	var l uint8
	if !e.Alive {
		l |= LockNotAlive
	}
	if e.Action == ActionCasting {
		l |= LockCasting
	}
	if e.Action == ActionLocked || e.Combat.CC.Hard || e.Combat.CC.Root {
		l |= LockHardControl
	}
	return l
}

// CooldownOf returns the running cooldown of skill id.
func (c *Combat) CooldownOf(id string) (Cooldown, bool) {
	for _, x := range c.Cooldowns {
		if x.Skill == id {
			return x, true
		}
	}
	return Cooldown{}, false
}

// SetCooldown records cd, replacing the skill's previous one.
func (c *Combat) SetCooldown(cd Cooldown) {
	for i := range c.Cooldowns {
		if c.Cooldowns[i].Skill == cd.Skill {
			c.Cooldowns[i] = cd
			return
		}
	}
	c.Cooldowns = append(c.Cooldowns, cd)
}
