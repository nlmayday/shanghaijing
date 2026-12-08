package sync_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	wsync "github.com/nlmayday/shanghaijing/server/internal/world/sync"
)

type flat struct{}

func (flat) Size() geom.Pt                    { return geom.Pt{X: 1_000_000_000, Y: 1_000_000_000} }
func (flat) Standable(geom.Pt) bool           { return true }
func (flat) SegmentBlocked(_, _ geom.Pt) bool { return false }

// sent records frames per connection.
type sent struct {
	frames map[port.ConnID][]*pb.Envelope
}

func (d *sent) Send(c port.ConnID, out port.Outbound) error {
	if d.frames == nil {
		d.frames = map[port.ConnID][]*pb.Envelope{}
	}
	d.frames[c] = append(d.frames[c], out.Envelope)
	return nil
}
func (d *sent) Disconnect(port.ConnID, pb.ErrorCode, string) {}

func (d *sent) take(c port.ConnID) []*pb.Envelope {
	f := d.frames[c]
	delete(d.frames, c)
	return f
}

// views is a fixed view table.
type views map[aoi.ID][]aoi.ID

func (v views) Visible(id aoi.ID) []aoi.ID { return v[id] }

const speed = 5000

// testBudget is WORLD-RUNTIME-V1's downlink_tick_budget_bytes today.
const testBudget = 2048

// A syncer needs the configured budget: no code default.
func TestBudgetRequired(t *testing.T) {
	if _, err := wsync.New(wsync.Config{MapID: "w01", TickHz: 20, Downlink: &sent{}}); err == nil {
		t.Fatal("syncer without a budget accepted")
	}
}

func statIndex(s attr.StatID) attr.StatIndex {
	i, _ := s.Index()
	return i
}

type world struct {
	t   *testing.T
	tab *entity.Table
	dl  *sent
	sy  *wsync.Syncer
	seq uint64
	at  num.Millis
	v   views
}

func newWorld(t *testing.T, budget int) *world {
	t.Helper()
	w := &world{t: t, tab: entity.NewTable(), dl: &sent{}, v: views{}, at: 1_000_000}
	sy, err := wsync.New(wsync.Config{MapID: "w01", Instance: "w01#1", ContentHash: "h", TickHz: 20, BudgetBytes: budget, Downlink: w.dl})
	if err != nil {
		t.Fatal(err)
	}
	w.sy = sy
	return w
}

func (w *world) add(k entity.Kind, c port.CharacterID, x, y int64) *entity.Entity {
	w.t.Helper()
	e := entity.Entity{Kind: k, Character: c, Alive: true, Move: move.NewMover(geom.Pt{X: x, Y: y}, 0, w.at)}
	e.Stats.Values[statIndex(attr.StatMoveSpeed)] = speed
	e.Stats.Values[statIndex(attr.StatHPMax)] = 1200
	e.Combat.HP = 1100
	if k == entity.Player {
		e.Conn = port.ConnID("c" + string(rune('0'+c)))
		e.Profile = entity.Profile{Name: "p", ClassID: "sword"}
	} else {
		e.Template = "mob_a"
		e.Profile = entity.Profile{ArtID: "MON_MOBA_DEFAULT_ART_V001"}
	}
	p, err := w.tab.Add(e)
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

// step runs a tick: entities move 50 ms, then the flush.
func (w *world) step(changes []aoi.Event, corr []wsync.Correction, evs []wsync.Event) {
	w.seq++
	w.at += 50
	for _, e := range w.tab.All() {
		e.Move.Step(w.at, e.Speed(), flat{}, e.Lock())
	}
	w.sy.Flush(wsync.Tick{Seq: w.seq, At: w.at, Entities: w.tab, Views: w.v, Changes: changes, Corrections: corr, Events: evs})
}

func see(w *world, obs *entity.Entity, targets ...*entity.Entity) []aoi.Event {
	var out []aoi.Event
	ids := make([]aoi.ID, 0, len(targets))
	for _, t := range targets {
		ids = append(ids, aoi.ID(t.ID))
		out = append(out, aoi.Event{Observer: aoi.ID(obs.ID), Target: aoi.ID(t.ID), Enter: true})
	}
	w.v[aoi.ID(obs.ID)] = ids
	return out
}

func update(t *testing.T, env *pb.Envelope) *pb.WorldTickUpdate {
	t.Helper()
	u := env.GetWorldTickUpdate()
	if u == nil {
		t.Fatalf("frame %v is not a tick update", env)
	}
	return u
}

// The first downlink after entering is the full snapshot: own stats,
// position, cooldown expiries and the visible entities, at the same
// server_tick as the entities (C05 ①).
func TestFirstFrameIsSnapshot(t *testing.T) {
	w := newWorld(t, testBudget)
	pl := w.add(entity.Player, 1, 100_000, 100_000)
	pl.Combat.Cooldowns = []entity.Cooldown{{Skill: "sk_a", ReadyAt: w.at + 4000, Total: 6000}}
	mob := w.add(entity.Monster, 0, 110_000, 100_000)
	w.step(see(w, pl, mob), nil, nil)
	fr := w.dl.take("c1")
	if len(fr) != 1 {
		t.Fatalf("%d frames, want 1 snapshot", len(fr))
	}
	snap := fr[0].GetWorldSnapshot()
	if snap == nil || fr[0].GetServerTick() != w.seq {
		t.Fatalf("first frame %v", fr[0])
	}
	self := snap.GetSelf()
	if self.GetEntityId() != uint64(pl.ID) || self.GetPosition().GetXMm() != 100_000 || self.GetHp() != 1100 ||
		self.GetHpMax() != 1200 || self.GetCharacterId() != "1" || self.GetClassId() != "sword" {
		t.Fatalf("self %v", self)
	}
	var ms int64 = -1
	for _, st := range self.GetStats() {
		if st.GetStatId() == string(attr.StatMoveSpeed) {
			ms = st.GetValue()
		}
	}
	if ms != speed || len(self.GetStats()) != attr.NumStats {
		t.Fatalf("stats %v", self.GetStats())
	}
	if cd := self.GetCooldowns(); len(cd) != 1 || cd[0].GetSkillId() != "sk_a" || cd[0].GetReadyAtUnixMs() != int64(w.at-50+4000) || cd[0].GetTotalMs() != 6000 {
		t.Fatalf("cooldowns %v", cd)
	}
	if v := snap.GetVisible(); len(v) != 1 || v[0].GetRef().GetEntityId() != uint64(mob.ID) ||
		v[0].GetRef().GetKind() != pb.EntityKind_ENTITY_KIND_MONSTER || v[0].GetMove().GetPosition().GetXMm() != 110_000 ||
		v[0].GetTemplateId() != "mob_a" || v[0].GetArtId() != "MON_MOBA_DEFAULT_ART_V001" || v[0].GetHpMax() != 1200 {
		t.Fatalf("visible %v", snap.GetVisible())
	}
	if snap.GetMapId() != "w01" || snap.GetTickHz() != 20 || snap.GetServerTimeUnixMs() != int64(w.at) || snap.GetReason() != pb.SnapshotReason_SNAPSHOT_REASON_ENTER {
		t.Fatalf("snapshot header %v", snap)
	}
	w.step(nil, nil, nil)
	if fr := w.dl.take("c1"); len(fr) != 0 {
		t.Fatalf("nothing changed, got %v", fr)
	}
}

// Only changed entities are broadcast: a walking entity's move carries the
// state and speed under the frame's server_tick, a static one never shows,
// the player's own motion is not in moves (C05 ①), the stop is sent once
// as IDLE (C05 ③), and server_tick rises strictly (C05 ②).
func TestOnlyChangesBroadcast(t *testing.T) {
	w := newWorld(t, testBudget)
	pl := w.add(entity.Player, 1, 100_000, 100_000)
	mob := w.add(entity.Monster, 0, 110_000, 100_000)
	still := w.add(entity.Monster, 0, 90_000, 100_000)
	w.step(see(w, pl, mob, still), nil, nil)
	w.dl.take("c1")
	mob.Move.Direction(1, 90_000, move.Free)
	pl.Move.Direction(1, 0, move.Free)
	var last uint64
	for i := 0; i < 3; i++ {
		w.step(nil, nil, nil)
		fr := w.dl.take("c1")
		if len(fr) != 1 {
			t.Fatalf("tick %d: %d frames", i, len(fr))
		}
		u := update(t, fr[0])
		if fr[0].GetServerTick() <= last {
			t.Fatalf("server_tick %d after %d", fr[0].GetServerTick(), last)
		}
		last = fr[0].GetServerTick()
		if len(u.GetMoves()) != 1 || u.GetMoves()[0].GetEntityId() != uint64(mob.ID) ||
			u.GetMoves()[0].GetState() != pb.MoveState_MOVE_STATE_WALKING || u.GetMoves()[0].GetSpeedMmS() != speed ||
			u.GetMoves()[0].GetPosition().GetYMm() != int32(mob.Move.Pos().Y) || u.GetMovesTruncated() {
			t.Fatalf("tick %d moves %v", i, u.GetMoves())
		}
	}
	mob.Move.Stop(2, 90_000)
	pl.Move.Stop(2, 0)
	w.step(nil, nil, nil)
	fr := w.dl.take("c1")
	if len(fr) != 1 {
		t.Fatalf("stop: %d frames", len(fr))
	}
	if m := update(t, fr[0]).GetMoves(); len(m) != 1 || m[0].GetState() != pb.MoveState_MOVE_STATE_IDLE || fr[0].GetServerTick() <= last {
		t.Fatalf("stop moves %v", m)
	}
	w.step(nil, nil, nil)
	if fr := w.dl.take("c1"); len(fr) != 0 {
		t.Fatalf("after the stop %v", fr)
	}
}

// Entering sends the full appearance (not also a move), leaving sends the
// removal; a correction alone makes a frame.
func TestEnterLeaveAndCorrection(t *testing.T) {
	w := newWorld(t, testBudget)
	pl := w.add(entity.Player, 1, 100_000, 100_000)
	w.step(nil, nil, nil)
	w.dl.take("c1")
	mob := w.add(entity.Monster, 0, 110_000, 100_000)
	mob.Move.Direction(1, 0, move.Free)
	w.step(see(w, pl, mob), nil, nil)
	fr := w.dl.take("c1")
	if len(fr) != 1 {
		t.Fatalf("enter: %d frames", len(fr))
	}
	u := update(t, fr[0])
	if len(u.GetEntered()) != 1 || u.GetEntered()[0].GetRef().GetEntityId() != uint64(mob.ID) || len(u.GetMoves()) != 0 ||
		u.GetEntered()[0].GetMove().GetState() != pb.MoveState_MOVE_STATE_WALKING {
		t.Fatalf("enter frame %v", u)
	}
	w.v[aoi.ID(pl.ID)] = nil
	w.step([]aoi.Event{{Observer: aoi.ID(pl.ID), Target: aoi.ID(mob.ID)}}, nil, nil)
	u = update(t, one(t, w.dl.take("c1")))
	if len(u.GetLeft()) != 1 || u.GetLeft()[0].GetEntityId() != uint64(mob.ID) || len(u.GetMoves()) != 0 ||
		u.GetLeft()[0].GetReason() != pb.LeaveReason_LEAVE_REASON_OUT_OF_RANGE {
		t.Fatalf("leave frame %v", u)
	}
	corr := &pb.PositionCorrection{Reason: pb.CorrectionReason_CORRECTION_REASON_JUMP, LastAcceptedSeq: 7}
	w.step(nil, []wsync.Correction{{Entity: pl.ID, Msg: corr}}, nil)
	fr = w.dl.take("c1")
	if len(fr) != 1 || update(t, fr[0]).GetCorrection().GetLastAcceptedSeq() != 7 {
		t.Fatalf("correction frames %v", fr)
	}
}

// Events go to whoever sees the subject and to the subject; private ones
// only to the subject.
func TestEventAudience(t *testing.T) {
	w := newWorld(t, testBudget)
	a := w.add(entity.Player, 1, 100_000, 100_000)
	b := w.add(entity.Player, 2, 105_000, 100_000)
	w.add(entity.Player, 3, 400_000, 100_000)
	w.v[aoi.ID(a.ID)] = []aoi.ID{aoi.ID(b.ID)}
	w.v[aoi.ID(b.ID)] = []aoi.ID{aoi.ID(a.ID)}
	w.step(nil, nil, nil)
	w.dl.take("c1")
	w.dl.take("c2")
	w.dl.take("c3")
	pub := &pb.WorldEvent{Event: &pb.WorldEvent_EntityDied{EntityDied: &pb.EntityDied{}}}
	priv := &pb.WorldEvent{Event: &pb.WorldEvent_CooldownSync{CooldownSync: &pb.CooldownSync{}}}
	w.step(nil, nil, []wsync.Event{{Subject: b.ID, Msg: pub}, {Subject: b.ID, Private: true, Msg: priv}})
	if fr := w.dl.take("c1"); len(fr) != 1 || len(update(t, fr[0]).GetEvents()) != 1 {
		t.Fatalf("observer frames %v", fr)
	}
	if fr := w.dl.take("c2"); len(fr) != 1 || len(update(t, fr[0]).GetEvents()) != 2 {
		t.Fatalf("subject frames %v", fr)
	}
	if fr := w.dl.take("c3"); len(fr) != 0 {
		t.Fatalf("far player frames %v", fr)
	}
}

// Over the per-connection budget, moves are cut nearest first and flagged;
// entered, events and the correction are never cut. What was cut goes out
// on the next ticks, so no observer keeps a stale position.
func TestBudgetCutsFarMoves(t *testing.T) {
	const budget = 300
	w := newWorld(t, budget)
	pl := w.add(entity.Player, 1, 100_000, 100_000)
	var mobs []*entity.Entity
	for k := 0; k < 30; k++ {
		// Far ones first by ID, so distance order differs from ID order.
		mobs = append(mobs, w.add(entity.Monster, 0, 100_000+int64(30-k)*1000, 100_000))
	}
	w.step(see(w, pl, mobs...), nil, nil)
	w.dl.take("c1")
	for _, m := range mobs {
		m.Move.Direction(1, 90_000, move.Free)
	}
	died := &pb.WorldEvent{Event: &pb.WorldEvent_EntityDied{EntityDied: &pb.EntityDied{}}}
	evs := make([]wsync.Event, 0, 20)
	for k := 0; k < 20; k++ {
		evs = append(evs, wsync.Event{Subject: mobs[k].ID, Msg: died})
	}
	corr := &pb.PositionCorrection{Reason: pb.CorrectionReason_CORRECTION_REASON_DRIFT}
	w.step(nil, []wsync.Correction{{Entity: pl.ID, Msg: corr}}, evs)
	u := update(t, one(t, w.dl.take("c1")))
	if !u.GetMovesTruncated() || len(u.GetMoves()) == 0 || len(u.GetMoves()) >= len(mobs) {
		t.Fatalf("moves %d truncated %v", len(u.GetMoves()), u.GetMovesTruncated())
	}
	if len(u.GetEvents()) != 20 || u.GetCorrection() == nil {
		t.Fatalf("events %d correction %v", len(u.GetEvents()), u.GetCorrection())
	}
	// Nearest first: the kept moves are the nearest mobs (highest IDs).
	prev := int64(-1)
	for _, m := range u.GetMoves() {
		dx := int64(m.GetPosition().GetXMm()) - 100_000
		if dx < prev {
			t.Fatalf("moves not nearest first: %v", u.GetMoves())
		}
		prev = dx
	}
	maxKept := prev
	for _, m := range mobs {
		if d := m.Move.Pos().X - 100_000; d < maxKept && !contains(u.GetMoves(), m.ID) {
			t.Fatalf("mob at %d mm cut while one at %d mm kept", d, maxKept)
		}
	}
	// Without events the moves alone stay within the budget.
	got := map[uint64]bool{}
	for _, m := range u.GetMoves() {
		got[m.GetEntityId()] = true
	}
	for _, m := range mobs {
		m.Move.Stop(2, 90_000)
	}
	for i := 0; i < 10 && len(got) < len(mobs); i++ {
		w.step(nil, nil, nil)
		for _, fr := range w.dl.take("c1") {
			u := update(t, fr)
			if sz := proto.Size(u); sz > budget {
				t.Fatalf("frame of %d bytes over budget %d", sz, budget)
			}
			for _, m := range u.GetMoves() {
				got[m.GetEntityId()] = true
			}
		}
	}
	if len(got) != len(mobs) {
		t.Fatalf("only %d of %d mobs ever sent", len(got), len(mobs))
	}
	// Eventually everyone's final IDLE arrives and the stream goes quiet.
	for i := 0; i < 10; i++ {
		w.step(nil, nil, nil)
		w.dl.take("c1")
	}
	w.step(nil, nil, nil)
	if fr := w.dl.take("c1"); len(fr) != 0 {
		t.Fatalf("still sending %v", fr)
	}
}

func contains(ms []*pb.EntityMove, id entity.ID) bool {
	for _, m := range ms {
		if m.GetEntityId() == uint64(id) {
			return true
		}
	}
	return false
}

func one(t *testing.T, fr []*pb.Envelope) *pb.Envelope {
	t.Helper()
	if len(fr) != 1 {
		t.Fatalf("%d frames, want 1", len(fr))
	}
	return fr[0]
}

// A player whose join reply already carried the snapshot (P1-A16) is not
// sent a second one: its first frame is the tick update with what it sees.
func TestMarkSnappedSkipsSecondSnapshot(t *testing.T) {
	w := newWorld(t, testBudget)
	pl := w.add(entity.Player, 1, 100_000, 100_000)
	mob := w.add(entity.Monster, 0, 110_000, 100_000)
	w.sy.MarkSnapped(pl.ID)
	w.step(see(w, pl, mob), nil, nil)
	fr := w.dl.take("c1")
	if len(fr) != 1 || fr[0].GetWorldSnapshot() != nil {
		t.Fatalf("frames %v, want one tick update", fr)
	}
	if u := update(t, fr[0]); len(u.GetEntered()) != 1 {
		t.Fatalf("entered %v", u.GetEntered())
	}
}

// The entry snapshot carries the authoritative move speed (attr.EffectiveMoveSpeed:
// MOVE_SPEED with MOVE_SPEED_BONUS), so client prediction matches the server.
func TestSnapshotCarriesEffectiveMoveSpeed(t *testing.T) {
	w := newWorld(t, testBudget)
	pl := w.add(entity.Player, 1, 100_000, 100_000)
	pl.Stats.Values[statIndex(attr.StatMoveSpeedBonus)] = -2000
	want := attr.EffectiveMoveSpeed(pl.Stats)
	if want == speed {
		t.Fatalf("fixture: effective speed %d equals raw speed", want)
	}
	w.step(nil, nil, nil)
	fr := w.dl.take("c1")
	if len(fr) != 1 || fr[0].GetWorldSnapshot() == nil {
		t.Fatalf("frames %v", fr)
	}
	if got := fr[0].GetWorldSnapshot().GetSelf().GetEffectiveMoveSpeedMmS(); got != want {
		t.Fatalf("snapshot effective_move_speed_mm_s %d, want %d", got, want)
	}
}
