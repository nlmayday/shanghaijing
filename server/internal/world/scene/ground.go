package scene

import (
	"fmt"
	"log/slog"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/ground"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Ground drops in the loop (P2-A13; 05_technology/02 §5; world/loot/
// CONTRACT.md §5, §7). A settled kill's drops land here (KillSettled),
// a restarting loop's come back from the database (RestoreDrops); the
// loop runs the protection and expiry timers, shows the drops to the
// players in view and prechecks pickups; the pickup and expiry
// transactions run outside the loop and come back through PickupDone and
// DropExpired.

// EventInstanceSpawned is the domain event of a drop landing (06_data/03
// §5; telemetry/events.yaml).
const EventInstanceSpawned = "loot.instance.spawned"

// GroundRules are the ground drop parameters of a scene.
type GroundRules struct {
	// PickupRange is the pickup distance in mm (LOOT-GROUND-V1
	// ground.pickup_range_m, ISS-287); WarningLead the high value expiry
	// warning lead in ms (ground.high_value_warning_lead_ms, ISS-286).
	PickupRange int64
	WarningLead int64
	// RetryMs is the wait before an unanswered expiry is asked again
	// (asset_tx.unknown_query_backoff_ms).
	RetryMs int64
	// OutcomeWait is how long the loop waits for the outcome of an
	// expiry, a pickup or a live drop load it handed out before it asks
	// again with the same idempotency key (asset_tx.loop_outcome_timeout_ms;
	// ISS-394: an outcome the task queue refused is lost). 0 waits forever.
	OutcomeWait int64
	// Kind classifies a drop (world/loot Rules.DropKind); Names are the
	// templates' display name keys.
	Kind  func(lootplan.RollKind, string) string
	Names map[string]string
	// Icons are the templates' icon_asset_id (world/loot Rules.Icons).
	Icons map[string]string
}

// groundState is the scene's ground drops and what it has shown.
type groundState struct {
	rules GroundRules
	table *ground.Table
	views *ground.Views
	// picks are the pickup requests in flight, by character and request.
	picks   map[pickKey]*pickWait
	viewers []ground.Viewer
	sink    groundSink
	load    dropLoad
}

func newGroundState(s *Scene, r GroundRules) *groundState {
	show := ground.Show{Enter: s.cfg.AOI.Enter, Leave: s.cfg.AOI.Leave, WarningLeadMs: r.WarningLead,
		OwnerEntity: func(c int64) uint64 {
			if e, ok := s.ents.ByCharacter(port.CharacterID(c)); ok {
				return uint64(e.ID)
			}
			return 0
		}}
	g := &groundState{rules: r, table: ground.NewTable().WithExpiryWait(r.OutcomeWait), views: ground.NewViews(show),
		picks: map[pickKey]*pickWait{}, sink: groundSink{s: s}}
	if s.cfg.LoadDrops != nil {
		g.load.wanted.Store(1) // a starting loop loads its live drops
	}
	return g
}

var dropKinds = map[string]pb.DropKind{
	loot.KindEquipment: pb.DropKind_DROP_KIND_EQUIPMENT, loot.KindSoul: pb.DropKind_DROP_KIND_SOUL,
	loot.KindMaterial: pb.DropKind_DROP_KIND_MATERIAL, loot.KindConsumable: pb.DropKind_DROP_KIND_CONSUMABLE,
	loot.KindQuestItem: pb.DropKind_DROP_KIND_QUEST_ITEM,
}

func (g *groundState) kind(k lootplan.RollKind, tpl string) pb.DropKind {
	if g.rules.Kind == nil {
		return pb.DropKind_DROP_KIND_UNSPECIFIED
	}
	return dropKinds[g.rules.Kind(k, tpl)]
}

// fromPlan is a plan drop as the loop holds it.
func (g *groundState) fromPlan(p lootplan.Plan, d lootplan.Drop) ground.Drop {
	q := ""
	if d.Equipment != nil {
		q = d.Equipment.QualityID
	}
	return ground.Drop{ID: d.DropID, Death: p.DeathEvent, ItemID: d.Item.ID, Kind: g.kind(d.Kind, d.Item.TemplateID),
		TemplateID: d.Item.TemplateID, NameKey: g.rules.Names[d.Item.TemplateID],
		IconAssetID: g.rules.Icons[d.Item.TemplateID], QualityID: q, Amount: d.Item.Amount,
		Bound: d.Item.Binding != instance.Unbound, Pos: geom.Pt{X: int64(d.PosXMM), Y: int64(d.PosYMM)},
		Owner: d.Owner, ProtectedUntil: d.ProtectedUntilUnixMs, ExpiresAt: d.ExpiresAtUnixMs, HighValue: d.HighValue,
		SourceEntity: p.Source.MonsterEntityID}
}

// fromRecord is a stored drop as the loop holds it.
func (g *groundState) fromRecord(r lootplan.GroundDropRecord) ground.Drop {
	return ground.Drop{ID: r.DropID, Death: r.DeathEvent, ItemID: r.ItemID, Kind: g.kind(r.Kind, r.TemplateID),
		TemplateID: r.TemplateID, NameKey: g.rules.Names[r.TemplateID],
		IconAssetID: g.rules.Icons[r.TemplateID], QualityID: r.QualityID, Amount: r.Amount,
		Bound: r.Bound, Pos: geom.Pt{X: int64(r.PosXMM), Y: int64(r.PosYMM)}, Owner: r.Owner, State: r.State,
		ProtectedUntil: r.ProtectedUntilUnixMs, ExpiresAt: r.ExpiresAtUnixMs, HighValue: r.HighValue,
		SourceEntity: r.MonsterEntityID}
}

// groundPlanned records the drops of a plan being submitted (PLANNED).
func (s *Scene) groundPlanned(p lootplan.Plan) {
	if s.gnd == nil {
		return
	}
	for _, d := range p.Drops {
		_ = s.gnd.table.Plan(s.gnd.fromPlan(p, d))
	}
}

// groundCancelled moves a refused plan's drops to CANCELLED.
func (s *Scene) groundCancelled(p lootplan.Plan) {
	if s.gnd == nil {
		return
	}
	for _, d := range p.Drops {
		_ = s.gnd.table.Cancel(d.DropID)
	}
}

// groundSettled puts a committed settlement's drops on the ground and
// announces each. A replayed settlement whose drop was picked or expired
// meanwhile leaves that drop closed.
func (s *Scene) groundSettled(t zone.Tick, st loot.Settled) {
	if s.gnd == nil {
		return
	}
	closed := map[int64]bool{}
	for _, ds := range st.Result.Drops {
		closed[ds.DropID] = ds.State != lootplan.StateProtected && ds.State != lootplan.StatePublic
	}
	for _, d := range st.Plan.Drops {
		if closed[d.DropID] {
			_ = s.gnd.table.Cancel(d.DropID) // never shown here; already closed in the database
			continue
		}
		_ = s.gnd.table.Plan(s.gnd.fromPlan(st.Plan, d))
		if err := s.gnd.table.Commit(d.DropID, int64(t.At)); err != nil {
			s.lootLog(slog.LevelError, "ground drop not spawned", slog.Int64("drop_id", d.DropID), slog.Any("error", err))
			continue
		}
		_ = s.cfg.Telemetry.Emit(spawnedEvent(st, d, s.cfg.MapID, t))
	}
}

func spawnedEvent(st loot.Settled, d lootplan.Drop, mapID string, t zone.Tick) telemetry.Event {
	p := st.Plan
	return telemetry.Event{Name: EventInstanceSpawned, Class: telemetry.ClassDomain, OccurredUnixMs: int64(t.At),
		ServerTick: t.Seq, Character: d.Owner.CharacterID, TestMarked: st.TestMarked, RootEventID: p.DeathEvent.RootEvent(),
		Fields: []telemetry.Field{telemetry.String("instance_id", fmt.Sprint(d.Item.ID)),
			telemetry.String("drop_id", fmt.Sprint(d.DropID)), telemetry.String("death_event_id", p.DeathEvent.String()),
			telemetry.String("owner_rule", string(p.Attribution.Rule)), telemetry.String("owner_kind", string(d.Owner.Kind)),
			telemetry.String("map_id", mapID), telemetry.String("map_pos", fmt.Sprintf("%d,%d", d.PosXMM, d.PosYMM)),
			telemetry.Int("expires_at", d.ExpiresAtUnixMs), telemetry.Int("protected_until", d.ProtectedUntilUnixMs),
			telemetry.Bool("high_value", d.HighValue)}}
}

// RestoreDrops puts back the live drops of this map instance loaded from
// the database (a restarting loop, port.GroundLoot.LiveDrops). Drops past
// their expiry are expired on the next timer run. Call it on the loop.
func (s *Scene) RestoreDrops(t zone.Tick, recs []lootplan.GroundDropRecord) {
	s.begin(t)
	if s.gnd == nil {
		return
	}
	for _, r := range recs {
		s.restoreDrop(t, r)
	}
}

// restoreDrop puts back one committed live drop (a drop already on the
// table is left as it is).
func (s *Scene) restoreDrop(t zone.Tick, r lootplan.GroundDropRecord) {
	if err := s.gnd.table.Restore(s.gnd.fromRecord(r), int64(t.At)); err != nil {
		s.lootLog(slog.LevelError, "ground drop not restored", slog.Int64("drop_id", r.DropID), slog.Any("error", err))
	}
}

// GroundDrops is the number of drops on the ground (diagnostics and
// tests); call it on the loop.
func (s *Scene) GroundDrops() int {
	if s.gnd == nil {
		return 0
	}
	return s.gnd.table.Len()
}

// groundTimers turns drops public when their protection ends and asks
// for the expiry of the drops whose ground expiry is due (death phase).
func (s *Scene) groundTimers(t zone.Tick) {
	if s.gnd == nil {
		return
	}
	s.groundLoad(int64(t.At))
	s.pickupsOverdue(int64(t.At))
	for _, id := range s.gnd.table.Advance(int64(t.At)) {
		d, _ := s.gnd.table.Get(id)
		if s.cfg.ExpireDrop == nil {
			s.gnd.table.ExpiryUnanswered(id, int64(t.At)+s.gnd.rules.RetryMs)
			continue
		}
		s.cfg.ExpireDrop(lootplan.ExpireRequest{DropID: id, ExpiresAtUnixMs: d.ExpiresAt})
	}
}

// DropExpired takes an expiry outcome on the loop: EXPIRED or PICKED (a
// pickup won the race) closes the drop with that reason; a drop unknown
// to the database leaves; anything else (still live at the commit time,
// outcome unknown) is asked again after the retry wait.
func (s *Scene) DropExpired(t zone.Tick, dropID int64, res lootplan.ExpireResult, err error) {
	s.begin(t)
	if s.gnd == nil {
		return
	}
	now := int64(t.At)
	switch {
	case err == nil && (res.State == lootplan.StateExpired || res.State == lootplan.StatePicked):
		_ = s.gnd.table.Close(dropID, res.State, now)
		if res.ClaimedBy != 0 && s.cfg.Assets != nil {
			// The tutorial weapon was claimed for its owner (ISS-331): show
			// the bag or the reward stash it went to.
			s.cfg.Assets.Refresh(port.CharacterID(res.ClaimedBy), tutorialViews)
		}
	case port.CodeOf(err) == pb.ErrorCode_ERROR_CODE_LOOT_NOT_FOUND:
		_ = s.gnd.table.Close(dropID, lootplan.StateExpired, now)
	default:
		if err != nil {
			s.lootLog(slog.LevelWarn, "ground drop expiry unanswered", slog.Int64("drop_id", dropID), slog.Any("error", err))
		}
		s.gnd.table.ExpiryUnanswered(dropID, now+s.gnd.rules.RetryMs)
	}
}

// groundSync sends this tick's drop news to each player (sync phase,
// before the frames are flushed).
func (s *Scene) groundSync(t zone.Tick) {
	if s.gnd == nil {
		return
	}
	g := s.gnd
	g.viewers = g.viewers[:0]
	for _, e := range s.ents.All() {
		if e.Kind == entity.Player && e.Conn != "" {
			g.viewers = append(g.viewers, viewerOf(e))
		}
	}
	changed, removed := g.table.TakeChanges()
	g.sink.t = t
	g.views.Update(g.table, g.viewers, changed, removed, &g.sink)
}

// groundSnapshot lists what player e sees for its snapshot (sync.Config).
func (s *Scene) groundSnapshot(e *entity.Entity) []*pb.GroundDrop {
	return s.gnd.views.Snapshot(s.gnd.table, viewerOf(e))
}

func viewerOf(e *entity.Entity) ground.Viewer {
	return ground.Viewer{Entity: uint64(e.ID), Character: int64(e.Character), Pos: e.Move.Pos()}
}

// groundSink turns drop news into world events for one player only.
type groundSink struct {
	s *Scene
	t zone.Tick
}

func (k *groundSink) Upsert(v ground.Viewer, m *pb.GroundDrop) {
	k.s.Emit(k.t, wsync.Event{Subject: entity.ID(v.Entity), Private: true,
		Msg: &pb.WorldEvent{Event: &pb.WorldEvent_GroundDropUpsert{GroundDropUpsert: m}}})
}

func (k *groundSink) Removed(v ground.Viewer, m *pb.GroundDropRemoved) {
	k.s.Emit(k.t, wsync.Event{Subject: entity.ID(v.Entity), Private: true,
		Msg: &pb.WorldEvent{Event: &pb.WorldEvent_GroundDropRemoved{GroundDropRemoved: m}}})
}
