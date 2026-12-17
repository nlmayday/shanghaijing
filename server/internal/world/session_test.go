package world

import (
	"context"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

const char port.CharacterID = 701

// A character with no saved state enters at NEW-CHARACTER-SPAWN-V1's
// spawn point (w01 spawn_qh) with full HP and MP; the join reply carries
// the snapshot and the sync phase never sends a second one; its commands
// are routed; world.session.entered names the spawn point.
func TestJoinNewCharacterAtSpawn(t *testing.T) {
	h := newHarness(t, newMemStore(), epoch)
	res, err := h.join(char, "c1")
	if err != nil {
		t.Fatal(err)
	}
	self := res.Snapshot.GetSelf()
	if res.Instance != "w01#1" || res.Snapshot.GetMapId() != "w01" || self.GetPosition().GetXMm() != 24_000 ||
		self.GetPosition().GetYMm() != 25_000 || self.GetHp() <= 0 || self.GetHp() != self.GetHpMax() ||
		self.GetMp() != self.GetMpMax() || self.GetName() != "青云" {
		t.Fatalf("join %v %v", res.Instance, res.Snapshot)
	}
	if len(self.GetEquippedSkillIds()) == 0 || self.GetBasicAttackSkillId() == "" {
		t.Fatalf("loadout %v", self)
	}
	h.steps(5)
	for _, f := range h.dl.take("c1") {
		if f.GetWorldSnapshot() != nil {
			t.Fatal("second snapshot sent by the sync phase")
		}
	}
	if err := h.s.Deliver(port.Command{Character: char, Conn: "c1", Envelope: &pb.Envelope{}}); err != nil {
		t.Fatalf("deliver after join: %v", err)
	}
	ev := h.ev.named("world.session.entered")
	if len(ev) != 1 || ev[0].Character != int64(char) || field(ev[0], "spawn_id").Str != "spawn_qh" ||
		field(ev[0], "map_id").Str != "w01" || ev[0].ServerTick == 0 {
		t.Fatalf("entered %+v", ev)
	}
	if _, err := h.join(char, "c2"); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_ALREADY_ENTERED {
		t.Fatalf("second join: %v", err)
	}
}

// Entering restores position, HP, MP and cooldown expiries from the save;
// a cooldown with 10 s left at save time has 6 s left after 4 s offline
// (same absolute expiry) and is ready after 20 s offline.
func TestJoinRestoresSavedState(t *testing.T) {
	save := epoch.UnixMilli()
	saved := port.CharacterState{Character: char, Map: "w01", PosXMM: 25_000, PosYMM: 26_000, HP: 50, MP: 7,
		Cooldowns: []port.Cooldown{{Key: "qmj_a1", ExpiresUnixMs: save + 10_000}}, SnapshotUnixMs: save}
	for _, tc := range []struct {
		offline time.Duration
		ready   bool
	}{{4 * time.Second, false}, {20 * time.Second, true}} {
		store := newMemStore()
		store.rows[char] = saved
		h := newHarness(t, store, epoch.Add(tc.offline))
		res, err := h.join(char, "c1")
		if err != nil {
			t.Fatal(err)
		}
		self := res.Snapshot.GetSelf()
		if self.GetPosition().GetXMm() != 25_000 || self.GetPosition().GetYMm() != 26_000 || self.GetHp() != 50 || self.GetMp() != 7 {
			t.Fatalf("offline %v: self %v", tc.offline, self)
		}
		cds := self.GetCooldowns()
		if tc.ready && len(cds) != 0 {
			t.Fatalf("offline %v: cooldowns %v, want ready", tc.offline, cds)
		}
		if !tc.ready && (len(cds) != 1 || cds[0].GetSkillId() != "qmj_a1" || cds[0].GetReadyAtUnixMs() != save+10_000 ||
			cds[0].GetTotalMs() == 0) {
			t.Fatalf("offline %v: cooldowns %v", tc.offline, cds)
		}
		if ev := h.ev.named("world.session.entered"); len(ev) != 1 || field(ev[0], "spawn_id").Str != "" {
			t.Fatalf("entered %+v", ev)
		}
	}
}

// A saved position that is no longer standable (the map changed) with no
// clear point within the snap reach lands at the map's spawn point (w01
// spawn_qh; arrival_snap.go, 2026-12-17 — before, the nearest respawn
// point).
func TestJoinUnstandableGoesToSpawnPoint(t *testing.T) {
	store := newMemStore()
	store.rows[char] = port.CharacterState{Character: char, Map: "w01", PosXMM: 2_000_000_000, PosYMM: 26_000, HP: 50, MP: 7,
		SnapshotUnixMs: epoch.UnixMilli()}
	h := newHarness(t, store, epoch)
	res, err := h.join(char, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if p := res.Snapshot.GetSelf().GetPosition(); p.GetXMm() != 24_000 || p.GetYMm() != 25_000 {
		t.Fatalf("position %v, want spawn_qh", p)
	}
	if ev := h.ev.named("world.session.entered"); len(ev) != 1 || field(ev[0], "spawn_id").Str != "spawn_qh" {
		t.Fatalf("entered %+v", ev)
	}
}

// With the database down entering fails with UNAVAILABLE and nothing is
// bound; a saved map the runtime does not run is WORLD_MAP_UNAVAILABLE.
func TestJoinFailures(t *testing.T) {
	store := newMemStore()
	store.down = true
	h := newHarness(t, store, epoch)
	if _, err := h.join(char, "c1"); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Fatalf("database down: %v", err)
	}
	if code := port.CodeOf(h.s.Deliver(port.Command{Character: char})); code != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
		t.Fatalf("deliver after failed join: %v", code)
	}
	store.down = false
	store.rows[char] = port.CharacterState{Character: char, Map: "w99", HP: 1, SnapshotUnixMs: 1}
	if _, err := h.join(char, "c1"); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE {
		t.Fatalf("unknown map: %v", err)
	}
}

// Periodic snapshots: once a snapshot interval has passed the character's
// state is handed to the save workers; the loop keeps ticking while the
// store is stuck.
func TestPeriodicSnapshotDoesNotWaitForStore(t *testing.T) {
	store := newMemStore()
	h := newHarness(t, store, epoch)
	if _, err := h.join(char, "c1"); err != nil {
		t.Fatal(err)
	}
	store.block = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go h.s.runSavers(ctx)
	interval := time.Duration(h.rt.SnapshotInterval()) * time.Millisecond
	before := h.s.instances["w01"].z.Metrics().Ticks
	h.clk.Advance(interval)
	h.s.instances["w01"].z.Pump()
	ticks := h.s.instances["w01"].z.Metrics().Ticks - before
	if ticks < uint64(interval/(50*time.Millisecond)) {
		t.Fatalf("loop ran %d ticks while the store was stuck", ticks)
	}
	close(store.block)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if st, ok := store.row(char); ok && st.SnapshotUnixMs >= epoch.Add(interval).UnixMilli()-100 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("periodic snapshot never saved")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Leaving (quit, disconnect, takeover) saves a final snapshot of the
// current state before the entity goes; world.session.ended carries the
// reason; the character's commands are no longer routed.
func TestLeaveSavesFinalSnapshotThenRemoves(t *testing.T) {
	for _, tc := range []struct {
		reason port.LeaveReason
		name   string
	}{{port.LeaveLogout, "LOGOUT"}, {port.LeaveDisconnect, "DISCONNECT"}, {port.LeaveTakeover, "TAKEOVER"}} {
		store := newMemStore()
		h := newHarness(t, store, epoch)
		if _, err := h.join(char, "c1"); err != nil {
			t.Fatal(err)
		}
		h.onLoop(char, func(tk zone.Tick) {
			e, _ := h.s.instances["w01"].sc.Entities().ByCharacter(char)
			e.Combat.HP = 33
			e.Combat.LastCombat = tk.At // just fought: no HP regen pulse before the save (ISS-258)
			e.Combat.SetCooldown(entity.Cooldown{Skill: "qmj_a1", ReadyAt: tk.At + 9000, Total: 9000})
		})
		res, err := h.leave(char, "c1", tc.reason)
		if err != nil {
			t.Fatal(err)
		}
		row, ok := store.row(char)
		if !res.Saved || !ok || row.HP != 33 || row.PosXMM != 24_000 || len(row.Cooldowns) != 1 ||
			row.SnapshotUnixMs != res.Final.SnapshotUnixMs || res.Final.HP != 33 {
			t.Fatalf("%s: final %+v saved %v row %+v", tc.name, res.Final, res.Saved, row)
		}
		if _, still := h.s.instances["w01"].sc.Entities().ByCharacter(char); still {
			t.Fatalf("%s: entity kept", tc.name)
		}
		if code := port.CodeOf(h.s.Deliver(port.Command{Character: char})); code != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
			t.Fatalf("%s: deliver after leave: %v", tc.name, code)
		}
		ev := h.ev.named("world.session.ended")
		if len(ev) != 1 || field(ev[0], "exit_reason").Str != tc.name {
			t.Fatalf("%s: ended %+v", tc.name, ev)
		}
	}
}

// A leave from a connection no longer bound to the character (a replaced
// connection) is WORLD_NOT_IN_MAP and changes nothing; ForceLeave removes
// regardless of the connection.
func TestLeaveFromStaleConnection(t *testing.T) {
	h := newHarness(t, newMemStore(), epoch)
	if _, err := h.join(char, "c1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.leave(char, "c0", port.LeaveDisconnect); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
		t.Fatalf("stale leave: %v", err)
	}
	if err := h.s.Deliver(port.Command{Character: char, Envelope: &pb.Envelope{}}); err != nil {
		t.Fatalf("still bound: %v", err)
	}
	res, err := await(h, func() (port.LeaveResult, error) {
		return h.s.ForceLeave(context.Background(), char, port.LeaveTakeover)
	})
	if err != nil || !res.Saved {
		t.Fatalf("force leave: %+v %v", res, err)
	}
	if _, err := h.leave(char, "c1", port.LeaveDisconnect); port.CodeOf(err) != pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP {
		t.Fatalf("leave after force: %v", err)
	}
}

// Reconnecting: the same character entering again gets the position, HP
// and cooldowns it left with.
func TestRejoinMatchesLeave(t *testing.T) {
	store := newMemStore()
	h := newHarness(t, store, epoch)
	if _, err := h.join(char, "c1"); err != nil {
		t.Fatal(err)
	}
	var ready int64
	h.onLoop(char, func(tk zone.Tick) {
		e, _ := h.s.instances["w01"].sc.Entities().ByCharacter(char)
		e.Combat.HP = 41
		e.Combat.LastCombat = tk.At // just fought: no HP regen pulse before the save (ISS-258)
		ready = int64(tk.At) + 30_000
		e.Combat.SetCooldown(entity.Cooldown{Skill: "qmj_a1", ReadyAt: tk.At + 30_000, Total: 30_000})
	})
	left, err := h.leave(char, "c1", port.LeaveDisconnect)
	if err != nil {
		t.Fatal(err)
	}
	h.clk.Advance(5 * time.Second)
	res, err := h.join(char, "c2")
	if err != nil {
		t.Fatal(err)
	}
	self := res.Snapshot.GetSelf()
	if self.GetPosition().GetXMm() != left.Final.PosXMM || self.GetPosition().GetYMm() != left.Final.PosYMM ||
		self.GetHp() != 41 || len(self.GetCooldowns()) != 1 || self.GetCooldowns()[0].GetReadyAtUnixMs() != ready {
		t.Fatalf("rejoin %v, left %+v", self, left.Final)
	}
}

// After a crash (no final save) a restarted world puts the character back
// at its latest periodic snapshot, at most one snapshot interval old.
func TestCrashRestartReturnsToLatestSnapshot(t *testing.T) {
	store := newMemStore()
	h := newHarness(t, store, epoch)
	if _, err := h.join(char, "c1"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go h.s.runSavers(ctx)
	interval := time.Duration(h.rt.SnapshotInterval()) * time.Millisecond
	// The marker is the position: a minute out of combat refills HP
	// (DEC-2026-169), so HP no longer records the steps.
	var x0 int64
	h.onLoop(char, func(zone.Tick) {
		e, _ := h.s.instances["w01"].sc.Entities().ByCharacter(char)
		x0 = e.Move.Pos().X
	})
	for range 3 {
		h.onLoop(char, func(zone.Tick) {
			e, _ := h.s.instances["w01"].sc.Entities().ByCharacter(char)
			p := e.Move.Pos()
			p.X++
			e.Move.Place(p)
		})
		h.clk.Advance(interval)
		h.s.instances["w01"].z.Pump()
	}
	crash := h.clk.Now()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if st, ok := store.row(char); ok && st.SnapshotUnixMs > crash.Add(-interval).UnixMilli() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no recent periodic snapshot")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	latest, _ := store.row(char)
	h.s = h.service() // restart: the old loops are gone without leaving
	res, err := h.join(char, "c2")
	if err != nil {
		t.Fatal(err)
	}
	self := res.Snapshot.GetSelf()
	if self.GetHp() != latest.HP || self.GetPosition().GetXMm() != latest.PosXMM {
		t.Fatalf("after restart %v, latest snapshot %+v", self, latest)
	}
	if int64(latest.PosXMM) != x0+3 {
		t.Fatalf("latest snapshot x %d mm, want %d", latest.PosXMM, x0+3)
	}
}
