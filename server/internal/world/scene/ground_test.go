package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// groundRig is the loot rig with ground drops: pickups and expiries handed
// out of the loop are captured instead of committed.
type groundRig struct {
	*castRig
	plans    []lootplan.Plan
	pickups  []scene.PickupRequest
	expiries []lootplan.ExpireRequest
	icons    map[string]string // configured icon_asset_id by template
}

const pickupRangeMM = 3000

func newGroundRig(t testing.TB, opts ...func(*scene.Config)) *groundRig {
	t.Helper()
	bk, b, _ := combatKit(t)
	rules, err := loot.RulesFrom(formalCombat.snap)
	if err != nil {
		t.Fatal(err)
	}
	rules.Monsters = map[string]string{"m101": "rare"}
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	g := &groundRig{icons: rules.Icons}
	rs := testSession
	cfg := scene.Config{MapID: "w01", Region: "qingqiu", Resolver: res, Session: &rs, Respawn: &death.Rules{Restore: 5000},
		Skills:     cast.New(bk, cast.Config{}),
		Loot:       loot.NewBook(loot.NewPlanner(rules), id.NewSequence(1000), 5000),
		SettleKill: func(p lootplan.Plan) { g.plans = append(g.plans, p) },
		Ground: &scene.GroundRules{PickupRange: pickupRangeMM, WarningLead: 30_000, RetryMs: 500,
			Kind: rules.DropKind, Names: rules.Names, Icons: rules.Icons},
		Pickup:     func(q scene.PickupRequest) { g.pickups = append(g.pickups, q) },
		ExpireDrop: func(q lootplan.ExpireRequest) { g.expiries = append(g.expiries, q) }}
	for _, o := range opts {
		o(&cfg)
	}
	g.castRig = newCastRigOn(t, respawnFlat{spots: []mapdata.Spot{nearSpot}}, cast.Config{}, cfg)
	g.dummy.Template = "m101"
	for _, e := range []*entity.Entity{g.pl, g.dummy, g.peer} {
		setStat(e, attr.StatAtkMin, 100)
		setStat(e, attr.StatAtkMax, 100)
		setStat(e, attr.StatCritMult, 15000)
		e.Attrs.SetAnchors(attr.NodeAnchors{Node: 1, K: 100})
	}
	return g
}

func (g *groundRig) killDummy(t *testing.T) {
	t.Helper()
	(&lootRig{castRig: g.castRig}).killDummy(t)
}

// record is a stored drop at the player's feet, owned by the player and
// protected for 10 s from now.
func (g *groundRig) record(dropID int64) lootplan.GroundDropRecord {
	now := int64(g.at())
	p := g.pl.Move.Pos()
	return lootplan.GroundDropRecord{DropID: dropID, DeathEvent: 5, DrawSeq: lootplan.SeqEquipment, Kind: lootplan.RollEquipment,
		ItemID: dropID + 100, TemplateID: "eq_lq_wpn_qm", QualityID: "fan", Amount: 1, MapID: "w01", MapInstance: "w01",
		PosXMM: int32(p.X), PosYMM: int32(p.Y), Owner: lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: 9},
		State: lootplan.StateProtected, ProtectedUntilUnixMs: now + 10_000, ExpiresAtUnixMs: now + 120_000}
}

func (g *groundRig) restore(recs ...lootplan.GroundDropRecord) {
	g.sc.RestoreDrops(zone.Tick{Seq: g.n, At: g.at()}, recs)
	g.tick()
}

// tickAs runs one tick with commands from character c (connection cN).
func (g *groundRig) tickAs(c port.CharacterID, conn port.ConnID, envs ...*pb.Envelope) {
	g.n++
	tk := zone.Tick{Seq: g.n, At: g.at()}
	for _, env := range envs {
		g.sc.Command(tk, &port.Command{Character: c, Conn: conn, Envelope: env, ReceivedUnixMs: int64(tk.At)})
	}
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		g.sc.Phase(tk, p)
	}
}

func pickupEnv(req string, drops ...string) *pb.Envelope {
	return &pb.Envelope{RequestId: req, Payload: &pb.Envelope_PickupRequest{PickupRequest: &pb.PickupRequest{DropIds: drops}}}
}

func groundUpserts(envs []*pb.Envelope) []*pb.GroundDrop {
	var out []*pb.GroundDrop
	for _, u := range updates(envs) {
		for _, ev := range u.GetEvents() {
			if m := ev.GetGroundDropUpsert(); m != nil {
				out = append(out, m)
			}
		}
	}
	return out
}

func groundRemovals(envs []*pb.Envelope) []*pb.GroundDropRemoved {
	var out []*pb.GroundDropRemoved
	for _, u := range updates(envs) {
		for _, ev := range u.GetEvents() {
			if m := ev.GetGroundDropRemoved(); m != nil {
				out = append(out, m)
			}
		}
	}
	return out
}

func assetResults(envs []*pb.Envelope) []*pb.AssetCommandResult {
	var out []*pb.AssetCommandResult
	for _, env := range envs {
		if r := env.GetAssetCommandResult(); r != nil {
			out = append(out, r)
		}
	}
	return out
}

func pickupResult(req, drop string, r pb.AssetResult, code pb.ErrorCode) *pb.AssetCommandResult {
	return &pb.AssetCommandResult{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_PICKUP, Result: r, ErrorCode: code,
		Pickups: []*pb.PickupItemResult{{DropId: drop, Result: r, ErrorCode: code}}}
}

// A committed settlement puts its drops on the ground for the players in
// view with owner tag and expiries, and emits loot.instance.spawned; the
// planned drops were invisible before.
func TestSettledDropsSpawn(t *testing.T) {
	g := newGroundRig(t)
	g.killDummy(t)
	if len(g.plans) != 1 || len(g.plans[0].Drops) == 0 {
		t.Fatalf("plans %d", len(g.plans))
	}
	p := g.plans[0]
	if len(groundUpserts(g.fr.take())) != 0 {
		t.Fatal("planned drops shown before the settlement committed")
	}
	g.sc.KillSettled(zone.Tick{Seq: g.n, At: g.at()}, p.DeathEvent, lootplan.SettleResult{DeathEvent: p.DeathEvent}, nil)
	g.tick()
	envs := g.fr.list
	mine := groundUpserts(g.fr.takeFor("c9"))
	if len(mine) != len(p.Drops) {
		t.Fatalf("%d upserts for %d drops (%d frames)", len(mine), len(p.Drops), len(envs))
	}
	for _, m := range mine {
		if !m.GetOwnedByYou() || m.GetState() != pb.GroundDropState_GROUND_DROP_STATE_PROTECTED ||
			m.GetOwner().GetEntityId() != uint64(g.pl.ID) || m.GetExpiresAtUnixMs() == 0 || m.GetNameKey() == "" {
			t.Fatalf("drop %v", m)
		}
	}
	if got := len(g.ev.named("loot.instance.spawned")); got != len(p.Drops) {
		t.Fatalf("%d spawned events for %d drops", got, len(p.Drops))
	}
	configured := 0
	for _, m := range mine {
		if want := g.icons[m.GetTemplateId()]; m.GetIconAssetId() != want {
			t.Fatalf("drop %s icon %q, want configured %q", m.GetTemplateId(), m.GetIconAssetId(), want)
		} else if want != "" {
			configured++
		}
	}
	if configured == 0 {
		t.Fatal("no drop template of the settled plan has a configured icon")
	}
}

// A refused settlement cancels its drops: the client never sees them.
func TestRefusedSettlementShowsNothing(t *testing.T) {
	g := newGroundRig(t)
	g.killDummy(t)
	p := g.plans[0]
	g.sc.KillSettled(zone.Tick{Seq: g.n, At: g.at()}, p.DeathEvent, lootplan.SettleResult{},
		port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "refused"))
	for range 5 {
		g.tick()
	}
	envs := g.fr.take()
	if len(groundUpserts(envs)) != 0 || len(groundRemovals(envs)) != 0 {
		t.Fatal("a cancelled drop reached the client")
	}
}

// A settlement replayed after the drop was picked does not respawn it.
func TestReplayedSettlementKeepsClosedDrops(t *testing.T) {
	g := newGroundRig(t)
	g.killDummy(t)
	p := g.plans[0]
	st := make([]lootplan.DropStatus, len(p.Drops))
	for i, d := range p.Drops {
		st[i] = lootplan.DropStatus{DropID: d.DropID, ItemID: d.Item.ID, State: lootplan.StatePicked}
	}
	g.sc.KillSettled(zone.Tick{Seq: g.n, At: g.at()}, p.DeathEvent,
		lootplan.SettleResult{DeathEvent: p.DeathEvent, Replayed: true, Drops: st}, nil)
	g.tick()
	if len(groundUpserts(g.fr.take())) != 0 {
		t.Fatal("a picked drop respawned on a replay")
	}
}

// The snapshot carries the visible drops and the configured pickup range.
func TestSnapshotCarriesDropsAndPickupRange(t *testing.T) {
	g := newGroundRig(t)
	g.restore(g.record(11))
	snap := g.sc.Snapshot(g.pl, pb.SnapshotReason_SNAPSHOT_REASON_ENTER)
	if snap.GetPickupRangeMm() != pickupRangeMM || len(snap.GetGroundDrops()) != 1 || snap.GetGroundDrops()[0].GetDropId() != "11" {
		t.Fatalf("snapshot range %d drops %v", snap.GetPickupRangeMm(), snap.GetGroundDrops())
	}
}

// The loop prechecks every drop: state (unknown), distance, protection and
// the player's state (dead, channelling); refused drops never reach the
// kernel and are answered at once, in the request's order.
func TestPickupPrecheck(t *testing.T) {
	g := newGroundRig(t)
	far := g.record(12)
	far.PosXMM += 3001
	g.restore(g.record(11), far)
	g.fr.take()
	g.tick(pickupEnv("r1", "12", "999", "11", "11"))
	if len(g.pickups) != 1 || len(g.pickups[0].Drops) != 1 || g.pickups[0].Drops[0] != 11 || g.pickups[0].RequestID != "r1" {
		t.Fatalf("forwarded %+v", g.pickups)
	}
	// the peer is 5 m away and not the owner
	g.tickAs(8, "c8", pickupEnv("r2", "11"))
	res := assetResults(g.fr.takeFor("c8"))
	if len(res) != 1 || res[0].GetPickups()[0].GetErrorCode() != pb.ErrorCode_ERROR_CODE_LOOT_OUT_OF_RANGE {
		t.Fatalf("peer result %v", res)
	}
	g.peer.Move.Place(g.pl.Move.Pos())
	g.tickAs(8, "c8", pickupEnv("r3", "12"))
	res = assetResults(g.fr.takeFor("c8"))
	if len(res) != 1 || res[0].GetResult() != pb.AssetResult_ASSET_RESULT_REJECTED {
		t.Fatalf("peer far result %v", res)
	}

	g2 := newGroundRig(t)
	g2.restore(g2.record(11))
	g2.peer.Move.Place(g2.pl.Move.Pos())
	g2.fr.take()
	g2.tickAs(8, "c8", pickupEnv("r4", "11"))
	res = assetResults(g2.fr.takeFor("c8"))
	if len(res) != 1 || res[0].GetPickups()[0].GetErrorCode() != pb.ErrorCode_ERROR_CODE_LOOT_PROTECTED || len(g2.pickups) != 0 {
		t.Fatalf("stranger in the protection window: %v", res)
	}
	g2.pl.Channel.ID = 1
	g2.tick(pickupEnv("r5", "11"))
	res = assetResults(g2.fr.takeFor("c9"))
	if len(res) != 1 || res[0].GetErrorCode() != pb.ErrorCode_ERROR_CODE_WORLD_CHANNELING {
		t.Fatalf("channelling: %v", res)
	}
	g2.pl.Channel.ID, g2.pl.Alive = 0, false
	g2.tick(pickupEnv("r6", "11"))
	res = assetResults(g2.fr.takeFor("c9"))
	if len(res) != 1 || res[0].GetErrorCode() != pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD || len(g2.pickups) != 0 {
		t.Fatalf("dead: %v", res)
	}
}

// After the protection window anyone in range may pick.
func TestPickupAfterProtection(t *testing.T) {
	g := newGroundRig(t)
	g.restore(g.record(11))
	g.peer.Move.Place(g.pl.Move.Pos())
	for range 201 { // 10 s at 50 ms
		g.tick()
	}
	g.tickAs(8, "c8", pickupEnv("r1", "11"))
	if len(g.pickups) != 1 || g.pickups[0].Character != 8 {
		t.Fatalf("public drop not forwarded: %+v", g.pickups)
	}
}

// Two players in the same tick: only one pickup reaches the kernel; the
// other is told to retry, and its retry after the first won is answered by
// the kernel (taken) — ITEM-001.
func TestTwoPickupsSameTick(t *testing.T) {
	g := newGroundRig(t)
	rec := g.record(11)
	rec.State, rec.ProtectedUntilUnixMs, rec.Owner = lootplan.StatePublic, 0, lootplan.Owner{Kind: lootplan.OwnerNone}
	g.restore(rec)
	g.peer.Move.Place(g.pl.Move.Pos())
	g.fr.take()
	g.n++
	tk := zone.Tick{Seq: g.n, At: g.at()}
	g.sc.Command(tk, &port.Command{Character: 9, Conn: "c9", Envelope: pickupEnv("a", "11")})
	g.sc.Command(tk, &port.Command{Character: 8, Conn: "c8", Envelope: pickupEnv("b", "11")})
	if len(g.pickups) != 1 || g.pickups[0].Character != 9 {
		t.Fatalf("forwarded %+v", g.pickups)
	}
	res := assetResults(g.fr.takeFor("c8"))
	if len(res) != 1 || res[0].GetPickups()[0].GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE {
		t.Fatalf("second picker %v", res)
	}
	g.sc.PickupDone(tk, g.pickups[0], []scene.PickupOutcome{{DropID: 11,
		Result: pickupResult("a", "11", pb.AssetResult_ASSET_RESULT_SUCCESS, 0)}})
	g.tick()
	envs := g.fr.list
	if rm := groundRemovals(envs); len(rm) == 0 || rm[0].GetReason() != pb.GroundDropRemoveReason_GROUND_DROP_REMOVE_REASON_PICKED {
		t.Fatalf("removal %v", rm)
	}
	if res := assetResults(g.fr.takeFor("c9")); len(res) != 1 || res[0].GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS ||
		res[0].GetRequestId() != "a" || len(res[0].GetPickups()) != 1 {
		t.Fatalf("winner result %v", res)
	}
	// the loser retries: the drop is a tombstone, the kernel answers
	g.tickAs(8, "c8", pickupEnv("b", "11"))
	if len(g.pickups) != 2 || g.pickups[1].Character != 8 {
		t.Fatalf("retry of a picked drop not handed to the kernel: %+v", g.pickups)
	}
}

// Bag full: the pickup is refused, the drop stays on the ground until its
// normal expiry (no mail, no pending claim).
func TestBagFullKeepsDrop(t *testing.T) {
	g := newGroundRig(t)
	g.restore(g.record(11))
	g.fr.take()
	g.tick(pickupEnv("r1", "11"))
	g.sc.PickupDone(zone.Tick{Seq: g.n, At: g.at()}, g.pickups[0], []scene.PickupOutcome{{DropID: 11,
		Result: pickupResult("r1", "11", pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_BAG_FULL)}})
	g.tick()
	envs := g.fr.take()
	if len(groundRemovals(envs)) != 0 {
		t.Fatal("bag full removed the drop")
	}
	if res := assetResults(envs); len(res) != 1 || res[0].GetPickups()[0].GetErrorCode() != pb.ErrorCode_ERROR_CODE_BAG_FULL {
		t.Fatalf("result %v", res)
	}
	g.tick(pickupEnv("r2", "11"))
	if len(g.pickups) != 2 {
		t.Fatal("drop not pickable again after bag full")
	}
}

// The same request resent after its response was lost is handed to the
// kernel again with the same request ID (the kernel answers "picked" and
// the owner summary); the drop is not put back.
func TestResentPickupAfterLostResponse(t *testing.T) {
	g := newGroundRig(t)
	g.restore(g.record(11))
	g.tick(pickupEnv("r1", "11"))
	g.sc.PickupDone(zone.Tick{Seq: g.n, At: g.at()}, g.pickups[0], []scene.PickupOutcome{{DropID: 11,
		Result: pickupResult("r1", "11", pb.AssetResult_ASSET_RESULT_SUCCESS, 0)}})
	g.tick()
	g.fr.take()
	g.tick(pickupEnv("r1", "11"))
	if len(g.pickups) != 2 || g.pickups[1].RequestID != "r1" || g.pickups[1].Drops[0] != 11 {
		t.Fatalf("resend %+v", g.pickups)
	}
	again := pickupResult("r1", "11", pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED)
	again.Views = &pb.AssetViewSync{}
	g.sc.PickupDone(zone.Tick{Seq: g.n, At: g.at()}, g.pickups[1], []scene.PickupOutcome{{DropID: 11, Result: again}})
	g.tick()
	envs := g.fr.take()
	if len(groundUpserts(envs)) != 0 {
		t.Fatal("picked drop shown again")
	}
	if res := assetResults(envs); len(res) != 1 || res[0].GetPickups()[0].GetErrorCode() != pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED {
		t.Fatalf("resend result %v", res)
	}
}

// Expiry: the loop asks the kernel once at the ground expiry; EXPIRED
// removes the drop as expired, PICKED (a pickup won the race) as picked —
// only one branch. Equipment and material drops each by their own expiry.
func TestExpiryBranches(t *testing.T) {
	g := newGroundRig(t)
	eq := g.record(11)
	mat := g.record(12)
	mat.Kind, mat.TemplateID, mat.QualityID = lootplan.RollMaterial, "mat_ref_lq", ""
	mat.ExpiresAtUnixMs = eq.ExpiresAtUnixMs - 60_000
	g.restore(eq, mat)
	for int64(g.at()) < mat.ExpiresAtUnixMs {
		g.tick()
	}
	if len(g.expiries) != 1 || g.expiries[0].DropID != 12 || g.expiries[0].ExpiresAtUnixMs != mat.ExpiresAtUnixMs {
		t.Fatalf("expiries %+v", g.expiries)
	}
	g.tick()
	if len(g.expiries) != 1 {
		t.Fatal("expiry asked twice")
	}
	g.fr.take()
	g.sc.DropExpired(zone.Tick{Seq: g.n, At: g.at()}, 12, lootplan.ExpireResult{DropID: 12, State: lootplan.StateExpired}, nil)
	g.tick()
	if rm := groundRemovals(g.fr.takeFor("c9")); len(rm) != 1 || rm[0].GetReason() != pb.GroundDropRemoveReason_GROUND_DROP_REMOVE_REASON_EXPIRED {
		t.Fatalf("expired removal %v", rm)
	}
	for int64(g.at()) < eq.ExpiresAtUnixMs {
		g.tick()
	}
	g.sc.DropExpired(zone.Tick{Seq: g.n, At: g.at()}, 11, lootplan.ExpireResult{DropID: 11, State: lootplan.StatePicked}, nil)
	g.tick()
	if rm := groundRemovals(g.fr.takeFor("c9")); len(rm) != 1 || rm[0].GetReason() != pb.GroundDropRemoveReason_GROUND_DROP_REMOVE_REASON_PICKED {
		t.Fatalf("picked-first removal %v", rm)
	}
}

// Restart: the live drops come back from the database; one already past
// its expiry goes straight to the expiry.
func TestRestoreExpiresOverdueDrops(t *testing.T) {
	g := newGroundRig(t)
	live := g.record(11)
	over := g.record(12)
	over.State, over.ProtectedUntilUnixMs = lootplan.StatePublic, 0
	over.Owner = lootplan.Owner{Kind: lootplan.OwnerNone}
	over.ExpiresAtUnixMs = int64(g.at()) - 1
	g.fr.take()
	g.restore(live, over)
	if len(g.expiries) != 1 || g.expiries[0].DropID != 12 {
		t.Fatalf("overdue drop not expired: %+v", g.expiries)
	}
	if up := groundUpserts(g.fr.takeFor("c9")); len(up) == 0 || up[0].GetDropId() != "11" {
		t.Fatalf("restored drop not shown: %v", up)
	}
}
