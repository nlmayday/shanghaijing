package scene_test

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

var formalAC struct {
	once sync.Once
	ac   bind.AntiCheat
	err  error
}

func guardRules(t testing.TB) *move.GuardRules {
	t.Helper()
	formalAC.once.Do(func() {
		data := filepath.Join("..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			formalAC.err = err
			return
		}
		snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(epoch)}).Load(filepath.Join(data, "config"))
		if err != nil {
			formalAC.err = err
			return
		}
		formalAC.ac, formalAC.err = bind.BindAntiCheat(snap)
	})
	if formalAC.err != nil {
		t.Fatal(formalAC.err)
	}
	r, err := move.GuardRulesFrom(formalAC.ac, 20)
	if err != nil {
		t.Fatal(err)
	}
	return &r
}

// events records emitted telemetry.
type events struct{ list []telemetry.Event }

func (e *events) Emit(ev telemetry.Event) error { e.list = append(e.list, ev); return nil }

func (e *events) named(name string) []telemetry.Event {
	var out []telemetry.Event
	for _, ev := range e.list {
		if ev.Name == name {
			out = append(out, ev)
		}
	}
	return out
}

func field(ev telemetry.Event, key string) telemetry.Field {
	for _, f := range ev.Fields {
		if f.Key == key {
			return f
		}
	}
	return telemetry.Field{}
}

// downlink records disconnect requests.
type downlink struct {
	disconnects []port.ConnID
	codes       []pb.ErrorCode
}

func (d *downlink) Send(port.ConnID, port.Outbound) error { return nil }
func (d *downlink) Disconnect(c port.ConnID, code pb.ErrorCode, _ string) {
	d.disconnects = append(d.disconnects, c)
	d.codes = append(d.codes, code)
}

type rig struct {
	sc  *scene.Scene
	pl  *entity.Entity
	ev  *events
	dl  *downlink
	seq uint32
	at  num.Millis
	n   uint64
}

const start = 100_000

func newRig(t testing.TB, terr move.Terrain) *rig {
	t.Helper()
	r := &rig{ev: &events{}, dl: &downlink{}}
	r.sc = newScene(t, terr, scene.Config{MapID: "w01", Guard: guardRules(t), Telemetry: r.ev, Downlink: r.dl})
	e := entity.Entity{Kind: entity.Player, Character: 9, Alive: true,
		Move: move.NewMover(geom.Pt{X: start, Y: start}, 0, 0)}
	i, _ := attr.StatMoveSpeed.Index()
	e.Stats.Values[i] = 5000
	pl, err := r.sc.Entities().Add(e)
	if err != nil {
		t.Fatal(err)
	}
	r.pl = pl
	return r
}

// tick runs one 50 ms tick with cmds in its command phase.
func (r *rig) tick(cmds ...*pb.Envelope) []scene.MoveReport {
	r.n++
	r.at += 50
	t := zone.Tick{Seq: r.n, At: r.at}
	for _, env := range cmds {
		r.sc.Command(t, &port.Command{Character: 9, Conn: "c9", Envelope: env})
	}
	r.sc.Phase(t, zone.PhaseMovement)
	return r.sc.Reports()
}

func (r *rig) stop(at geom.Pt) *pb.Envelope {
	r.seq++
	return &pb.Envelope{Payload: &pb.Envelope_MoveStop{MoveStop: &pb.MoveStop{Seq: r.seq,
		ReportedPosition: &pb.Vec2{XMm: int32(at.X), YMm: int32(at.Y)}}}}
}

func (r *rig) path(n int) *pb.Envelope {
	r.seq++
	wps := make([]*pb.Vec2, n)
	for i := range wps {
		wps[i] = &pb.Vec2{XMm: int32(start + 100*(i+1)), YMm: start}
	}
	return &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: r.seq,
		Mode: &pb.MoveIntent_Path{Path: &pb.MovePath{Waypoints: wps}}}}}
}

func pt(x, y int64) geom.Pt { return geom.Pt{X: x, Y: y} }

// SEC-001: a coordinate jump is rejected, the player stays at the
// authoritative position and security.movement.rejected is emitted.
func TestSceneRejectsJumpSEC001(t *testing.T) {
	r := newRig(t, flat{})
	reps := r.tick(r.stop(pt(start+20_000, start)))
	if len(reps) != 1 || reps[0].Check.Reason != pb.CorrectionReason_CORRECTION_REASON_JUMP {
		t.Fatalf("reports %+v", reps)
	}
	if r.pl.Move.Pos() != pt(start, start) {
		t.Fatalf("moved to %v", r.pl.Move.Pos())
	}
	evs := r.ev.named("security.movement.rejected")
	if len(evs) != 1 || field(evs[0], "reason").Str != "JUMP" || field(evs[0], "map_id").Str != "w01" ||
		evs[0].Character != 9 || evs[0].ServerTick != 1 {
		t.Fatalf("events %+v", r.ev.list)
	}
}

// Speed windows through the scene: a signal event, then one disconnect
// request through the gateway interface; nothing else (no ban).
func TestSceneSpeedWindows(t *testing.T) {
	r := newRig(t, flat{})
	for k := 0; k < 10; k++ {
		for i := 0; i < 79; i++ { // 4 s apart
			r.tick()
		}
		r.tick(r.stop(pt(start, start)), r.stop(pt(start+20_000, start)))
	}
	sig := r.ev.named("security.cheat.signal")
	if len(sig) == 0 || field(sig[0], "signal_types").Str != "SPEED" || field(sig[0], "action").Str != "OBSERVE" {
		t.Fatalf("signals %+v", sig)
	}
	if len(r.dl.disconnects) != 1 || r.dl.disconnects[0] != "c9" {
		t.Fatalf("disconnects %v", r.dl.disconnects)
	}
	if last := sig[len(sig)-1]; field(last, "action").Str != "DISCONNECT" {
		t.Fatalf("last signal %+v, want action DISCONNECT", last)
	}
}

// DEC-2026-129②: a polyline over path_max_points is rejected whole with
// PROTOCOL_VIOLATION, nothing moves, and (until the client's path
// simplification ships) it is not an anti-cheat violation.
func TestScenePathMaxPoints(t *testing.T) {
	r := newRig(t, flat{})
	reps := r.tick(r.path(33))
	if len(reps) != 1 || reps[0].Result.Outcome != move.Rejected || reps[0].Result.Code != pb.ErrorCode_ERROR_CODE_PROTOCOL_VIOLATION {
		t.Fatalf("33 waypoints: %+v", reps)
	}
	if r.pl.Move.Moving() || r.pl.Move.Pos() != pt(start, start) {
		t.Fatalf("moved: %v moving %v", r.pl.Move.Pos(), r.pl.Move.Moving())
	}
	if len(r.ev.list) != 0 {
		t.Fatalf("events %+v", r.ev.list)
	}
	reps = r.tick(r.path(32))
	if len(reps) != 1 || reps[0].Result.Outcome != move.Accepted || !r.pl.Move.Moving() {
		t.Fatalf("32 waypoints: %+v", reps)
	}
}

// Server placement (teleport, skill displacement) does not charge the
// budget, and the client's reports from before it are not violations.
func TestScenePlacementNotCharged(t *testing.T) {
	r := newRig(t, flat{})
	r.tick(r.stop(pt(start, start)))
	r.sc.Place(r.pl, pt(start+50_000, start))
	reps := r.tick(r.stop(pt(start, start)))
	if len(reps) != 1 || reps[0].Check.Rejected || r.pl.Guard.Balance() != 6000 {
		t.Fatalf("after a teleport: %+v balance %d", reps, r.pl.Guard.Balance())
	}
	if len(r.ev.list) != 0 {
		t.Fatalf("events %+v", r.ev.list)
	}
}

// A turn reported at a point the server passed starts the new leg there.
func TestSceneTurnStartsAtClientPoint(t *testing.T) {
	r := newRig(t, flat{})
	r.seq++
	r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: r.seq,
		Mode: &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: 0}}, ReportedPosition: &pb.Vec2{XMm: start, YMm: start}}}})
	for i := 0; i < 19; i++ {
		r.tick()
	}
	if r.pl.Move.Pos() != pt(start+5000, start) {
		t.Fatalf("after 1 s at %v", r.pl.Move.Pos())
	}
	r.seq++
	turn := &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: r.seq,
		Mode:             &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: 90_000}},
		ReportedPosition: &pb.Vec2{XMm: start + 3500, YMm: start}}}}
	reps := r.tick(turn)
	if len(reps) != 1 || !reps[0].Check.Adopt || reps[0].Check.Reason != 0 {
		t.Fatalf("turn: %+v", reps)
	}
	if r.pl.Move.Pos() != pt(start+3500, start+1750) {
		t.Fatalf("after the turn tick at %v, want 300 ms rewound + 50 ms north of the turn point", r.pl.Move.Pos())
	}
	// DEC-2026-130①: every use of the lag compensation records a light
	// signal with the rewound milliseconds; observe only, no disconnect.
	sig := r.ev.named("security.cheat.signal")
	if len(sig) != 1 || field(sig[0], "signal_types").Str != "LAG_COMP" || field(sig[0], "rewind_ms").Int != 300 ||
		field(sig[0], "action").Str != "OBSERVE" || len(r.dl.disconnects) != 0 {
		t.Fatalf("lag compensation signals %+v disconnects %v", sig, r.dl.disconnects)
	}
	r.seq++
	r.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: r.seq,
		Mode:             &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: 0}},
		ReportedPosition: &pb.Vec2{XMm: int32(r.pl.Move.Pos().X), YMm: int32(r.pl.Move.Pos().Y)}}}})
	if n := len(r.ev.named("security.cheat.signal")); n != 1 {
		t.Fatalf("a turn without rewind recorded a signal (%d)", n)
	}
}

// The checks allocate nothing on the accepted path (hot path, AGENTS.md §5).
func TestSceneCheckAllocs(t *testing.T) {
	r := newRig(t, flat{})
	env := r.stop(pt(start, start))
	ms := env.GetMoveStop()
	allocs := testing.AllocsPerRun(100, func() {
		r.seq++
		ms.Seq = r.seq
		r.tick(env)
	})
	if allocs != 0 {
		t.Fatalf("%.1f allocs per tick with a checked report", allocs)
	}
}
