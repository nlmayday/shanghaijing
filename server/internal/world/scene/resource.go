package scene

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// resourceSync tells each player its own mana when it changed since the last
// send, whatever changed it: a cast's cost, regeneration, a panel change
// moving the maximum, a respawn. It runs in the sync phase, after every
// phase that spends or restores MP, and sends one event per player per tick
// to the player only (the visible ones are told HP by DamageDealt).
func (s *Scene) resourceSync(t zone.Tick) {
	mpMax, _ := attr.StatMPMax.Index()
	hpMax, _ := attr.StatHPMax.Index()
	for _, e := range s.ents.All() {
		s.observedHP(t, e, hpMax)
		s.observedFlags(t, e)
		if e.Kind != entity.Player {
			continue
		}
		c := &e.Combat
		max := e.Stats.Values[mpMax]
		if c.Synced && c.SyncedMP == c.MP && c.SyncedMPMax == max {
			continue
		}
		c.SyncedMP, c.SyncedMPMax, c.Synced = c.MP, max, true
		var shield int64
		for _, sh := range c.Shields {
			shield += sh.Remaining
		}
		s.Emit(t, wsync.Event{Subject: e.ID, Private: true, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_ResourceSync{
			ResourceSync: &pb.ResourceSync{EntityId: uint64(e.ID), Hp: c.HP, HpMax: e.Stats.Values[hpMax],
				Mp: c.MP, MpMax: max, ShieldTotal: shield}}}})
	}
}

// observedFlags tells everyone who sees e (and e itself) its state flags
// when they changed (EntityFlagsChanged, ISS-179): stepping into or out of
// a safe zone, a monster starting or ending its walk home. The first look
// only records what the appearance carried.
func (s *Scene) observedFlags(t zone.Tick, e *entity.Entity) {
	b := wsync.FlagBits(e, s.InSafeZone(e.Move.Pos()))
	if e.FlagsSynced && e.SyncedFlags == b {
		return
	}
	first := !e.FlagsSynced
	e.SyncedFlags, e.FlagsSynced = b, true
	if first {
		return
	}
	s.Emit(t, wsync.Event{Subject: e.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_EntityFlagsChanged{
		EntityFlagsChanged: &pb.EntityFlagsChanged{EntityId: uint64(e.ID), Flags: wsync.FlagList(b)}}}})
}

// observedHP tells everyone who sees e its HP when it changed without a
// hit carrying it: a monster refilling when it gives up the chase, a
// heal, a respawn. A hit's DamageDealt already carries the HP after it
// (damaged marks it as heard), so a damaged tick sends nothing extra. One
// small event per entity per change, to its observers (and itself).
func (s *Scene) observedHP(t zone.Tick, e *entity.Entity, hpMaxIdx attr.StatIndex) {
	c := &e.Combat
	if !c.HPSynced {
		c.SyncedHP, c.HPSynced = c.HP, true // what the appearance carried
		return
	}
	if c.SyncedHP == c.HP {
		return
	}
	c.SyncedHP = c.HP
	var shield int64
	for _, sh := range c.Shields {
		shield += sh.Remaining
	}
	s.Emit(t, wsync.Event{Subject: e.ID, Msg: &pb.WorldEvent{Event: &pb.WorldEvent_ResourceSync{
		ResourceSync: &pb.ResourceSync{EntityId: uint64(e.ID), Hp: c.HP, HpMax: e.Stats.Values[hpMaxIdx], ShieldTotal: shield}}}})
}
