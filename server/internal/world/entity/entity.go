// Package entity is a map's entity table (P1-A03): players, monsters and
// training dummies share one entity type with position, facing, move speed
// and action state (05_technology/01 §3 第 3 条: players and monsters share
// the movement, damage, skill and status contracts). Only the map loop
// touches a table.
package entity

import (
	"fmt"
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/status"
	"github.com/nlmayday/shanghaijing/server/internal/world/igroup"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// ID is a map-local entity ID (EntityRef.entity_id), assigned in increasing
// order by the table and never reused within a map instance. It is the
// status container's EntityID (sources and hit-count targets).
type ID = status.EntityID

// Kind is what an entity is.
type Kind uint8

// Entity kinds (EntityKind in common_types.proto).
const (
	Player Kind = iota + 1
	Monster
	Dummy
	// NPC is a service NPC (P2-A17): it stands still, is never attacked,
	// never fights and is no target; players open its services.
	NPC
	// Phantom is a boss's harmless decoy (P2-A11, 10 §5 W01): it looks
	// like its source (PhantomOf), stands still, is never attacked, never
	// fights and is no target, and leaves when it expires.
	Phantom
	// Waystone is a camp waystone (P2-S07h, world/landmarks is_waystone):
	// it stands on its LANDMARK marker, is never attacked, never fights
	// and is no target; Profile.LandmarkID names it.
	Waystone
)

// Action is the entity's action state as far as movement cares
// (DEC-2026-120①). The cast state machine (P1-A09) and control states
// (P1-A11) set it.
type Action uint8

// Action states.
const (
	ActionFree    Action = iota
	ActionCasting        // in a skill windup
	ActionLocked         // action-locked by a control state
)

// Cooldown is one running cooldown as an absolute expiry (AGENTS.md §4:
// expiries are timestamps, never remaining seconds).
type Cooldown struct {
	Skill   string
	ReadyAt num.Millis // server Unix ms when the skill is ready again
	Total   num.Millis // full length of this cooldown, for the button
}

// Combat is the entity's combat component besides its stats (P1-A08):
// current HP and MP, shields, the basic attack interval and the cooldown
// table. Current HP and MP follow their maxima only through
// attr.FollowMax when the panel is replaced (rule A3).
type Combat struct {
	HP, MP int64
	// MPCarry is the regeneration below one MP carried to the next tick
	// (attr.RegenMP units).
	MPCarry int64
	// HPCarry is the out-of-combat HP regeneration below one HP carried to
	// the next pulse (attr.RegenHP units); HPRegenAcc is the time out of
	// combat not yet paid as a pulse (DEC-2026-169); HPRegenOn says the
	// opening pulse of the current out-of-combat stretch is paid (ISS-258).
	HPCarry    int64
	HPRegenAcc num.Millis
	HPRegenOn  bool
	// LastCombat is the player's latest qualifying combat event (05 §2.2);
	// unlike State it outlives the session, for the out-of-combat delay.
	LastCombat num.Millis
	// SyncedMP and SyncedMPMax are the mana last sent to the player as
	// ResourceSync; Synced is false until the first send.
	SyncedMP, SyncedMPMax int64
	Synced                bool
	// SyncedHP is the HP the observers last heard (DamageDealt or a public
	// ResourceSync); HPSynced is false until the first look.
	SyncedHP int64
	HPSynced bool
	// Container is the entity's status container (P2-A01; architecture
	// §6): Effects holds statuses, damage over time, school resources and
	// handler effects, Shields the §6.2 shields.
	status.Container
	Interval  num.Millis // monsters: basic attack interval (02_requirements/10 §2)
	Cooldowns []Cooldown
	// Recasts are the open second-stage windows (P2-F04); their skills
	// have no running cooldown until the window ends.
	Recasts []RecastWindow
	// State is the player combat state tag (02_requirements/05 §2.2,
	// P1-A11); world/combat/session maintains it.
	State CombatState
	// Fires are the recent hook calls of the holder's effects with a
	// configured trigger (once per effect, target and root; icd_ms), and
	// Derived the times of its recent derived settlements (rate cap; 05
	// §8.1). They outlive the container (death does not reset an ICD).
	Fires   []TriggerFire
	Derived []num.Millis
	// Recovery is the entity's rolling five-second recovery window (05
	// §6.4, P2-A03): every HP recovery spends it. AreaHealers are the
	// casters whose area heals reached it within the falloff window, in
	// arrival order (§6.4 multi-caster falloff).
	Recovery    combat.RecoveryWindow
	AreaHealers []AreaHealer
	// CC is the entity's control state (P2-A02, 05 §7.1).
	CC Control
}

// Control is an entity's control state (05 §7.0.1, §7.1; P2-A02). DR is
// the diminishing-returns sequence per DR group and the last knockback; it
// outlives the control instances (the reset counts from the last one's
// end). The locks are derived from the status container whenever it
// changes: Hard (hard control: no moving, no casting), Root (no moving),
// Silence (no skills), Disarm (no basic attack).
type Control struct {
	DR                          combat.ControlState
	Hard, Root, Silence, Disarm bool
	// InterruptGuards are the skills whose next windup takes no interrupt:
	// a windup of each was interrupted and the skill carries
	// interrupt_guard_next_cast (ISS-337, 总指挥 2026-12-26). The next
	// windup spends the guard.
	InterruptGuards []build.SkillID
}

// GuardInterrupt guards the next windup of skill against interrupts.
func (c *Control) GuardInterrupt(skill build.SkillID) {
	if !slices.Contains(c.InterruptGuards, skill) {
		c.InterruptGuards = append(c.InterruptGuards, skill)
	}
}

// TakeInterruptGuard reports whether skill's windup starting now is guarded
// and spends the guard.
func (c *Control) TakeInterruptGuard(skill build.SkillID) bool {
	i := slices.Index(c.InterruptGuards, skill)
	if i < 0 {
		return false
	}
	c.InterruptGuards = slices.Delete(c.InterruptGuards, i, i+1)
	return true
}

// AreaHealer is one caster's latest area heal on the holder.
type AreaHealer struct {
	Source ID
	At     num.Millis
}

// TriggerFire is one hook call of a triggered effect. Step marks the call
// of a counting source that has not paid off (ISS-380): it holds the once
// per root rule only, never the interval.
type TriggerFire struct {
	Effect string
	Target ID
	Root   uint64
	At     num.Millis
	Step   bool
}

// CombatState is the player combat state (05 §2.2, DEC-2026-054): Active
// from the first qualifying event until the out-of-combat window after
// Last passes. PVP: a player took part since it began (longer window).
type CombatState struct {
	Active  bool
	Session uint64     // combat_id of the current session
	Since   num.Millis // first event of the session
	Last    num.Millis // latest qualifying event
	PVP     bool
	// Until is the absolute leave moment (Last + the window; P2-S07f) and
	// Told the one last sent to the player in SelfCombatState.
	Until, Told num.Millis
}

// Home is where a pool monster was born (P1-A13): its spawn pool, birth
// point and the pool's return radius (spawn_groups.return_radius_m) the
// monster AI leashes to (P1-A14). Empty for others.
type Home struct {
	Pool         string
	Pos          geom.Pt
	ReturnRadius num.Millimetres
	// Route is a patrol monster's route (shared, read only): its legal
	// zone is within ReturnRadius of the route (03_content/10 §5.1 稀有巡游
	// 路线外 25 m), and Pos is where it left the route to fight, the point
	// it walks back to.
	Route []geom.Pt
}

// Profile is what other players see of an entity (EntityAppearance).
type Profile struct {
	Name       string
	ClassID    string // players: classes.id
	Appearance string // appearance preset ID
	// Rank is a monster's monster_templates.rank (EntityAppearance.rank);
	// empty for players and dummies.
	Rank string
	// ArtID is a monster's codex art resource ID (monster_templates.art_id,
	// EntityAppearance.art_id); empty when the template has none. An NPC's
	// is its npc_definition.visual_id.
	ArtID string
	// NPCID is an NPC's npc_definition.npc_id (EntityAppearance.npc_id);
	// empty for other entities.
	NPCID string
	// LandmarkID and LandmarkNameKey are a waystone's landmark_id and
	// display_name_key (EntityAppearance.landmark_id, landmark_name_key,
	// P2-S07h); empty for other entities.
	LandmarkID      string
	LandmarkNameKey string
	// TestAccount is a player's account-level test mark (port.Profile.IsTest,
	// P2-B17); not shown to others, it test-marks the player's telemetry and
	// travels with the profile across map changes.
	TestAccount bool
}

// Boss reports a boss-rank monster (MonsterRank CAVE_BOSS, REGION_BOSS,
// TEAM_BOSS): the 首领 of 02_requirements/05 §7.0, whose skills default to
// the boss cast stability. Players, dummies and NPCs have no rank.
func (p Profile) Boss() bool {
	switch p.Rank {
	case "CAVE_BOSS", "REGION_BOSS", "TEAM_BOSS":
		return true
	}
	return false
}

// Entity is one entity of a map.
type Entity struct {
	ID        ID
	Kind      Kind
	Character port.CharacterID // players only
	// Conn is the player's connection the sync phase sends to (P1-A07);
	// empty sends nothing. P1-A16 binds it on join.
	Conn     port.ConnID
	Template string // monster or dummy template ID
	// Home is a pool monster's spawn pool and birth point (P1-A13).
	Home Home
	// Mob is a monster's AI component (P1-A14).
	Mob     Mob
	Profile Profile
	Combat  Combat
	// Move holds the authoritative position, facing and motion.
	Move move.Mover
	// Guard checks the player's client-submitted coordinates (P1-A04).
	Guard move.Guard
	// Attrs are the attribute providers behind Stats (P1-A08).
	Attrs Attributes
	// Stats is the combat-layer snapshot, replaced whole by world/attrs
	// when Attrs change; the move speed is read from it, never from the
	// client.
	Stats  attr.Snapshot
	Action Action
	// SyncedFlags are the state flags (world/sync FlagBits) observers last
	// heard, through the appearance or EntityFlagsChanged; FlagsSynced is
	// false until the first look.
	SyncedFlags uint8
	FlagsSynced bool
	Alive       bool
	// Life is the death state machine's state; Death the latest death
	// (P1-A15). Alive is false exactly when Life is not LifeAlive.
	Life  LifeState
	Death Death
	// Skills is a player's loadout; Cast its cast in progress (P1-A09).
	Skills Loadout
	Cast   Casting
	// CastSeq is the highest accepted SkillSubmit.cast_seq.
	CastSeq uint32
	// BasicReady is when the next basic attack may start (05 §10.4).
	BasicReady num.Millis
	// Auto is the player's sustained basic attack; Buffered its submission
	// held by the input buffer (P1-S07).
	Auto     AutoAttack
	Buffered BufferedCast
	// GMSession: the player's session has GM permission (debug unlocks
	// count only there or in a test range, DEC-2026-106①).
	GMSession bool
	// SnapAt is when the player's world state was last exported for saving
	// (join or periodic snapshot, P1-A16).
	SnapAt num.Millis
	// Invincible: GM SetInvincible (P1-D07); hits settle and are logged but
	// take no HP. Memory only, gone when the entity leaves the map.
	Invincible bool
	// PhantomOf is a Phantom's source boss (EntityAppearance
	// .phantom_source_entity_id); 0 for every other entity.
	PhantomOf ID
	// GMDebug is the GM session whose debug commands changed this entity
	// (spawned it, set attributes, invincibility, unlocks): its settlements
	// carry the test mark and EndGMSession clears the state
	// (DEC-2026-106①).
	GMDebug string
	// GMSpawned: a GM session spawned this entity (ISS-411). Unlike
	// GMDebug it stays when the session ends: every kill settlement of it
	// is a test settlement, and only such entities may be despawned by GM.
	GMSpawned bool
	// Revives: a training dummy of a dev training spot (spawn pool
	// training_dummies) stands up again after death like a test range
	// dummy, on any map.
	Revives bool
	// SentLocks are the move locks last told to the player (MoveLockSync).
	SentLocks uint8
	// Ordered is the player's steps on the map's ordered interaction
	// groups by group ID (P2-A19, scene/interact.go). Memory only, gone
	// when the entity leaves the map.
	Ordered map[string]igroup.Progress
	// OnlyFor, when set, is the one player that sees this entity (a
	// personal escort NPC, P2-A18; a personal quest unit, P2-A20, which
	// also fights that player only: Apart); HiddenFrom, when set, is the one
	// player that does not (the stand NPC that player's escort stands in
	// for).
	OnlyFor, HiddenFrom ID
	// EffectView is the effective status set as observers last heard it
	// (SelfState.effects, EntityAppearance.effects; EffectApplied and
	// EffectRemoved, P2-S07g), built by the scene; replaced whole, never
	// modified: shared, read only. EffectMarks are its comparison keys in
	// the same order.
	EffectView  []*pb.EffectState
	EffectMarks []EffectMark
	// SkillView is the player's skill bar as last built by the scene
	// (SelfState skills and bar fields, SelfSkillsChanged); shared, read
	// only.
	SkillView *pb.SelfSkillsChanged
	// DetailDue: an AttributeDetailView is owed to the subscribed player
	// at the tick's refresh (asked while the panel was stale, or the
	// subscription came along with a map change); DetailReq is the
	// request_id it answers ("" for a push). Loadout.AttrDetail is the
	// subscription itself.
	DetailDue bool
	DetailReq string
	// Gate is the region exit the player stands in ("" outside any): an
	// exit fires when the player walks into it, not while it stays
	// (P2-A14). Handoff: a handoff to another map is under way (or a
	// recall waits for its position transaction); moving and casting are
	// refused meanwhile (ISS-273④). HandoffID names a cross-map handoff (0
	// for a recall's wait); HandoffCancelled: damage or combat cancelled it,
	// and it stays marked until the world ends it (rolling its committed
	// position back first, ISS-273③).
	// AwaitClaim: the player arrived by a map change and its client has not
	// yet claimed a position near the arrival (scene/arrival_claim.go);
	// until then its move intents are those of the old map and are dropped.
	// ClaimFrom opens the current resend window and ClaimDrops counts the
	// intents dropped in it (scene ClaimResync).
	AwaitClaim       bool
	ClaimFrom        num.Millis
	ClaimDrops       int64
	Gate             string
	Handoff          bool
	HandoffID        uint64
	HandoffCancelled bool
	// Hazard is the slow zone hazard whose slow the player has from
	// standing in it ("" outside, P2-A14).
	Hazard string
	// Channel is the player's channel in progress (recall, 归营符; P2-A15).
	Channel Channel
	// Landmark is the landmark discover circle the player stands in (""
	// outside any); LandmarkSeen is false until the scene first looked, so
	// joining or being placed inside a circle discovers nothing: only
	// walking in does (P2-A15). Waystones are the waystones this entity
	// already reported activated (memory only; the B line's activation is
	// idempotent across sessions).
	Landmark     string
	LandmarkSeen bool
	Waystones    map[string]bool
}

// Channel is a channel in progress (P2-A15, world_progress.proto); ID 0
// is none. Rule is the recall kind (npc/recall_rules.recall_kind). Held
// is the ITEM_USE a 归营符 channel holds back from the asset kernel until
// it completes (P2-A16: consumed only on completion).
type Channel struct {
	ID        uint64
	Kind      pb.ChannelKind
	Rule      string
	StartedAt num.Millis
	EndsAt    num.Millis
	ItemID    string
	RequestID string
	Held      *pb.AssetCommand
	// Target, Mechanic and Range are a hold-to-observe's (kind OBSERVE,
	// P2-A21): the entity observed, the mechanic event the completed hold
	// hands out and the farthest the observer may stand from it.
	Target   ID
	Mechanic string
	Range    num.Millimetres
}

// Active reports a channel in progress.
func (c *Channel) Active() bool { return c.ID != 0 }

// RecallCooldownPrefix keys a recall kind's interrupt cooldown in the
// cooldown table ("recall:HOTKEY"): saved and carried across maps as an
// absolute expiry like the skill cooldowns (P2-A15).
const RecallCooldownPrefix = "recall:"

// Apart reports two different entities of which one exists for one player
// only (OnlyFor) and the other is not that player: they neither see nor
// touch each other (a personal quest unit and anyone but its owner,
// P2-A20). Target legality and the monster AI read it.
func Apart(a, b *Entity) bool {
	if a.ID == b.ID {
		return false
	}
	return (a.OnlyFor != 0 && a.OnlyFor != b.ID) || (b.OnlyFor != 0 && b.OnlyFor != a.ID)
}

// Speed is the authoritative move speed in mm/s (attr.EffectiveMoveSpeed).
func (e *Entity) Speed() int64 { return attr.EffectiveMoveSpeed(e.Stats) }

// Lock is the movement lock of the entity's current state.
func (e *Entity) Lock() move.Lock {
	switch {
	case !e.Alive:
		return move.Dead
	case e.Action == ActionCasting:
		return move.Casting
	case e.Action == ActionLocked || e.Combat.CC.Hard || e.Combat.CC.Root:
		return move.Locked
	default:
		return move.Free
	}
}

// Table holds a map's entities. Iteration is in ID order, so every pass
// over the table is deterministic.
type Table struct {
	byID   map[ID]*Entity
	byChar map[port.CharacterID]*Entity
	order  []*Entity // ascending ID
	last   ID
}

// NewTable returns an empty table.
func NewTable() *Table {
	return &Table{byID: map[ID]*Entity{}, byChar: map[port.CharacterID]*Entity{}}
}

// Add inserts e with the next ID and returns the stored entity. A player
// whose character is already in the table is refused.
func (t *Table) Add(e Entity) (*Entity, error) {
	if e.Kind == Player {
		if e.Character <= 0 {
			return nil, fmt.Errorf("entity: player without character ID")
		}
		if _, dup := t.byChar[e.Character]; dup {
			return nil, fmt.Errorf("entity: character %d already in map", e.Character)
		}
	}
	t.last++
	e.ID = t.last
	p := &e
	t.byID[p.ID] = p
	t.order = append(t.order, p)
	if p.Kind == Player {
		t.byChar[p.Character] = p
	}
	return p, nil
}

// Get returns the entity with id.
func (t *Table) Get(id ID) (*Entity, bool) {
	e, ok := t.byID[id]
	return e, ok
}

// ByCharacter returns the player entity of character c.
func (t *Table) ByCharacter(c port.CharacterID) (*Entity, bool) {
	e, ok := t.byChar[c]
	return e, ok
}

// Remove deletes the entity with id and reports whether it was there.
func (t *Table) Remove(id ID) bool {
	e, ok := t.byID[id]
	if !ok {
		return false
	}
	delete(t.byID, id)
	if e.Kind == Player {
		delete(t.byChar, e.Character)
	}
	for i, x := range t.order {
		if x == e {
			copy(t.order[i:], t.order[i+1:])
			t.order[len(t.order)-1] = nil
			t.order = t.order[:len(t.order)-1]
			break
		}
	}
	return true
}

// Len is the number of entities.
func (t *Table) Len() int { return len(t.order) }

// All returns the entities in ID order. The slice is the table's own and
// is valid until the next Add or Remove; callers must not modify it.
func (t *Table) All() []*Entity { return t.order }
