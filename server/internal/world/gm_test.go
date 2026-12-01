package world

import (
	"context"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

var gmA = port.GMCaller{SessionID: "gm-a", Operator: "op"}

// newGMHarness is a harness whose runtime allows debug unlocks (dev
// build) with character 701 in w01.
func newGMHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{},
		rt: formalRuntime(t, Options{DebugUnlock: true})}
	h.s = h.service()
	if _, err := h.join(char, "c1"); err != nil {
		t.Fatal(err)
	}
	return h
}

func charTarget(c port.CharacterID) *pb.GmTarget {
	return &pb.GmTarget{Target: &pb.GmTarget_CharacterId{CharacterId: strconv.FormatInt(int64(c), 10)}}
}

func entityTarget(id uint64) *pb.GmTarget {
	return &pb.GmTarget{Target: &pb.GmTarget_Entity{Entity: &pb.GmEntityInInstance{MapInstanceId: "w01#1", EntityId: id}}}
}

func (h *harness) player() *entity.Entity {
	e, ok := h.s.instances["w01"].sc.Entities().ByCharacter(char)
	if !ok {
		h.t.Fatal("player not in map")
	}
	return e
}

// Teleport goes through scene.Place (no budget charge) and tells the
// player with a TELEPORT correction; an unstandable destination is
// GM_DESTINATION_BLOCKED.
func TestGMTeleport(t *testing.T) {
	h := newGMHarness(t)
	res, err := await(h, func() (*pb.TeleportResponse, error) {
		return h.s.Teleport(context.Background(), gmA, &pb.TeleportRequest{Target: charTarget(char), Position: &pb.Vec2{XMm: 25_000, YMm: 26_000}})
	})
	if err != nil || res.GetPosition().GetXMm() != 25_000 || res.GetMapInstanceId() != "w01#1" {
		t.Fatalf("teleport %v %v", res, err)
	}
	h.steps(2)
	found := false
	for _, f := range h.dl.take("c1") {
		if c := f.GetWorldTickUpdate().GetCorrection(); c != nil && c.GetReason() == pb.CorrectionReason_CORRECTION_REASON_TELEPORT && c.GetPosition().GetXMm() == 25_000 {
			found = true
		}
	}
	if !found {
		t.Fatal("no TELEPORT correction sent")
	}
	if _, err := await(h, func() (*pb.TeleportResponse, error) {
		return h.s.Teleport(context.Background(), gmA, &pb.TeleportRequest{Target: charTarget(char), Position: &pb.Vec2{XMm: 2_000_000_000}})
	}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_DESTINATION_BLOCKED {
		t.Fatalf("blocked: %v", err)
	}
}

// Spawning monsters builds them from the template (unknown template:
// GM_CONFIG_ID_UNKNOWN); a dummy gets the asked HP and defense. Both carry
// the GM session's test mark.
func TestGMSpawnAndDummy(t *testing.T) {
	h := newGMHarness(t)
	res, err := await(h, func() (*pb.SpawnMonsterResponse, error) {
		return h.s.SpawnMonster(context.Background(), gmA, &pb.SpawnMonsterRequest{MapInstanceId: "w01#1", TemplateId: "m101", Count: 2,
			Position: &pb.Vec2{XMm: 26_000, YMm: 26_000}, ScatterRadiusMm: 3000})
	})
	if err != nil || len(res.GetEntityIds()) != 2 {
		t.Fatalf("spawn %v %v", res, err)
	}
	dummy, err := await(h, func() (*pb.PlaceDummyResponse, error) {
		return h.s.PlaceDummy(context.Background(), gmA, &pb.PlaceDummyRequest{MapInstanceId: "w01#1", Position: &pb.Vec2{XMm: 25_500, YMm: 25_000},
			HpMax: 5000, Defense: 77})
	})
	if err != nil {
		t.Fatal(err)
	}
	h.onLoop(char, func(zone.Tick) {
		for _, id := range res.GetEntityIds() {
			e, ok := h.s.instances["w01"].sc.Entities().Get(entity.ID(id))
			if !ok || e.Template != "m101" || e.GMDebug != "gm-a" || !e.Alive {
				t.Errorf("spawned %d: %+v", id, e)
			}
		}
		d, ok := h.s.instances["w01"].sc.Entities().Get(entity.ID(dummy.GetEntityId()))
		hp, _ := d.Stats.Get(attr.StatHPMax)
		def, _ := d.Stats.Get(attr.StatDef)
		if !ok || d.Kind != entity.Dummy || hp != 5000 || d.Combat.HP != 5000 || def != 77 || d.GMDebug != "gm-a" {
			t.Errorf("dummy %+v hp %d def %d", d, hp, def)
		}
	})
	if _, err := await(h, func() (*pb.SpawnMonsterResponse, error) {
		return h.s.SpawnMonster(context.Background(), gmA, &pb.SpawnMonsterRequest{MapInstanceId: "w01#1", TemplateId: "nope", Count: 1,
			Position: &pb.Vec2{XMm: 26_000, YMm: 26_000}})
	}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN {
		t.Fatalf("unknown template: %v", err)
	}
}

// SetSpawnTuning (P1-S07) retunes a pool of the instance within the
// configured GM bounds (world_runtime.gm_spawn_tuning_*); one SpawnMonster
// is bounded by gm_spawn_max_count; a formal build refuses both.
func TestGMSetSpawnTuning(t *testing.T) {
	h := newGMHarness(t)
	tune := func(h *harness, pool string, alive, scale uint32) (*pb.SetSpawnTuningResponse, error) {
		return await(h, func() (*pb.SetSpawnTuningResponse, error) {
			return h.s.SetSpawnTuning(context.Background(), gmA, &pb.SetSpawnTuningRequest{MapInstanceId: "w01#1", PoolId: pool,
				AliveLimit: alive, RespawnScaleRatioFp: scale})
		})
	}
	res, err := tune(h, "qingqiu_train_dev", 30, 5000)
	if err != nil || res.GetPoolId() != "qingqiu_train_dev" || res.GetAliveLimit() != 30 || res.GetRespawnScaleRatioFp() != 5000 {
		t.Fatalf("tune %v %v", res, err)
	}
	h.steps(2)
	h.onLoop(char, func(zone.Tick) {
		st, ok := h.s.instances["w01"].sc.Spawner().Stats("qingqiu_train_dev")
		if !ok || st.Alive+st.Pending != 30 {
			t.Errorf("pool after tuning %+v", st)
		}
	})
	for _, c := range []struct {
		pool         string
		alive, scale uint32
		want         pb.ErrorCode
	}{
		{"nope", 5, 0, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN},
		{"qingqiu_train_dev", 61, 0, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE},
		{"qingqiu_train_dev", 0, 400, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE},
		{"qingqiu_train_dev", 0, 100_001, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE},
	} {
		if _, err := tune(h, c.pool, c.alive, c.scale); port.CodeOf(err) != c.want {
			t.Errorf("%s alive %d scale %d: %v, want %v", c.pool, c.alive, c.scale, err, c.want)
		}
	}
	if _, err := await(h, func() (*pb.SpawnMonsterResponse, error) {
		return h.s.SpawnMonster(context.Background(), gmA, &pb.SpawnMonsterRequest{MapInstanceId: "w01#1", TemplateId: "m101", Count: 51,
			Position: &pb.Vec2{XMm: 26_000, YMm: 26_000}})
	}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE {
		t.Fatalf("51 monsters (gm_spawn_max_count 50): %v", err)
	}
	formalH := newHarness(t, newMemStore(), epoch)
	if _, err := tune(formalH, "qingqiu_train_dev", 30, 0); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_DEBUG_DISABLED {
		t.Fatalf("formal build: %v", err)
	}
}

// SetAttributes is the GM attribute provider: the panel is recomputed
// from all sources (never reversed); replace_all with nothing restores the
// original panel; ending the GM session drops it.
func TestGMSetAttributes(t *testing.T) {
	h := newGMHarness(t)
	var base int64
	h.onLoop(char, func(zone.Tick) { base, _ = h.player().Stats.Get(attr.StatDef) })
	res, err := await(h, func() (*pb.SetAttributesResponse, error) {
		return h.s.SetAttributes(context.Background(), gmA, &pb.SetAttributesRequest{Target: charTarget(char),
			Overrides: []*pb.StatEntry{{StatId: string(attr.StatDef), Value: 20}}})
	})
	if err != nil || statOf(res.GetStats(), attr.StatDef) != base+20 || res.GetPanelVersion() == 0 {
		t.Fatalf("set %v %v (base %d)", res, err, base)
	}
	if err := h.endSession(gmA); err != nil {
		t.Fatal(err)
	}
	h.steps(2)
	h.onLoop(char, func(zone.Tick) {
		e := h.player()
		def, _ := e.Stats.Get(attr.StatDef)
		for _, p := range e.Attrs.Providers() {
			if p.ProviderKey() == attrs.GMKey {
				t.Error("GM provider kept after the session ended")
			}
		}
		if def != base || e.GMDebug != "" {
			t.Errorf("after session end DEF %d (base %d) debug %q", def, base, e.GMDebug)
		}
	})
}

func statOf(es []*pb.StatEntry, id attr.StatID) int64 {
	for _, e := range es {
		if e.GetStatId() == string(id) {
			return e.GetValue()
		}
	}
	return -1
}

func (h *harness) endSession(by port.GMCaller) error {
	_, err := await(h, func() (struct{}, error) { return struct{}{}, h.s.EndGMSession(context.Background(), by) })
	return err
}

// ClearCooldowns empties the target's cooldowns and sends CooldownSync.
func TestGMClearCooldowns(t *testing.T) {
	h := newGMHarness(t)
	h.onLoop(char, func(tk zone.Tick) {
		h.player().Combat.SetCooldown(entity.Cooldown{Skill: "qmj_a1", ReadyAt: tk.At + 9000, Total: 9000})
	})
	h.dl.take("c1")
	if _, err := await(h, func() (*pb.ClearCooldownsResponse, error) {
		return h.s.ClearCooldowns(context.Background(), gmA, &pb.ClearCooldownsRequest{Target: charTarget(char)})
	}); err != nil {
		t.Fatal(err)
	}
	h.steps(2)
	h.onLoop(char, func(zone.Tick) {
		if n := len(h.player().Combat.Cooldowns); n != 0 {
			t.Errorf("%d cooldowns left", n)
		}
	})
	sync := false
	for _, f := range h.dl.take("c1") {
		for _, ev := range f.GetWorldTickUpdate().GetEvents() {
			if ev.GetCooldownSync() != nil {
				sync = true
			}
		}
	}
	if !sync {
		t.Fatal("no CooldownSync")
	}
}

// An invincible target still settles and logs every hit (the subscribed
// combat log has the damage, marked as test) but loses no HP.
func TestGMInvincibleStillLogs(t *testing.T) {
	h := newGMHarness(t)
	dummy, err := await(h, func() (*pb.PlaceDummyResponse, error) {
		return h.s.PlaceDummy(context.Background(), gmA, &pb.PlaceDummyRequest{MapInstanceId: "w01#1", Position: &pb.Vec2{XMm: 79_000, YMm: 60_000}, HpMax: 50_000})
	})
	if err != nil {
		t.Fatal(err)
	}
	// Outside the camp's safe zone, next to the dummy.
	if _, err := await(h, func() (*pb.TeleportResponse, error) {
		return h.s.Teleport(context.Background(), gmA, &pb.TeleportRequest{Target: charTarget(char), Position: &pb.Vec2{XMm: 78_000, YMm: 60_000}})
	}); err != nil {
		t.Fatal(err)
	}
	if res, err := await(h, func() (*pb.SetInvincibleResponse, error) {
		return h.s.SetInvincible(context.Background(), gmA, &pb.SetInvincibleRequest{Target: entityTarget(dummy.GetEntityId()), Enabled: true})
	}); err != nil || !res.GetEnabled() {
		t.Fatalf("invincible %v %v", res, err)
	}
	var mu sync.Mutex
	var got []*pb.CombatLogEntry
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	subscribed := make(chan error, 1)
	go func() {
		subscribed <- h.s.SubscribeCombatLog(ctx, gmA, &pb.SubscribeCombatLogRequest{MapInstanceId: "w01#1",
			Filters: []*pb.GmTarget{entityTarget(dummy.GetEntityId())}},
			func(r *pb.SubscribeCombatLogResponse) error {
				mu.Lock()
				defer mu.Unlock()
				got = append(got, r.GetEntries()...)
				return nil
			})
	}()
	// The subscriber registers on its own goroutine; a hit settled before it
	// is registered would never reach it. Wait for the registration itself
	// (bounded by subscribed failing early), not for a guessed amount of time.
	hub := h.s.instances["w01"].logs
	for hub.n.Load() == 0 {
		select {
		case err := <-subscribed:
			t.Fatalf("subscribe ended before registering: %v", err)
		default:
			runtime.Gosched()
		}
	}
	h.steps(20)
	env := &pb.Envelope{RequestId: "s1", Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{
		CastSeq: 1, SkillId: "qmj_a0", TargetEntityId: dummy.GetEntityId(), Facing: &pb.Direction{}}}}
	if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: env}); err != nil {
		t.Fatal(err)
	}
	// The scene settles on h.step (fake clock, synchronous); the entry only
	// has to travel the subscriber's channel, so poll with a generous
	// real-time ceiling that exists solely to fail instead of hang.
	deadline := time.Now().Add(30 * time.Second)
	for {
		h.step()
		runtime.Gosched()
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n > 0 || time.Now().After(deadline) {
			break
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) == 0 || got[0].GetHpDamage() <= 0 || !got[0].GetTestMarked() || got[0].GetTargetEntityId() != dummy.GetEntityId() ||
		got[0].GetSkillId() != "qmj_a0" || got[0].GetConfigHash() == "" {
		t.Fatalf("combat log %v", got)
	}
	h.onLoop(char, func(zone.Tick) {
		d, _ := h.s.instances["w01"].sc.Entities().Get(entity.ID(dummy.GetEntityId()))
		if d.Combat.HP != 50_000 {
			t.Errorf("invincible dummy HP %d", d.Combat.HP)
		}
	})
}

// Unlocks and manual switches live in the GM session only: no session is
// GM_RANGE_ONLY, a formal build GM_DEBUG_DISABLED; ending the session
// restores the persistent loadout.
func TestGMUnlockAndSwitchManual(t *testing.T) {
	h := newGMHarness(t)
	if _, err := await(h, func() (*pb.UnlockSkillsResponse, error) {
		return h.s.UnlockSkills(context.Background(), port.GMCaller{}, &pb.UnlockSkillsRequest{Target: charTarget(char), UnlockAll: true})
	}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_RANGE_ONLY {
		t.Fatalf("no session: %v", err)
	}
	res, err := await(h, func() (*pb.UnlockSkillsResponse, error) {
		return h.s.UnlockSkills(context.Background(), gmA, &pb.UnlockSkillsRequest{Target: charTarget(char), UnlockAll: true})
	})
	if err != nil || len(res.GetUnlockedSkillIds()) < 3 {
		t.Fatalf("unlock %v %v", res, err)
	}
	sw, err := await(h, func() (*pb.SwitchManualResponse, error) {
		return h.s.SwitchManual(context.Background(), gmA, &pb.SwitchManualRequest{Target: charTarget(char), ManualId: "qmj_qing"})
	})
	if err != nil || sw.GetManualId() != "qmj_qing" {
		t.Fatalf("switch %v %v", sw, err)
	}
	if err := h.endSession(gmA); err != nil {
		t.Fatal(err)
	}
	h.onLoop(char, func(zone.Tick) {
		e := h.player()
		if e.Skills.Debug.Open() || e.GMSession || e.Skills.Manual != "qmj_sha" {
			t.Errorf("after session end: %+v gm %v", e.Skills, e.GMSession)
		}
	})
	formalH := newHarness(t, newMemStore(), epoch)
	if _, err := formalH.join(char, "c1"); err != nil {
		t.Fatal(err)
	}
	if _, err := await(formalH, func() (*pb.UnlockSkillsResponse, error) {
		return formalH.s.UnlockSkills(context.Background(), gmA, &pb.UnlockSkillsRequest{Target: charTarget(char), UnlockAll: true})
	}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_DEBUG_DISABLED {
		t.Fatalf("formal build: %v", err)
	}
}

// ResolveTarget maps a character to its instance and entity; an entity
// target passes through; a character in no map is WORLD_NOT_IN_MAP.
func TestGMResolveTarget(t *testing.T) {
	h := newGMHarness(t)
	in, id, err := h.s.ResolveTarget(context.Background(), gmA, charTarget(char))
	if err != nil || in != "w01#1" || id == 0 {
		t.Fatalf("resolve %q %d %v", in, id, err)
	}
	if _, _, err := h.s.ResolveTarget(context.Background(), gmA, charTarget(999)); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
		t.Fatalf("absent: %v", err)
	}
}
