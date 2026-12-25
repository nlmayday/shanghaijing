package world

import (
	"context"
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Private test range instances (P1-A19, TR-01, TR-02, TR-22).

const (
	char2     port.CharacterID = 702
	rangeIdle                  = 10 * time.Second
)

var gmB = port.GMCaller{SessionID: "gm-b", Operator: "op2"}

// w01 places outside the camp's safe zone.
var (
	w01P0 = &pb.Vec2{XMm: 78_000, YMm: 60_000}
	w01P1 = &pb.Vec2{XMm: 79_000, YMm: 61_000}
	inRng = &pb.Vec2{XMm: 50_000, YMm: 50_000}
)

// newRangeHarness is a dev-build harness (debug on, range idle 10 s) with
// character 701 in w01 at w01P0.
func newRangeHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, clk: newFakeClock(), store: newMemStore(), dl: &frames{}, ev: &events{},
		rt: formalRuntime(t, Options{DebugUnlock: true, RangeIdle: rangeIdle})}
	h.s = h.service()
	if _, err := h.join(char, "c1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.teleport(gmA, char, "", w01P0); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *harness) openRange(by port.GMCaller, mapID string) (*pb.OpenRangeResponse, error) {
	return await(h, func() (*pb.OpenRangeResponse, error) {
		return h.s.OpenRange(context.Background(), by, &pb.OpenRangeRequest{MapId: mapID})
	})
}

func (h *harness) closeRange(by port.GMCaller, id string) error {
	_, err := await(h, func() (*pb.CloseRangeResponse, error) {
		return h.s.CloseRange(context.Background(), by, &pb.CloseRangeRequest{MapInstanceId: id})
	})
	return err
}

func (h *harness) teleport(by port.GMCaller, c port.CharacterID, inst string, at *pb.Vec2) (*pb.TeleportResponse, error) {
	return await(h, func() (*pb.TeleportResponse, error) {
		return h.s.Teleport(context.Background(), by, &pb.TeleportRequest{Target: charTarget(c), MapInstanceId: inst, Position: at})
	})
}

func (h *harness) mustRange(by port.GMCaller) string {
	h.t.Helper()
	res, err := h.openRange(by, "")
	if err != nil {
		h.t.Fatal(err)
	}
	return res.GetMapInstanceId()
}

// onInstance runs fn on instance id's loop with its scene.
func (h *harness) onInstance(id string, fn func(zone.Tick, *scene.Scene)) {
	h.t.Helper()
	h.s.rmu.RLock()
	in, ok := h.s.byID[port.MapInstanceID(id)]
	h.s.rmu.RUnlock()
	if !ok {
		h.t.Fatalf("instance %s does not run", id)
	}
	done := make(chan struct{})
	if err := in.z.Exec(func(t zone.Tick) { fn(t, in.sc); close(done) }); err != nil {
		h.t.Fatal(err)
	}
	for {
		select {
		case <-done:
			return
		default:
			h.step()
		}
	}
}

// where is the instance character c is in.
func (h *harness) where(c port.CharacterID) string {
	h.t.Helper()
	in, _, err := h.s.ResolveTarget(context.Background(), gmA, charTarget(c))
	if err != nil {
		h.t.Fatal(err)
	}
	return in
}

// mapChange is the latest MAP_CHANGE snapshot sent to conn, nil if none.
func (h *harness) mapChange(conn port.ConnID) *pb.WorldSnapshot {
	var got *pb.WorldSnapshot
	for _, f := range h.dl.take(conn) {
		if s := f.GetWorldSnapshot(); s != nil && s.GetReason() == pb.SnapshotReason_SNAPSHOT_REASON_MAP_CHANGE {
			got = s
		}
	}
	return got
}

// Only a GM session of a debug build opens a range; an unknown map is
// GM_CONFIG_ID_UNKNOWN; the reply names the instance and its absolute idle
// expiry, and a session's second open returns the range it has.
func TestRangeOpen(t *testing.T) {
	h := newRangeHarness(t)
	if _, err := h.openRange(port.GMCaller{}, ""); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("no session: %v", err)
	}
	if _, err := h.openRange(gmA, "nope"); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN {
		t.Fatalf("unknown map: %v", err)
	}
	now := h.clk.Now()
	res, err := h.openRange(gmA, "")
	if err != nil || res.GetMapInstanceId() == "" || res.GetMapInstanceId() == "w01#1" {
		t.Fatalf("open %v %v", res, err)
	}
	if exp := res.GetIdleExpireUnixMs(); exp < now.Add(rangeIdle).UnixMilli() || exp > h.clk.Now().Add(rangeIdle).UnixMilli() {
		t.Fatalf("idle expiry %d, opened at %d", exp, now.UnixMilli())
	}
	again, err := h.openRange(gmA, "")
	if err != nil || again.GetMapInstanceId() != res.GetMapInstanceId() {
		t.Fatalf("second open %v %v", again, err)
	}
	geo, err := h.openRange(gmB, "w01")
	if err != nil || geo.GetMapInstanceId() == res.GetMapInstanceId() {
		t.Fatalf("w01 geometry range %v %v", geo, err)
	}
	h.onInstance(geo.GetMapInstanceId(), func(_ zone.Tick, sc *scene.Scene) {
		if n := len(sc.Entities().All()); n != 0 || !sc.TestRange() {
			t.Errorf("w01 range: %d entities, test range %v", n, sc.TestRange())
		}
	})

	formalH := newHarness(t, newMemStore(), epoch)
	if _, err := formalH.openRange(gmA, ""); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_DEBUG_DISABLED {
		t.Fatalf("formal build: %v", err)
	}
}

// Two sessions' ranges are separate loops: their characters do not see
// each other, a hit in one changes nothing in the other, and nobody
// enters a range of another session.
func TestRangeIsolation(t *testing.T) {
	h := newRangeHarness(t)
	if _, err := h.join(char2, "c2"); err != nil {
		t.Fatal(err)
	}
	ra, rb := h.mustRange(gmA), h.mustRange(gmB)
	if _, err := h.teleport(gmB, char2, ra, inRng); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("gm-b into gm-a's range: %v", err)
	}
	h.dl.take("c1")
	if res, err := h.teleport(gmA, char, ra, inRng); err != nil || res.GetMapInstanceId() != ra || res.GetPosition().GetXMm() != inRng.GetXMm() {
		t.Fatalf("enter range a: %v %v", res, err)
	}
	if _, err := h.teleport(gmB, char2, rb, inRng); err != nil {
		t.Fatal(err)
	}
	h.steps(3)
	if snap := h.mapChange("c1"); snap == nil || snap.GetMapInstanceId() != ra || snap.GetSelf() == nil {
		t.Fatalf("map change snapshot %v", snap)
	}
	if h.where(char) != ra || h.where(char2) != rb {
		t.Fatalf("in %s and %s", h.where(char), h.where(char2))
	}
	if _, err := await(h, func() (*pb.SpawnMonsterResponse, error) {
		return h.s.SpawnMonster(context.Background(), gmB, &pb.SpawnMonsterRequest{MapInstanceId: ra, TemplateId: "m101", Count: 1, Position: inRng})
	}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("gm-b spawning in gm-a's range: %v", err)
	}
	if _, err := await(h, func() (*pb.ClearCooldownsResponse, error) {
		return h.s.ClearCooldowns(context.Background(), gmB, &pb.ClearCooldownsRequest{Target: charTarget(char)})
	}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("gm-b acting on a character in gm-a's range: %v", err)
	}
	if err := h.s.SubscribeCombatLog(context.Background(), gmB, &pb.SubscribeCombatLogRequest{MapInstanceId: ra},
		func(*pb.SubscribeCombatLogResponse) error { return nil }); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("gm-b watching gm-a's range: %v", err)
	}
	dummies := map[string]uint64{}
	for by, id := range map[port.GMCaller]string{gmA: ra, gmB: rb} {
		d, err := await(h, func() (*pb.PlaceDummyResponse, error) {
			return h.s.PlaceDummy(context.Background(), by, &pb.PlaceDummyRequest{MapInstanceId: id,
				Position: &pb.Vec2{XMm: inRng.GetXMm() + 1000, YMm: inRng.GetYMm()}, HpMax: 50_000})
		})
		if err != nil {
			t.Fatal(err)
		}
		dummies[id] = d.GetEntityId()
	}
	h.steps(3)
	for id, other := range map[string]port.CharacterID{ra: char2, rb: char} {
		h.onInstance(id, func(_ zone.Tick, sc *scene.Scene) {
			if _, ok := sc.Entities().ByCharacter(other); ok {
				t.Errorf("character %d inside %s", other, id)
			}
			players := 0
			for _, e := range sc.Entities().All() {
				if e.Kind == entity.Player {
					players++
				}
			}
			if players != 1 {
				t.Errorf("%s holds %d players", id, players)
			}
		})
	}
	env := &pb.Envelope{RequestId: "s1", Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{
		CastSeq: 1, SkillId: "qmj_a0", TargetEntityId: dummies[ra], Facing: &pb.Direction{}}}}
	if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: env}); err != nil {
		t.Fatal(err)
	}
	h.steps(20)
	h.onInstance(ra, func(_ zone.Tick, sc *scene.Scene) {
		if d, _ := sc.Entities().Get(entity.ID(dummies[ra])); d.Combat.HP >= 50_000 {
			t.Errorf("range a dummy untouched: HP %d", d.Combat.HP)
		}
	})
	h.onInstance(rb, func(_ zone.Tick, sc *scene.Scene) {
		if d, _ := sc.Entities().Get(entity.ID(dummies[rb])); d.Combat.HP != 50_000 {
			t.Errorf("range b dummy hit from range a: HP %d", d.Combat.HP)
		}
	})
}

// A range holds dummies and any monster template; a kill there grants
// nothing (no store write, no loot, item or progress event) and everything
// it emits carries the test mark.
func TestRangeKillGrantsNothing(t *testing.T) {
	h := newRangeHarness(t)
	ra := h.mustRange(gmA)
	if _, err := h.teleport(gmA, char, ra, inRng); err != nil {
		t.Fatal(err)
	}
	saves := len(h.store.saves)
	marked := len(h.ev.got)
	mob, err := await(h, func() (*pb.SpawnMonsterResponse, error) {
		return h.s.SpawnMonster(context.Background(), gmA, &pb.SpawnMonsterRequest{MapInstanceId: ra, TemplateId: "m101", Count: 1,
			Position: &pb.Vec2{XMm: inRng.GetXMm() + 1000, YMm: inRng.GetYMm()}})
	})
	if err != nil || len(mob.GetEntityIds()) != 1 {
		t.Fatalf("spawn %v %v", mob, err)
	}
	id := mob.GetEntityIds()[0]
	h.onInstance(ra, func(_ zone.Tick, sc *scene.Scene) {
		m, ok := sc.Entities().Get(entity.ID(id))
		if !ok || m.Template != "m101" {
			t.Fatalf("monster %+v", m)
		}
		m.Combat.HP = 1
	})
	env := &pb.Envelope{RequestId: "s1", Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{
		CastSeq: 1, SkillId: "qmj_a0", TargetEntityId: id, Facing: &pb.Direction{}}}}
	if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: env}); err != nil {
		t.Fatal(err)
	}
	h.steps(20)
	h.onInstance(ra, func(_ zone.Tick, sc *scene.Scene) {
		if _, ok := sc.Entities().Get(entity.ID(id)); ok {
			t.Error("monster not killed")
		}
	})
	if n := len(h.store.saves); n != saves {
		t.Fatalf("%d store writes from the range", n-saves)
	}
	h.ev.mu.Lock()
	defer h.ev.mu.Unlock()
	if len(h.ev.got) == marked {
		t.Fatal("the kill emitted nothing")
	}
	for _, ev := range h.ev.got[marked:] {
		if !ev.TestMarked {
			t.Errorf("unmarked %s", ev.Name)
		}
		for _, p := range []string{"loot.", "item.", "asset.", "progress.", "realm.", "economy."} {
			if strings.HasPrefix(ev.Name, p) {
				t.Errorf("reward event %s", ev.Name)
			}
		}
	}
}

// A dummy can strike back and walk (the m101 attack and speed), or stand
// still and never strike (P1-A13 dummy).
func TestRangeDummyOptions(t *testing.T) {
	h := newRangeHarness(t)
	ra := h.mustRange(gmA)
	place := func(back, moves bool) uint64 {
		d, err := await(h, func() (*pb.PlaceDummyResponse, error) {
			return h.s.PlaceDummy(context.Background(), gmA, &pb.PlaceDummyRequest{MapInstanceId: ra, Position: inRng,
				HpMax: 9000, Defense: 33, FightsBack: back, Moves: moves})
		})
		if err != nil {
			t.Fatal(err)
		}
		return d.GetEntityId()
	}
	still, both, walker := place(false, false), place(true, true), place(false, true)
	h.onInstance(ra, func(_ zone.Tick, sc *scene.Scene) {
		get := func(id uint64) *entity.Entity { e, _ := sc.Entities().Get(entity.ID(id)); return e }
		s, b, w := get(still), get(both), get(walker)
		for _, e := range []*entity.Entity{s, b, w} {
			hp, _ := e.Stats.Get(attr.StatHPMax)
			def, _ := e.Stats.Get(attr.StatDef)
			if hp != 9000 || e.Combat.HP != 9000 || def != 33 || e.GMDebug != "gm-a" {
				t.Errorf("dummy %d: HP %d/%d DEF %d gm %q", e.ID, e.Combat.HP, hp, def, e.GMDebug)
			}
		}
		if s.Kind != entity.Dummy || s.Speed() != 0 || len(s.Mob.Skills) != 0 {
			t.Errorf("still dummy %+v", s)
		}
		if b.Kind != entity.Monster || len(b.Mob.Skills) == 0 || b.Speed() <= 0 {
			t.Errorf("fighting walker kind %d skills %v speed %d", b.Kind, b.Mob.Skills, b.Speed())
		}
		if len(w.Mob.Skills) != 0 || w.Speed() <= 0 {
			t.Errorf("walker skills %v speed %d", w.Mob.Skills, w.Speed())
		}
	})
}

// Leaving rules: back out of a range the character has its state from
// before it entered (HP, MP, cooldowns) at the asked place; a logout
// inside saves the return point, never the range.
func TestRangeLeaveRules(t *testing.T) {
	h := newRangeHarness(t)
	ra := h.mustRange(gmA)
	var hp0 int64
	h.onLoop(char, func(tk zone.Tick) {
		p := h.player()
		p.Combat.LastCombat = tk.At // just fought: no HP regen pulse moves hp0 (ISS-258)
		hp0 = p.Combat.HP
	})
	if _, err := h.teleport(gmA, char, ra, inRng); err != nil {
		t.Fatal(err)
	}
	if row, ok := h.store.row(char); !ok || row.Map != "w01" || row.PosXMM != w01P0.GetXMm() {
		t.Fatalf("entry save %+v %v", row, ok)
	}
	h.onInstance(ra, func(tk zone.Tick, sc *scene.Scene) {
		e, _ := sc.Entities().ByCharacter(char)
		e.Combat.HP = 1
		e.Combat.SetCooldown(entity.Cooldown{Skill: "qmj_a1", ReadyAt: tk.At + 60_000, Total: 60_000})
	})
	h.dl.take("c1")
	if res, err := h.teleport(gmA, char, "w01#1", w01P1); err != nil || res.GetMapInstanceId() != "w01#1" {
		t.Fatalf("back to w01: %v %v", res, err)
	}
	h.steps(2)
	if snap := h.mapChange("c1"); snap == nil || snap.GetMapInstanceId() != "w01#1" {
		t.Fatalf("map change %v", snap)
	}
	h.onLoop(char, func(zone.Tick) {
		e := h.player()
		if e.Combat.HP != hp0 || len(e.Combat.Cooldowns) != 0 || e.Move.Pos().X != int64(w01P1.GetXMm()) {
			t.Errorf("back in w01 HP %d (was %d) cooldowns %v at %v", e.Combat.HP, hp0, e.Combat.Cooldowns, e.Move.Pos())
		}
	})

	if _, err := h.teleport(gmA, char, ra, inRng); err != nil {
		t.Fatal(err)
	}
	if _, err := h.leave(char, "c1", port.LeaveLogout); err != nil {
		t.Fatal(err)
	}
	row, _ := h.store.row(char)
	if row.Map != "w01" || row.PosXMM != w01P1.GetXMm() || row.PosYMM != w01P1.GetYMm() || row.HP != hp0 {
		t.Fatalf("logout in range saved %+v", row)
	}
	if _, err := h.join(char, "c1"); err != nil || h.where(char) != "w01#1" {
		t.Fatalf("rejoin in %s: %v", h.where(char), err)
	}
}

// Closing a range is its owner's, on a range only; the characters inside
// go back to their return points; an idle range closes after the
// configured idle time, which every GM command on it pushes back; ending
// the GM session closes its ranges.
func TestRangeCloseAndIdle(t *testing.T) {
	h := newRangeHarness(t)
	ra := h.mustRange(gmA)
	if err := h.closeRange(gmB, ra); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Fatalf("other session: %v", err)
	}
	if err := h.closeRange(gmA, "w01#1"); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_GM_RANGE_ONLY {
		t.Fatalf("open map: %v", err)
	}
	if err := h.closeRange(gmA, "nope#9"); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := h.teleport(gmA, char, ra, inRng); err != nil {
		t.Fatal(err)
	}
	sweep := func() {
		if _, err := await(h, func() (struct{}, error) { h.s.SweepRanges(context.Background()); return struct{}{}, nil }); err != nil {
			t.Fatal(err)
		}
	}
	h.clk.Advance(rangeIdle * 6 / 10)
	sweep()
	if h.where(char) != ra {
		t.Fatal("range closed before its idle time")
	}
	if _, err := await(h, func() (*pb.ClearCooldownsResponse, error) {
		return h.s.ClearCooldowns(context.Background(), gmA, &pb.ClearCooldownsRequest{Target: charTarget(char)})
	}); err != nil {
		t.Fatal(err)
	}
	h.clk.Advance(rangeIdle * 6 / 10)
	sweep()
	if h.where(char) != ra {
		t.Fatal("a GM command did not push the idle time back")
	}
	h.dl.take("c1")
	h.clk.Advance(rangeIdle)
	sweep()
	if h.where(char) != "w01#1" {
		t.Fatalf("after idle close in %s", h.where(char))
	}
	h.steps(2)
	if snap := h.mapChange("c1"); snap == nil || snap.GetMapInstanceId() != "w01#1" {
		t.Fatalf("map change %v", snap)
	}
	h.onLoop(char, func(zone.Tick) {
		if p := h.player().Move.Pos(); p.X != int64(w01P0.GetXMm()) || p.Y != int64(w01P0.GetYMm()) {
			t.Errorf("returned to %v", p)
		}
	})
	if _, err := await(h, func() (*pb.PlaceDummyResponse, error) {
		return h.s.PlaceDummy(context.Background(), gmA, &pb.PlaceDummyRequest{MapInstanceId: ra, Position: inRng, HpMax: 10})
	}); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE {
		t.Fatalf("closed range still answers: %v", err)
	}

	rb := h.mustRange(gmA)
	if rb == ra {
		t.Fatal("a closed range's ID was reused")
	}
	if _, err := h.teleport(gmA, char, rb, inRng); err != nil {
		t.Fatal(err)
	}
	if err := h.closeRange(gmA, rb); err != nil || h.where(char) != "w01#1" {
		t.Fatalf("close: %v, in %s", err, h.where(char))
	}
	rc := h.mustRange(gmA)
	if _, err := h.teleport(gmA, char, rc, inRng); err != nil {
		t.Fatal(err)
	}
	if err := h.endSession(gmA); err != nil || h.where(char) != "w01#1" {
		t.Fatalf("session end: %v, in %s", err, h.where(char))
	}
	if err := h.closeRange(gmA, rc); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE {
		t.Fatalf("range of an ended session: %v", err)
	}
}
