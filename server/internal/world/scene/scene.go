// Package scene is a map's world state driven by its zone loop (P1-A03):
// the entity table, move intents from commands and the movement phase.
// Later tasks add their phases here (timeline A09, effects A11, AI A13,
// death A15, sync A07). Every method runs on the map loop.
package scene

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/ai"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/hit"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/escort"
	"github.com/nlmayday/shanghaijing/server/internal/world/igroup"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapview"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/npc"
	"github.com/nlmayday/shanghaijing/server/internal/world/observe"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
	"github.com/nlmayday/shanghaijing/server/internal/world/travel"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// MoveReport is the outcome of one move intent in the current tick, for
// the correction downlink (A05, A07).
type MoveReport struct {
	Character port.CharacterID
	Entity    entity.ID
	Result    move.Result
	// Check is the verdict on the intent's reported position (P1-A04).
	Check move.Verdict
}

// Config wires a scene's movement checks and outputs.
type Config struct {
	// MapID names the map in security events.
	MapID string
	// Guard enables the client-coordinate checks for players (P1-A04);
	// nil disables them.
	Guard *move.GuardRules
	// BodyRadius is the player body radius in mm (WORLD-RUNTIME-V1
	// world_runtime.body_radius_m): arrivals and placements closer than it
	// to a blocker are moved clear (arrival_snap.go). 0 only rejects
	// unstandable points, as before.
	BodyRadius int64
	// ClaimResync bounds how long a pending arrival claim drops intents
	// silently before the authoritative position is resent
	// (arrival_claim.go); zero never resends.
	ClaimResync ClaimResync
	// Telemetry receives security events; nil discards them.
	Telemetry telemetry.Emitter
	// Downlink is asked to disconnect a session (speed window); nil skips.
	Downlink port.Downlink
	// AOI is the view geometry (world_runtime.aoi_*_radius_m, map size,
	// P1-A06); a zero Enter disables views.
	AOI aoi.Config
	// Sync is the downlink assembly (P1-A07); its Downlink is taken from
	// the field above, and syncing is off without one.
	Sync wsync.Config
	// Attr is the attribute parameters (bind.Bundle.Attr) the scene
	// recomputes panels with (P1-A08); nil leaves Stats as set by hand.
	Attr *attr.Params
	// Skills is the cast state machine (P1-A09); nil ignores skill
	// commands.
	Skills *cast.Machine
	// TestRange marks a private test range instance (P1-A19): casts there
	// carry the test mark and debug unlocks count for any session.
	TestRange bool
	// ResetDummies stands killed training dummies up again with full HP
	// on the next tick (the world's test range instances, P1-A19); off,
	// a dummy stays dead (P1-A15 ①).
	ResetDummies bool
	// Resolver settles the hits of committed casts (P1-A11); nil resolves
	// no damage.
	Resolver *resolve.Resolver
	// Session is the player combat state windows (combat_rules
	// out_of_combat_ms, P1-A11); nil keeps no combat state.
	Session *session.Rules
	// HPRegen is the out-of-combat HP recovery (DEC-2026-169,
	// world_runtime.hp_regen_*); nil regenerates no HP.
	HPRegen *HPRegen
	// CombatScene is the scene modifier row of hits that do not involve
	// two players (combat_rules.scene_modifiers); empty is PVE.
	CombatScene combat.SceneType
	// DamageLog receives every settlement's full detail (the debug output
	// for P1-D07); the detail is valid only during the call (Clone it).
	DamageLog func(*resolve.Detail)
	// CombatLog receives every settlement with its tick and test mark (GM
	// debug state on either side or a test range, DEC-2026-106①), for the
	// GM combat log stream (P1-D07); the detail is valid only during the
	// call.
	CombatLog func(t zone.Tick, d *resolve.Detail, marked bool)
	// ShieldLog receives every shield settlement with its tick and test
	// mark (rule D2, the test range's settlement detail, P1-A20); the
	// detail is valid only during the call.
	ShieldLog func(t zone.Tick, d *resolve.ShieldDetail, marked bool)
	// Spawner runs the map's spawn pools in the death phase (P1-A13); nil
	// spawns nothing.
	Spawner *spawn.Spawner
	// AI runs the monsters in the AI phase (P1-A14); nil leaves them idle.
	AI *ai.Brain
	// Respawn is the respawn rules (pk/respawn_rules, P1-A15); nil refuses
	// respawn requests.
	Respawn *death.Rules
	// SnapshotInterval is world_runtime.snapshot_interval_ms (P1-A16): each
	// player's world state is exported to Snapshots this long after its
	// previous export; 0 or a nil Snapshots exports none periodically.
	SnapshotInterval num.Millis
	// Snapshots receives exported world states on the loop; it must not
	// block (the world's save workers write them outside the loop).
	Snapshots func(port.CharacterState)
	// Behaviors holds the content modules (P1-S06, P1-A17); skills without
	// a registered behavior_id use the generic behaviour. nil: generic only.
	Behaviors *api.Registry
	// Log receives behaviour failures (errors and panics isolated by the
	// kernel); nil discards.
	Log log.Logger
	// Events receives the combat event stream in kernel order (effects
	// applied, damage, module events) for combattest and the test range
	// (P1-A18, P1-A20); nil discards. It runs on the loop and must not
	// block.
	Events func(at num.Millis, ev api.Event)
	// InputBuffer is world_runtime.cast_input_buffer_ms (P1-S07): a skill
	// submission arriving at most this long before the caster is ready is
	// held and cast when ready instead of refused; 0 buffers nothing.
	InputBuffer num.Millis
	// Assets is the loop's asset gateway (P2-B04): asset commands, pickups,
	// result queries and view requests; nil ignores them. The scene installs
	// its NPC precondition on it (P2-A17).
	Assets *assets.Gate
	// NPCs are the map's service NPCs at their stands (P2-A17), placed when
	// the scene is built.
	NPCs []npc.Stand
	// Items are the use rules of the consumables the loop applies after
	// the kernel commits their ITEM_USE (P2-A16); nil applies none.
	Items ItemRules
	// Exits are the map's region exits (P2-A14); ExitTo receives the
	// players who walked into one and passed the precheck, on the loop (it
	// must not block). A nil ExitTo fires no handoff.
	Exits  []Exit
	ExitTo func(ExitRequest)
	// Hazards are the slow zone hazards by hazard_id (world/hazard_zones,
	// P2-A14); the terrain's slow zones name them.
	Hazards map[string]Hazard
	// Recall is the recall rules (npc/recall_rules, P2-A15); nil refuses
	// every recall (RECALL_NOT_ALLOWED).
	Recall *travel.Rules
	// RecallBlocks are each recall rule's blocked states resolved against
	// the exit block registry (ResolveRecallBlocks); none: nothing blocks.
	RecallBlocks map[travel.Kind][]ExitBlock
	// RecallTo receives the completed recalls, on the loop (it must not
	// block): the world commits the position transaction (reason RECALL)
	// outside the loop and lands the player with RecallCommitted. nil
	// lands at once.
	RecallTo func(RecallRequest)
	// HandoffWait is how long a handoff handed out (ExitTo, RecallTo) waits
	// for its end before the loop asks again (asset_tx.loop_outcome_timeout_ms;
	// ISS-395); 0 never asks. HandoffStale receives each handoff still
	// waiting past it, on the loop (it must not block): the world answers
	// with EndHandoff or RecallCommitted (handoff_wait.go).
	HandoffWait  int64
	HandoffStale func(HandoffQuery)
	// Camp is the map's camp landing point (world/maps.camp_point_id,
	// ISS-274①); nil: the respawn point nearest to the player. Town is
	// world/maps.recall_mode IN_CITY: recall and the 归营符 are refused with
	// RECALL_ALREADY_IN_TOWN; RecallForbidden is FORBIDDEN: refused with
	// RECALL_NOT_ALLOWED (ISS-279①; both only when configured, a Camp does
	// not lift them).
	Camp            *geom.Pt
	Town            bool
	RecallForbidden bool
	// Waystones are the map's waystones (world/landmarks with is_waystone)
	// and its ordinary landmarks with an enabled marker (Plain, P2-S07e);
	// Discover receives the players who first walked into one, on the loop
	// (it must not block). A nil Discover discovers nothing.
	Waystones []Waystone
	Discover  func(DiscoverRequest)
	// MapView is the static map view configuration (P2-S07h, mapview.go)
	// and MapSites this map's sites; a nil MapView sends no map view.
	MapView  *mapview.Atlas
	MapSites []mapview.Site
	// Interacts are the map's interaction points (markers of type INTERACT,
	// enabled or not; P2-S07e, interact.go).
	Interacts []Interact
	// InteractGroups are the ordered interaction groups (P2-A19,
	// quest/interact_groups); the scene looks up its own map's. nil: none.
	InteractGroups *igroup.Set
	// Observations are the hold-to-observe interactions (P2-A21,
	// quest/observations, observe.go). nil: none.
	Observations *observe.Set
	// Escorts are this map's escorts with their checkpoints resolved
	// (P2-A18, quest/escorts, escort.go); Pather walks the escort NPCs on
	// the map's navmesh (nil: straight lines).
	Escorts []escort.Route
	Pather  ai.Pather
	// PersonalUnits are this map's personal quest units with their trigger
	// centres and templates resolved (P2-A20, quest/personal_units,
	// personal.go); Monsters builds their monsters (nil: none appear).
	PersonalUnits []PersonalUnit
	Monsters      spawn.Builder
	// Teleports are the landings of the teleport routes leaving this map,
	// by route ID (npc/transport, P2-A15).
	Teleports map[string]Destination
	// ListTeleports receives the destination list requests that passed
	// the NPC check, on the loop (it must not block): the world reads the
	// list outside the loop and answers with TeleportListed. nil answers
	// NOT_IMPLEMENTED.
	ListTeleports func(TeleportListRequest)
	// ViewShop receives the shop view requests that passed the NPC check
	// (P2-B10 他方请求②), on the loop (it must not block): the world reads
	// the view outside the loop and answers with ShopViewed. nil answers
	// NOT_IMPLEMENTED.
	ViewShop func(ShopViewRequest)
	// PreviewSale receives the sell preview requests that passed the NPC
	// check (P2-B11 他方请求), on the loop (it must not block): the world
	// reads the preview outside the loop and answers with SellPreviewed.
	// nil answers NOT_IMPLEMENTED.
	PreviewSale func(SellPreviewRequest)
	// RefundTalisman receives the spent 归营符 that will not land (death,
	// leaving the map, no camp; ISS-275① 补充), on the loop (it must not
	// block): the world submits the refund outside the loop. nil refunds
	// nothing.
	RefundTalisman func(TalismanRefund)
	// Gear is the equipment wiring (P2-B07, gear.go); nil: worn pieces add
	// nothing and comparisons answer NOT_IMPLEMENTED.
	Gear *GearConfig
	// Growth is the realm growth wiring (P2-B09, growth.go); nil: the node
	// never changes on the loop.
	Growth *GrowthConfig
	// Loadout is the manual and skill bar wiring (P2-A09, loadout.go);
	// nil: changes still need a safe zone and no combat, nothing is read
	// after a commit and SelfSkillsChanged carries no manual_switch.
	Loadout *LoadoutConfig
	// Quests is the quest log wiring (P2-B13, quest.go); nil: no tracker
	// updates, no NPC menu quests.
	Quests *QuestConfig
	// Tutorials is the new-player tutorial wiring (P2-B15, tutorial.go);
	// nil: no tutorial state, the tutorial requests answer
	// NOT_IMPLEMENTED.
	Tutorials *TutorialConfig
	// Region is the map's region (world/maps region_id): the source region
	// of the kill settlements (P2-A12a).
	Region string
	// Loot is the map's kill settlement book (P2-A12a); nil settles no
	// kill.
	Loot *loot.Book
	// SettleKill receives each kill settlement plan to submit, on the loop
	// (it must not block): the world commits it outside the loop and hands
	// the outcome back with KillSettled. nil refuses every plan at once
	// (UNAVAILABLE): the drops are cancelled.
	SettleKill func(lootplan.Plan)
	// OnKillSettled receives every committed settlement on the loop after
	// the scene's own notices (roll events, wallet refresh): P2-A13 spawns
	// the ground drops here. nil does nothing more.
	OnKillSettled func(zone.Tick, loot.Settled)
	// Ground is the ground drop rules (P2-A13); nil: no ground drops (the
	// settlements still commit, nothing is shown).
	Ground *GroundRules
	// Pickup receives the pickup requests that passed the loop precheck, on
	// the loop (it must not block): the world commits each drop through
	// port.GroundLoot outside the loop and hands the outcome back with
	// PickupDone. nil answers every forwarded drop UNAVAILABLE.
	Pickup func(PickupRequest)
	// ExpireDrop receives each drop whose ground expiry the loop reached
	// (it must not block): the world destroys it through port.GroundLoot
	// and hands the outcome back with DropExpired. nil asks nothing.
	ExpireDrop func(lootplan.ExpireRequest)
	// LoadDrops receives a request (generation gen) to load this map
	// instance's live drops, on the loop (it must not block): the world
	// reads them through port.GroundLoot and hands them back with
	// DropsLoaded. The loop asks on its first tick, again after
	// GroundRules.OutcomeWait while no answer came back, and after
	// DropsStale. nil loads nothing.
	LoadDrops func(gen uint64)
}

// Scene implements zone.Stepper.
type Scene struct {
	cfg Config
	// handoffs are the handoffs handed out and waiting for their end, by
	// character (handoff_wait.go).
	handoffs map[port.CharacterID]*handoffWait
	ents     *entity.Table
	terrain  move.Terrain
	reports  []MoveReport
	tick     uint64
	at       num.Millis // time of the current tick
	// prevTick and prevAt are the previous tick's: the join snapshot is the
	// state as of that tick's sync (P1-A16).
	prevTick uint64
	prevAt   num.Millis
	wps      []geom.Pt // reused polyline buffer
	views    *aoi.AOI
	objs     []aoi.Object // reused view input
	changes  []aoi.Event
	syncer   *wsync.Syncer
	events   []wsync.Event
	corr     []wsync.Correction
	// gmCorr are this tick's GM teleport corrections (P1-D07).
	gmCorr []wsync.Correction
	attrs  *attrs.Aggregator
	// attrErrs counts failed panel recomputations (P1-A08).
	attrErrs uint64
	// regenAt is the time of the last regeneration; regenSeen is false
	// before the first tick.
	regenAt   num.Millis
	regenSeen bool
	// fight is the damage and combat state bookkeeping (P1-A11).
	fight fightState
	// dead and gone are this tick's dead monsters and the entities that
	// left the map with their reasons (P1-A15); deathErrs counts refused
	// death transitions.
	dead      []entity.ID
	gone      []wsync.Gone
	deathErrs uint64
	// npcs are the service NPCs by entity (P2-A17).
	npcs map[entity.ID]npc.Stand
	// waystoneEnts are the waystone entities by landmark_id (P2-S07h).
	waystoneEnts map[string]entity.ID
	// escorts are the escorts in progress (P2-A18, escort.go).
	escorts []*escortRun
	// personals are the players' personal quest units (P2-A20,
	// personal.go); personalErrs counts units that could not be built.
	personals    []personalRun
	personalErrs uint64
	// channelSeq numbers the channels of this map instance (P2-A15).
	channelSeq uint64
	// handoffSeq numbers the cross-map handoffs of this map instance
	// (ISS-273④).
	handoffSeq uint64
	// talismans are the completed 归营符 channels whose use is committing,
	// by character (P2-A16).
	talismans map[port.CharacterID]talismanWait
	// gnd is the ground drop state (P2-A13), nil without Config.Ground.
	gnd *groundState
	// leftTest are the test-account characters that left this map (ISS-285):
	// a kill they own still carries their mark after they are gone. A
	// character's mark never changes, so entries are kept; they are only
	// test characters that visited this instance.
	leftTest map[port.CharacterID]struct{}
	// boss is the region boss state: contribution hints, phantoms and the
	// public spawn windows (P2-A11; boss.go).
	boss bossState
	// areas is what each player has been shown of the ground areas
	// (P2-C12; area_view.go).
	areas areaView
}

var _ zone.Stepper = (*Scene)(nil)

// New returns a scene over terrain with an empty entity table.
func New(terrain move.Terrain, cfg Config) (*Scene, error) {
	if cfg.Telemetry == nil {
		cfg.Telemetry = telemetry.Nop{}
	}
	s := &Scene{cfg: cfg, ents: entity.NewTable(), terrain: terrain}
	if cfg.AOI.Enter != 0 {
		v, err := aoi.New(cfg.AOI)
		if err != nil {
			return nil, fmt.Errorf("scene: %w", err)
		}
		s.views = v
	}
	if cfg.Ground != nil {
		s.gnd = newGroundState(s, *cfg.Ground)
	}
	if cfg.Downlink != nil {
		sc := cfg.Sync
		sc.Downlink = cfg.Downlink
		sc.SafeZone = s.InSafeZone
		sc.RegionBossWindows = s.bossWindowSnapshot
		sc.GroundAreas, sc.Stance = s.areaSnapshot, hit.Stance // P2-C12
		if cfg.MapView != nil {
			sc.MapView = s.mapView // P2-S07h
		}
		if s.gnd != nil {
			sc.GroundDrops, sc.PickupRangeMM = s.groundSnapshot, uint32(cfg.Ground.PickupRange)
		}
		sy, err := wsync.New(sc)
		if err != nil {
			return nil, fmt.Errorf("scene: %w", err)
		}
		s.syncer = sy
	}
	if cfg.Attr != nil {
		ag, err := attrs.New(*cfg.Attr)
		if err != nil {
			return nil, fmt.Errorf("scene: %w", err)
		}
		s.attrs = ag
	}
	if err := s.placeNPCs(cfg.NPCs); err != nil {
		return nil, err
	}
	if err := s.placeWaystones(); err != nil {
		return nil, err
	}
	if cfg.Assets != nil {
		cfg.Assets.SetPrecheck(s.assetPrecheck)
		cfg.Assets.SetNPCOf(s.commandNPC)
		cfg.Assets.SetUsed(s.itemUsed)
		cfg.Assets.SetCommitted(s.committed)
		cfg.Assets.SetOrphaned(s.talismanOrphaned)
		cfg.Assets.SetDefer(s.talismanDefer)
	}
	return s, nil
}

// Place moves e to p on the server's initiative (teleport, respawn, skill
// displacement): the player's displacement budget is not charged and the
// client's reports from the old place are not violations (P1-A04).
func (s *Scene) Place(e *entity.Entity, p geom.Pt) {
	e.Move.Place(p)
	if s.cfg.Guard != nil && e.Guard.Ready() {
		e.Guard.Placed(s.cfg.Guard, p, s.at)
	}
	e.Landmark, _ = s.waystoneAt(p)
	e.LandmarkSeen = true // placed in a circle is not walking in (P2-A15)
}

// ViewChanges are the view enters and leaves of the latest sync phase, in
// observer then target order (P1-A06; A07 turns them into entered and
// entities_left). The slice is reused by the next tick.
func (s *Scene) ViewChanges() []aoi.Event { return s.changes }

// Visible is a player's current view (entity IDs in order), nil without
// views. The slice is valid until the next sync phase.
func (s *Scene) Visible(e *entity.Entity) []aoi.ID {
	if s.views == nil {
		return nil
	}
	return s.views.Visible(aoi.ID(e.ID))
}

// Correction is the PositionCorrection a move report calls for, or nil
// (P1-A05): the reason, the authoritative position and facing, and
// last_accepted_seq (DEC-2026-120③). A07 sends it to the player.
func (s *Scene) Correction(rep MoveReport) *pb.PositionCorrection {
	reason := rep.Check.Reason
	if reason == 0 && (rep.Result.Outcome == move.Rejected || rep.Result.Outcome == move.Partial) {
		reason = rep.Result.Reason
	}
	e, ok := s.ents.Get(rep.Entity)
	if reason == 0 || !ok {
		return nil
	}
	p := e.Move.Pos()
	return &pb.PositionCorrection{
		Position:        &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)},
		Facing:          &pb.Direction{AngleMdeg: e.Move.Facing()},
		Reason:          reason,
		LastAcceptedSeq: rep.Result.LastAccepted,
		ServerTick:      s.tick,
	}
}

// Entities is the scene's entity table.
func (s *Scene) Entities() *entity.Table { return s.ents }

// Spawner is the map's spawner (nil without pools); read its Stats only
// on the loop goroutine.
func (s *Scene) Spawner() *spawn.Spawner { return s.cfg.Spawner }

// Population implements zone.Census: the players and monsters on the map,
// dead ones still in the table included (dummies are neither).
func (s *Scene) Population() (players, monsters int) {
	for _, e := range s.ents.All() {
		switch e.Kind {
		case entity.Player:
			players++
		case entity.Monster:
			monsters++
		}
	}
	return players, monsters
}

var _ zone.Census = (*Scene)(nil)

// Reports are the move outcomes of the latest tick. The slice is reused
// by the next tick.
func (s *Scene) Reports() []MoveReport { return s.reports }

// begin resets per-tick output when t is a new tick.
func (s *Scene) begin(t zone.Tick) {
	if t.Seq != s.tick {
		s.prevTick, s.prevAt = s.tick, s.at
		s.tick = t.Seq
		s.at = t.At
		s.reports = s.reports[:0]
		s.changes = s.changes[:0]
		s.events = s.events[:0]
		s.gone = s.gone[:0]
		s.regen(t)
	}
}

// Emit queues a combat or death event for this tick's downlink (P1-A07):
// it goes to whoever sees the subject and to the subject, or only to the
// subject when private. Events are never cut by the downlink budget.
func (s *Scene) Emit(t zone.Tick, ev wsync.Event) {
	s.begin(t)
	s.events = append(s.events, ev)
}

// Command implements zone.Stepper: move intents of the sending character's
// entity. A command from a character not in this map is answered
// WORLD_NOT_IN_MAP when it carries a request_id; move intents are dropped.
func (s *Scene) Command(t zone.Tick, cmd *port.Command) {
	s.begin(t)
	e, ok := s.ents.ByCharacter(cmd.Character)
	if !ok {
		s.notInMap(t, cmd)
		return
	}
	if s.attrDetailCommand(t, cmd, e) || s.handoffRefused(t, cmd, e) || s.staleMapIntent(t, cmd, e) {
		return
	}
	if s.skillCommand(t, cmd, e) || s.autoCommand(t, cmd, e) || s.lifeCommand(t, cmd, e) || s.pickupCommand(t, cmd, e) ||
		s.assetCommand(t, cmd, e) ||
		s.npcCommand(t, cmd, e) || s.recallCommand(t, cmd, e) || s.teleportListCommand(t, cmd, e) ||
		s.shopViewCommand(t, cmd, e) || s.sellPreviewCommand(t, cmd, e) || s.compareCommand(t, cmd, e) || s.tutorialCommand(t, cmd, e) ||
		s.interactCommand(t, cmd, e) {
		return
	}
	rep := MoveReport{Character: cmd.Character, Entity: e.ID}
	switch p := cmd.Envelope.GetPayload().(type) {
	case *pb.Envelope_MoveIntent:
		in := p.MoveIntent
		if in.GetMode() == nil {
			return // neither direction nor path: malformed, dropped
		}
		s.moved(t, e)
		turns := intentTurns(e, in)
		rep.Check = s.checkReported(t, cmd, e, in.GetSeq(), in.GetReportedPosition(), turns)
		rep.Result = s.intent(e, in)
		s.catchUp(t, e, rep.Check)
	case *pb.Envelope_MoveStop:
		st := p.MoveStop
		rep.Check = s.checkReported(t, cmd, e, st.GetSeq(), st.GetReportedPosition(), true)
		rep.Result = e.Move.Stop(st.GetSeq(), st.GetFacing().GetAngleMdeg())
	default:
		// A command the world has no handler for is answered, not dropped,
		// so the client need not wait for its timeout (总指挥 2026-12-25).
		s.reply(t, cmd, e, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED)
		return
	}
	s.reports = append(s.reports, rep)
}

// catchUp runs a leg started at an adopted turn point for the time the
// server rewound to reach it, so the authority loses no time, and records
// where that leaves it. Every use is recorded as a light cheat signal
// with the rewound milliseconds, observe only (DEC-2026-130①).
func (s *Scene) catchUp(t zone.Tick, e *entity.Entity, v move.Verdict) {
	if !v.Adopt || v.Rewind <= 0 {
		return
	}
	s.lagCompensated(t, e, v.Rewind)
	e.Move.FastForward(v.Rewind, e.Speed(), s.terrain, e.Lock())
	e.Guard.Record(e.Move.Pos(), e.Move.Clock())
}

// checkReported checks a non-stale intent's reported position and, when
// the guard adopts the client's turn point, starts the motion there.
// Locked entities do not move, so their turn points are not adopted.
func (s *Scene) checkReported(t zone.Tick, cmd *port.Command, e *entity.Entity, seq uint32, at *pb.Vec2, turns bool) move.Verdict {
	if at == nil || e.Move.IsStale(seq) {
		return move.Verdict{}
	}
	v := s.check(t, cmd, e, geom.Pt{X: int64(at.GetXMm()), Y: int64(at.GetYMm())}, turns && e.Lock() == move.Free)
	if v.Adopt {
		e.Move.Rebase(v.To)
	}
	return v
}

// intentTurns reports whether a move intent changes the motion: a new
// direction, or a path whose end differs from the one being walked. A
// path re-sent with the same end (ISS-312) is a plain report.
func intentTurns(e *entity.Entity, in *pb.MoveIntent) bool {
	path := in.GetPath()
	if path == nil {
		return e.Move.Turns(in.GetDirection().GetAngleMdeg())
	}
	wps := path.GetWaypoints()
	if len(wps) == 0 {
		return true
	}
	last := wps[len(wps)-1]
	return !e.Move.FollowsPath(geom.Pt{X: int64(last.GetXMm()), Y: int64(last.GetYMm())})
}

func (s *Scene) intent(e *entity.Entity, in *pb.MoveIntent) move.Result {
	if path := in.GetPath(); path != nil {
		wps := path.GetWaypoints()
		// DEC-2026-129②: over path_max_points the whole intent is refused
		// as malformed. Not an anti-cheat signal until the client's path
		// simplification ships (C line); then count it here.
		if s.cfg.Guard != nil && len(wps) > s.cfg.Guard.PathMaxPoints {
			return e.Move.Refuse(in.GetSeq(), pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION)
		}
		s.wps = s.wps[:0]
		for _, w := range wps {
			s.wps = append(s.wps, geom.Pt{X: int64(w.GetXMm()), Y: int64(w.GetYMm())})
		}
		return e.Move.Path(in.GetSeq(), s.wps, s.terrain, e.Lock())
	}
	return e.Move.Direction(in.GetSeq(), in.GetDirection().GetAngleMdeg(), e.Lock())
}

// Phase implements zone.Stepper. P1-A03 fills the movement phase: every
// entity advances to the tick's time at its authoritative speed, in ID
// order; a checked player's new position joins its recent path (P1-A04).
func (s *Scene) Phase(t zone.Tick, p zone.Phase) {
	s.begin(t)
	switch p {
	case zone.PhaseMovement:
		s.refresh(t)
		s.movement(t)
		s.escortsStep(t)
		s.personalStep(t)
		s.exits(t)
		s.hazards(t)
		s.areaAuras(t)
		s.waystones(t)
		s.tutorialAreas()
	case zone.PhaseTimeline:
		s.timeline(t)
		s.channels(t)
	case zone.PhaseEffects:
		s.effects(t)
	case zone.PhaseAI:
		s.mobs()
	case zone.PhaseDeath:
		s.deaths(t)
		s.handoffsOverdue(int64(t.At))
		s.phantomsExpire(t)
		if s.cfg.Spawner != nil {
			s.cfg.Spawner.Step(t.At, s.ents)
			s.bossWindows(t)
		}
		s.contributionHints(t)
		s.groundTimers(t)
	case zone.PhaseSync:
		s.assetReplies(t)
		s.lockSync(t)
		s.resourceSync(t)
		s.effectSyncAll(t)
		s.groundSync(t)
		s.areaSync(t)
		s.sync(t)
		s.periodicSnapshots(t)
	}
}

// sync updates the views from the positions after every phase that moves
// entities: players observe, everyone can be seen (P1-A06); then it sends
// each player its frame (P1-A07).
func (s *Scene) sync(t zone.Tick) {
	if s.views != nil {
		s.objs = s.objs[:0]
		for _, e := range s.ents.All() {
			s.objs = append(s.objs, aoi.Object{ID: aoi.ID(e.ID), Pos: e.Move.Pos(), Observer: e.Kind == entity.Player,
				Only: aoi.ID(e.OnlyFor), Hide: aoi.ID(e.HiddenFrom)})
		}
		s.changes = s.views.Update(s.objs)
	}
	if s.syncer == nil {
		return
	}
	s.corr = append(s.corr[:0], s.gmCorr...)
	s.gmCorr = s.gmCorr[:0]
	for _, rep := range s.reports {
		if c := s.Correction(rep); c != nil {
			s.corr = append(s.corr, wsync.Correction{Entity: rep.Entity, Msg: c})
		}
	}
	s.syncer.Flush(s.syncTick(t.Seq, t.At, true))
}

func (s *Scene) syncTick(seq uint64, at num.Millis, full bool) wsync.Tick {
	in := wsync.Tick{Seq: seq, At: at, Entities: s.ents}
	if s.views != nil {
		in.Views = s.views
	}
	if full {
		in.Changes, in.Corrections, in.Events, in.Gone = s.changes, s.corr, s.events, s.gone
	}
	return in
}

// Snapshot is player e's full world state as of the latest sync phase
// (P1-A07), for the join reply (P1-A16); nil when the scene does not sync.
// Entities added since that phase are not in its visible list yet.
func (s *Scene) Snapshot(e *entity.Entity, reason pb.SnapshotReason) *pb.WorldSnapshot {
	if s.syncer == nil {
		return nil
	}
	return s.syncer.Snapshot(s.syncTick(s.tick, s.at, false), e, reason)
}

func (s *Scene) movement(t zone.Tick) {
	for _, e := range s.ents.All() {
		e.Move.Step(t.At, e.Speed(), s.terrain, e.Lock())
		if e.Guard.Ready() {
			e.Guard.Record(e.Move.Pos(), t.At)
		}
	}
}
