package scene

import (
	"errors"
	"fmt"
	"slices"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// ErrAlreadyInMap is a join of a character whose entity is in the map.
var ErrAlreadyInMap = errors.New("scene: character already in map")

// Arrival is a character entering the map (P1-A16).
type Arrival struct {
	Character port.CharacterID
	Conn      port.ConnID
	Profile   entity.Profile
	// Loadout is the persistent loadout; an empty Bar is filled with the
	// skills the character may equip (P1: no saved bar, DEC-2026-108).
	Loadout entity.Loadout
	// Realm is the character's realm-and-class attribute provider.
	Realm attrs.Realm
	// Anchors are the node anchors of the character's realm node.
	Anchors attr.NodeAnchors
	// Saved is the latest snapshot; nil enters a new character at Spawn
	// with full HP and MP.
	Saved *port.CharacterState
	Spawn mapdata.Spot
	// Reason is the join snapshot's reason; zero is ENTER (MAP_CHANGE for
	// a move between instances, P1-A19).
	Reason pb.SnapshotReason
}

// Joined is the outcome of a join: the entity, where it was put and the
// snapshot for the join reply.
type Joined struct {
	Entity *entity.Entity
	// SpawnID is the spawn or respawn point the character was put at, empty
	// when it resumed its saved position.
	SpawnID  string
	Snapshot *pb.WorldSnapshot
	// Tick is the snapshot's server tick.
	Tick uint64
}

// Join adds a player entity for a. A saved state restores position, HP,
// MP and the cooldowns still running at t (absolute expiries); a saved
// position that is no longer standable (the map changed) or a saved dead
// character (HP 0) goes to the nearest respawn point, the latter with the
// respawn share of HP and MP. The join snapshot is the state as of the
// previous tick's sync, and the syncer does not send another one.
func (s *Scene) Join(t zone.Tick, a Arrival) (Joined, error) {
	s.begin(t)
	if _, ok := s.ents.ByCharacter(a.Character); ok {
		return Joined{}, ErrAlreadyInMap
	}
	pos, spawnID := s.arrivalPoint(a)
	e, err := s.ents.Add(entity.Entity{Kind: entity.Player, Character: a.Character, Conn: a.Conn, Profile: a.Profile,
		Alive: true, Move: move.NewMover(pos, 0, t.At), SnapAt: t.At, Gate: s.gateID(pos),
		AwaitClaim: a.Reason == pb.SnapshotReason_SNAPSHOT_REASON_MAP_CHANGE, ClaimFrom: t.At})
	if err != nil {
		return Joined{}, fmt.Errorf("scene: join: %w", err)
	}
	e.Attrs.Put(a.Realm)
	e.Attrs.SetAnchors(a.Anchors)
	if a.Loadout.GearLoaded {
		s.putGear(e, a.Loadout.Gear) // before the first refresh: the saved HP is restored against it (P2-B07)
	}
	if s.attrs != nil {
		if _, err := s.attrs.Refresh(e); err != nil {
			s.ents.Remove(e.ID)
			return Joined{}, fmt.Errorf("scene: join: %w", err)
		}
	}
	s.restore(t, e, a)
	s.SetLoadout(e, a.Loadout)
	s.joinTutorial(e)
	e.DetailDue = a.Loadout.AttrDetail // a map change keeps the subscription: push after the snapshot
	s.fillBar(e)
	if s.cfg.Assets != nil {
		s.cfg.Assets.Track(a.Character, a.Conn) // a new loop starts with no pending marks (§1.1)
	}
	out := Joined{Entity: e, SpawnID: spawnID, Tick: s.prevTick}
	s.admitView(e)
	reason := a.Reason
	if reason == pb.SnapshotReason_SNAPSHOT_REASON_UNSPECIFIED {
		reason = pb.SnapshotReason_SNAPSHOT_REASON_ENTER
	}
	if s.syncer != nil {
		out.Snapshot = s.syncer.Snapshot(s.syncTick(s.prevTick, s.prevAt, false), e, reason)
		s.syncer.MarkSnapped(e.ID)
	}
	return out, nil
}

// admitView gives joining player e its view at once, so the join snapshot
// holds the entities already around it: the reply can reach the client
// after this tick's update, which the client drops before it has a
// snapshot, and a standing entity would never enter again (D12 play test).
// Only entities the syncer described in its latest flush are admitted;
// the rest enter on the next update.
func (s *Scene) admitView(e *entity.Entity) {
	if s.views == nil {
		return
	}
	var objs []aoi.Object
	for _, o := range s.ents.All() {
		if o.ID == e.ID || (s.syncer != nil && !s.syncer.Known(o.ID)) {
			continue
		}
		objs = append(objs, aoi.Object{ID: aoi.ID(o.ID), Pos: o.Move.Pos(), Observer: o.Kind == entity.Player,
			Only: aoi.ID(o.OnlyFor), Hide: aoi.ID(o.HiddenFrom)})
	}
	s.views.Admit(aoi.Object{ID: aoi.ID(e.ID), Pos: e.Move.Pos(), Observer: true}, objs)
}

// arrivalPoint is where a joining character is put and the point's ID: a
// new character on the spawn point, a dead one on the respawn point
// nearest its save, a living one where it was saved (a map change: the
// arrival). Each is moved clear of blockers (arrival_snap.go); a living
// save with no clear point nearby goes to the spawn point.
func (s *Scene) arrivalPoint(a Arrival) (geom.Pt, string) {
	reason := snapLogin
	if a.Reason == pb.SnapshotReason_SNAPSHOT_REASON_MAP_CHANGE {
		reason = snapMapChange
	}
	if a.Saved == nil {
		return s.standAt(a.Character, a.Spawn.Center, a.Spawn, reason), a.Spawn.ID
	}
	p := geom.Pt{X: int64(a.Saved.PosXMM), Y: int64(a.Saved.PosYMM)}
	if a.Saved.HP > 0 {
		return s.standAtSpot(a.Character, p, a.Spawn, reason)
	}
	if sp, ok := s.nearestRespawn(p); ok {
		return s.standAt(a.Character, sp.Center, a.Spawn, snapRespawn), sp.ID
	}
	return s.standAt(a.Character, a.Spawn.Center, a.Spawn, reason), a.Spawn.ID
}

// restore sets HP, MP and cooldowns from the saved state (full for a new
// character), never above the maxima.
func (s *Scene) restore(t zone.Tick, e *entity.Entity, a Arrival) {
	hpMax, _ := e.Stats.Get(attr.StatHPMax)
	mpMax, _ := e.Stats.Get(attr.StatMPMax)
	if a.Saved == nil {
		attrs.Fill(e)
		return
	}
	switch {
	case a.Saved.HP > 0:
		e.Combat.HP, e.Combat.MP = min(a.Saved.HP, hpMax), min(a.Saved.MP, mpMax)
	case s.cfg.Respawn != nil:
		e.Combat.HP, e.Combat.MP = attr.RestoreShare(hpMax, s.cfg.Respawn.Restore), attr.RestoreShare(mpMax, s.cfg.Respawn.Restore)
	default:
		attrs.Fill(e)
	}
	for _, cd := range a.Saved.Cooldowns {
		ready := num.Millis(cd.ExpiresUnixMs)
		if ready <= t.At {
			continue
		}
		e.Combat.SetCooldown(entity.Cooldown{Skill: cd.Key, ReadyAt: ready, Total: s.cooldownTotal(e, cd.Key, ready-t.At)})
	}
	s.restoreStatuses(t, e, a.Saved.Statuses)
	e.Combat.RestoreShields(restoredShields(a.Saved.Shields), t.At)
}

// cooldownTotal is the full length of skill id's cooldown for the button
// (the skill's final cooldown at the current reduction), or the remaining
// time when the skill is unknown.
func (s *Scene) cooldownTotal(e *entity.Entity, id string, remaining num.Millis) num.Millis {
	if s.cfg.Skills == nil {
		return remaining
	}
	bk := s.cfg.Skills.Book()
	en, ok := bk.Entry(build.SkillID(id))
	if !ok {
		return remaining
	}
	cdr, _ := e.Stats.Get(attr.StatCooldownReduction)
	return max(skill.FinalCooldown(bk.Skill(), en.Contract, num.BPS(cdr)), remaining)
}

// fillBar equips the default bar (rules/skill.DefaultBar: the longest
// prefix of the class skills unlocked at e's node that the bar rules
// accept) when e has no bar and no saved loadout (P2-A09). The loadout
// domain starts a never-saved character's bar from the same rule, so a
// manual switch fits the bar the player sees (ISS-351).
func (s *Scene) fillBar(e *entity.Entity) {
	if s.cfg.Skills == nil {
		return
	}
	if len(e.Skills.Bar) > 0 || e.Skills.LoadoutSaved { // a saved bar may be empty on purpose (P2-A09)
		e.SkillView = s.skillView(e)
		return
	}
	bar := skill.DefaultBar(s.cfg.Skills.Book().Skill(), e.Skills.Class, s.cfg.Skills.Manual(e), e.Skills.Node)
	if len(bar) > 0 {
		s.cfg.Skills.Equip(s, e, bar)
	}
	e.SkillView = s.skillView(e)
}

// Leave exports player c's final state and removes its entity, only if
// conn is its connection (force ignores the connection: ForceLeave). Its
// cast is aborted; whoever saw it gets it leaving with LEFT_MAP.
func (s *Scene) Leave(t zone.Tick, c port.CharacterID, conn port.ConnID, force bool) (port.CharacterState, bool) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(c)
	if !ok || (!force && e.Conn != conn) {
		return port.CharacterState{}, false
	}
	closeRecastsOnLeave(e, t.At)
	st := s.StateOf(e, t.At)
	if s.cfg.Skills != nil {
		if o, ok := s.cfg.Skills.Abort(e); ok {
			s.resolved(t, e, o)
		}
	}
	s.endOnLeave(t, e)
	s.endAreasOf(e.ID, false)
	s.rememberTestMark(e)
	s.watchTalisman(e)
	s.dropChannel(e)
	s.ents.Remove(e.ID)
	s.forgetTarget(e.ID)
	if s.cfg.Assets != nil {
		s.cfg.Assets.Forget(c)
	}
	s.gone = append(s.gone, wsync.Gone{ID: e.ID, Reason: pb.LeaveReason_LEAVE_REASON_LEFT_MAP})
	return st, true
}

// endOnLeave ends what leaving the map ends on e, after its state was
// exported: the statuses whose on_map_change is REMOVE, and every handler
// instance not carried, all with OnExpire(MAP_CHANGE), which only cleans
// up (ISS-271③). ISS-271①: statuses marked to keep across maps went whole
// into the exported state with absolute expiries (DOTs and shield amounts
// too, carry.go); a handler instance carried through api.Carrier leaves
// without OnExpire, since it goes on elsewhere.
func (s *Scene) endOnLeave(t zone.Tick, e *entity.Entity) {
	s.dropCarried(e)
	s.ended(t, e, e.Combat.ClearOnMapChange(s.statusParams(), s.fight.ended[:0]), api.EndMapChange)
	s.removeWhere(t, e, func(x *entity.Effect) bool { return x.Handler != "" }, api.EndMapChange)
}

// StateOf is player e's world state at now as an immutable value: its own
// cooldown slice, expired cooldowns dropped, keys sorted.
func (s *Scene) StateOf(e *entity.Entity, now num.Millis) port.CharacterState {
	p := e.Move.Pos()
	st := port.CharacterState{Character: e.Character, Map: port.MapID(s.cfg.MapID), PosXMM: int32(p.X), PosYMM: int32(p.Y),
		HP: e.Combat.HP, MP: e.Combat.MP, SnapshotUnixMs: int64(now)}
	for _, cd := range e.Combat.Cooldowns {
		if cd.ReadyAt > now {
			st.Cooldowns = append(st.Cooldowns, port.Cooldown{Key: cd.Skill, ExpiresUnixMs: int64(cd.ReadyAt)})
		}
	}
	for _, w := range e.Combat.Recasts { // an open window saves the latest cooldown it can end in (P2-F04)
		st.Cooldowns = append(st.Cooldowns, port.Cooldown{Key: w.Skill, ExpiresUnixMs: int64(w.ExpiresAt + w.Cooldown)})
	}
	slices.SortFunc(st.Cooldowns, func(a, b port.Cooldown) int {
		switch {
		case a.Key < b.Key:
			return -1
		case a.Key > b.Key:
			return 1
		}
		return 0
	})
	st.Statuses = s.savedStatuses(e, now)
	st.Shields = savedShields(e.Combat.ExportShields(s.statusParams()), now)
	return st
}

// periodicSnapshots exports the state of every player whose previous
// export is a snapshot interval old (sync phase, P1-A16). The loop never
// waits on the store: Snapshots only queues.
func (s *Scene) periodicSnapshots(t zone.Tick) {
	if s.cfg.Snapshots == nil || s.cfg.SnapshotInterval <= 0 {
		return
	}
	for _, e := range s.ents.All() {
		if e.Kind != entity.Player || t.At-e.SnapAt < s.cfg.SnapshotInterval {
			continue
		}
		e.SnapAt = t.At
		s.cfg.Snapshots(s.StateOf(e, t.At))
	}
}
