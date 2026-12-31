package sync

import (
	"slices"
	"strconv"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// entState is one entity in this tick, with its shared messages built on
// first use.
type entState struct {
	e       *entity.Entity
	key     moveKey
	changed bool
	move    *pb.EntityMove
	moveSz  int    // encoded size as a repeated field, tag included
	moveEnc []byte // move encoded for this tick's frames (ISS-412)
	app     *pb.EntityAppearance
	appSz   int
	// byStance are app with each stance set (P2-C12: stance is per viewer;
	// viewers of one stance share one message), built on first use.
	byStance   [stanceCount]*pb.EntityAppearance
	byStanceSz [stanceCount]int
	// active is a waystone's appearance as its activators see it
	// (waystone_active, P2-S07h), built on first use.
	active   *pb.EntityAppearance
	activeSz int
	at       num.Millis // tick time (casting remainders)
}

// fieldSize is the encoded size of an embedded message of n bytes in a
// field numbered 1..15 (one-byte tag, length prefix, body).
func fieldSize(n int) int { return 1 + protowire.SizeVarint(uint64(n)) + n }

// find returns this tick's state of entity id, nil when it is gone.
func (s *Syncer) find(id aoi.ID) *entState {
	i, ok := slices.BinarySearchFunc(s.cur, entity.ID(id), func(st entState, id entity.ID) int {
		switch {
		case st.e.ID < id:
			return -1
		case st.e.ID > id:
			return 1
		}
		return 0
	})
	if !ok {
		return nil
	}
	return &s.cur[i]
}

func (st *entState) moveMsg() *pb.EntityMove {
	if st.move == nil {
		st.move = &pb.EntityMove{
			EntityId: uint64(st.e.ID),
			Position: &pb.Vec2{XMm: int32(st.key.pos.X), YMm: int32(st.key.pos.Y)},
			Facing:   &pb.Direction{AngleMdeg: st.key.facing},
			State:    st.key.state,
			SpeedMmS: st.key.speed,
		}
		st.moveSz = fieldSize(proto.Size(st.move))
	}
	return st.move
}

func (st *entState) appearance(s *Syncer) *pb.EntityAppearance {
	if st.app == nil {
		e := st.e
		st.app = &pb.EntityAppearance{
			Ref:                &pb.EntityRef{EntityId: uint64(e.ID), Kind: kindOf(e.Kind)},
			Name:               e.Profile.Name,
			ClassId:            e.Profile.ClassID,
			TemplateId:         e.Template,
			AppearancePresetId: e.Profile.Appearance,
			Move:               st.moveMsg(),
			LifeState:          LifeOf(e),
			Hp:                 e.Combat.HP,
			HpMax:              stat(e, attr.StatHPMax),
			Casting:            CastStarted(e, st.at, false),
			Rank:               rankOf(e.Profile.Rank),
			ArtId:              e.Profile.ArtID,
			NpcId:              e.Profile.NPCID,
			// P2-A11: a phantom points at its source boss.
			PhantomSourceEntityId: uint64(e.PhantomOf),
			// P2-S07g: the effective statuses as observers last heard them.
			Effects: e.EffectView,
			// P2-S07h: a waystone's landmark (empty for other entities).
			LandmarkId:      e.Profile.LandmarkID,
			LandmarkNameKey: e.Profile.LandmarkNameKey,
		}
		if len(e.Mob.PhaseBPS) > 0 { // P2-S07g: a phased boss's thresholds and current phase
			st.app.PhaseThresholdsBps, st.app.PhaseIndex = e.Mob.PhaseBPS, uint32(max(e.Mob.Phase, 1))
		}
		if a := e.Mob.Affix; a != nil {
			st.app.AffixId, st.app.AffixNameKey = a.ID, a.NameKey // P2-S07d, ISS-332⑤
		}
		st.app.InSafeZone = s.inSafeZone(e)
		st.app.Flags = FlagList(FlagBits(e, st.app.InSafeZone))
		if e.Kind == entity.Player {
			st.app.CharacterId = strconv.FormatInt(int64(e.Character), 10)
		}
		st.appSz = fieldSize(proto.Size(st.app))
	}
	return st.app
}

// appearanceFor is the appearance v is sent, with the stance the
// configured relation gives it (P2-C12) and the entities v cannot see
// cleared (ISS-366), and its encoded size.
func (st *entState) appearanceFor(s *Syncer, v viewer) (*pb.EntityAppearance, int) {
	a, n := st.stanced(s, v.ent)
	return s.appearanceSeen(a, n, v)
}

// stanced is the appearance viewer is sent before ISS-366's redaction.
func (st *entState) stanced(s *Syncer, viewer *entity.Entity) (*pb.EntityAppearance, int) {
	if st.e.Kind == entity.Waystone {
		return st.waystoneFor(s, viewer)
	}
	base := st.appearance(s)
	if s.cfg.Stance == nil {
		return base, st.appSz
	}
	k := s.cfg.Stance(viewer, st.e)
	if k < 0 || int(k) >= len(st.byStance) {
		return base, st.appSz
	}
	if st.byStance[k] == nil {
		a := proto.CloneOf(base)
		a.Stance = k
		st.byStance[k], st.byStanceSz[k] = a, fieldSize(proto.Size(a))
	}
	return st.byStance[k], st.byStanceSz[k]
}

// waystoneFor is a waystone's appearance for viewer (P2-S07h): inert, so
// no stance; waystone_active when viewer activated it.
func (st *entState) waystoneFor(s *Syncer, viewer *entity.Entity) (*pb.EntityAppearance, int) {
	base := st.appearance(s)
	if !slices.Contains(viewer.Skills.Waystones, st.e.Profile.LandmarkID) {
		return base, st.appSz
	}
	if st.active == nil {
		a := proto.CloneOf(base)
		a.WaystoneActive = true
		st.active, st.activeSz = a, fieldSize(proto.Size(a))
	}
	return st.active, st.activeSz
}

// Snapshot is the full world state of player e at tick t (WorldSnapshot):
// own stats, position, resources and cooldown expiries, and the entities
// it currently sees, all at the tick's positions. P1-A16 hands the same
// message to the join caller (and sets reason RESUME on reconnects).
func (s *Syncer) Snapshot(t Tick, e *entity.Entity, reason pb.SnapshotReason) *pb.WorldSnapshot {
	snap := &pb.WorldSnapshot{
		Reason:           reason,
		MapId:            s.cfg.MapID,
		MapInstanceId:    s.cfg.Instance,
		MapContentHash:   s.cfg.ContentHash,
		TickHz:           s.cfg.TickHz,
		ServerTimeUnixMs: int64(t.At),
		Self:             selfState(e, t.At),
	}
	snap.Self.InSafeZone = s.inSafeZone(e)
	snap.PickupRangeMm = s.cfg.PickupRangeMM
	snap.DiscoveredRegionIds = slices.Clone(e.Skills.Regions)
	snap.DiscoveredMapIds = slices.Clone(e.Skills.Maps)
	if s.cfg.GroundDrops != nil {
		snap.GroundDrops = s.cfg.GroundDrops(e)
	}
	if s.cfg.RegionBossWindows != nil {
		snap.RegionBossWindows = s.cfg.RegionBossWindows()
	}
	if s.cfg.GroundAreas != nil {
		snap.GroundAreas = s.cfg.GroundAreas(e)
	}
	if s.cfg.MapView != nil {
		snap.MapView = s.cfg.MapView(e) // P2-S07h
	}
	if t.Views == nil {
		return snap
	}
	v := viewer{ent: e, vis: t.Views.Visible(aoi.ID(e.ID)), on: true}
	s.snapshotSeen(snap, v)
	for _, id := range v.vis {
		if st := s.find(id); st != nil {
			a, _ := st.appearanceFor(s, v)
			snap.Visible = append(snap.Visible, a)
		}
	}
	return snap
}

func selfState(e *entity.Entity, at num.Millis) *pb.SelfState {
	p := e.Move.Pos()
	self := &pb.SelfState{
		EntityId:     uint64(e.ID),
		CharacterId:  strconv.FormatInt(int64(e.Character), 10),
		Name:         e.Profile.Name,
		ClassId:      e.Profile.ClassID,
		Position:     &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)},
		Facing:       &pb.Direction{AngleMdeg: e.Move.Facing()},
		LifeState:    LifeOf(e),
		Hp:           e.Combat.HP,
		HpMax:        stat(e, attr.StatHPMax),
		Mp:           e.Combat.MP,
		MpMax:        stat(e, attr.StatMPMax),
		PanelVersion: e.Stats.PanelVersion,
		Casting:      CastStarted(e, at, true),
		MoveLocks:    LockReasons(e.MoveLocks()),
		RealmNode:    uint32(e.Skills.Node),

		EffectiveMoveSpeedMmS: e.Speed(),
		Channel:               ChannelStarted(e),
		RecallReadyAtUnixMs:   RecallReadyAt(e, recallHotkey),
		Cultivation:           Cultivation(e),
		Quests:                e.Skills.Quests.Tracks,
		Tutorial:              e.Skills.Tutorial.Update,
		Effects:               e.EffectView, // P2-S07g
	}
	if st := &e.Combat.State; st.Active && at < st.Until { // P2-S07f: the reconnect resumes the countdown
		self.InCombat, self.LeavesCombatAtUnixMs = true, int64(st.Until)
	}
	if !e.Alive {
		self.RespawnableAtUnixMs, self.RespawnPointNameKey = int64(e.Death.RespawnableAt), e.Death.PointKey
	}
	if v := e.SkillView; v != nil {
		self.Skills, self.EquippedSkillIds, self.BasicAttackSkillId = v.Skills, v.EquippedSkillIds, v.BasicAttackSkillId
		self.UnlockedSkillIds, self.ManualId, self.ManualSwitch = v.UnlockedSkillIds, v.ManualId, v.ManualSwitch
		self.Manuals, self.SlotUnlockNodes = v.Manuals, v.SlotUnlockNodes // P2-A09b
	}
	for i, id := range attr.AllStats() {
		self.Stats = append(self.Stats, &pb.StatEntry{StatId: string(id), Value: e.Stats.Values[i]})
	}
	for _, c := range e.Combat.Cooldowns {
		self.Cooldowns = append(self.Cooldowns, &pb.CooldownEntry{SkillId: c.Skill,
			ReadyAtUnixMs: int64(c.ReadyAt), TotalMs: uint32(c.Total)})
	}
	for _, w := range e.Combat.Recasts { // P2-F04: the open second-stage windows
		self.RecastWindows = append(self.RecastWindows, &pb.SkillRecastWindow{SkillId: w.Skill,
			ExpiresAtUnixMs: int64(w.ExpiresAt)})
	}
	return self
}

func stat(e *entity.Entity, id attr.StatID) int64 {
	v, _ := e.Stats.Get(id)
	return v
}

func kindOf(k entity.Kind) pb.EntityKind {
	switch k {
	case entity.Player:
		return pb.EntityKind_ENTITY_KIND_PLAYER
	case entity.Monster:
		return pb.EntityKind_ENTITY_KIND_MONSTER
	case entity.Dummy:
		return pb.EntityKind_ENTITY_KIND_DUMMY
	case entity.NPC:
		return pb.EntityKind_ENTITY_KIND_NPC
	case entity.Phantom:
		return pb.EntityKind_ENTITY_KIND_PHANTOM
	case entity.Waystone:
		return pb.EntityKind_ENTITY_KIND_WAYSTONE
	}
	return pb.EntityKind_ENTITY_KIND_UNSPECIFIED
}

// LifeOf is the entity's death state machine state (05_technology/02
// §11, P1-A15); an entity marked not alive outside the machine counts as
// DEATH_COMMITTED.
func LifeOf(e *entity.Entity) pb.LifeState {
	switch {
	case e.Alive:
		return pb.LifeState_LIFE_STATE_ALIVE
	case e.Life == entity.LifeAlive:
		return pb.LifeState_LIFE_STATE_DEATH_COMMITTED
	}
	return lifeStates[e.Life]
}

var lifeStates = map[entity.LifeState]pb.LifeState{
	entity.LifeDyingLocked:       pb.LifeState_LIFE_STATE_DYING_LOCKED,
	entity.LifeDeathComputed:     pb.LifeState_LIFE_STATE_DEATH_COMPUTED,
	entity.LifeDeathCommitted:    pb.LifeState_LIFE_STATE_DEATH_COMMITTED,
	entity.LifeRespawnable:       pb.LifeState_LIFE_STATE_RESPAWNABLE,
	entity.LifeDeathCommitFailed: pb.LifeState_LIFE_STATE_DEATH_COMMIT_FAILED,
	entity.LifeDeathReviewHold:   pb.LifeState_LIFE_STATE_DEATH_REVIEW_HOLD,
	entity.LifeDeathVoided:       pb.LifeState_LIFE_STATE_DEATH_VOIDED,
}

// stanceCount is the number of GroundAreaStance values (UNSPECIFIED to
// NEUTRAL).
const stanceCount = int(pb.GroundAreaStance_GROUND_AREA_STANCE_NEUTRAL) + 1
