package world

import (
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// 前端 2026-12-25 报（构建 1dd2858d）：山海城沿西南街从 (44,50) 走向新启用的西南门 gate_sh_cy (10,20)，
// 走到约 (28.1,35.6) 后几秒内被拉回 (32.17,39.20)，之后怎么点都走不动。用仓库的正式地图与运行时、一个诚实的
// 客户端（同一个 mover 按权威速度预测，每 200 ms 重发意图与预测位置，上行晚一拍到）走这条街，断言一路没有纠正、
// 最后进门切到赤炎山；再让客户端在报告点附近超前 6 米被纠正一次，断言纠正后照常接受移动、仍能走进门。
// 服务端在这条路上不拉人（本测试写成即通过；开发机 1dd2858d 上用 shj-bot 实走点地与方向两种也无纠正），
// 留作回归：西南门两侧的路以后改地图或移动校验时不能被挡，纠正后不能卡死。

type walkCase struct {
	from, dest port.MapID
	start, end geom.Pt // end: the click-to-move target (path mode)
	angle      uint32  // direction mode (WASD) when non-zero
	gate       string  // the exit walked into: its handoff lock is not a pull-back
	// kickAt, when non-zero, is the tick at which the client reports itself
	// 6 m further on than it is (a client run ahead): the server corrects it
	// once, and after that the walk must go on as normal.
	kickAt int
}

// kickAhead is the report offset of kickAt: 6 m on along the south-west street.
var kickAhead = geom.Pt{X: -4_500, Y: -4_000}

func TestTown01SouthwestStreetReachesTheGate(t *testing.T) {
	for name, c := range map[string]walkCase{
		"click (44,50) to the gate": {from: "town01", dest: "w03", start: geom.Pt{X: 44_000, Y: 50_000},
			end: geom.Pt{X: 10_000, Y: 20_000}, gate: "gate_sh_cy"},
		// Screen-down is world south-west (225°, docs/architecture/world-projection.md §2).
		"WASD south-west from (44,50)": {from: "town01", dest: "w03", start: geom.Pt{X: 44_000, Y: 50_000},
			angle: 225_000, gate: "gate_sh_cy"},
		// Corrected once near the reported spot (tick 76 ≈ (28,36)): moves are still accepted after it.
		"click to the gate, corrected once on the way": {from: "town01", dest: "w03", start: geom.Pt{X: 44_000, Y: 50_000},
			end: geom.Pt{X: 10_000, Y: 20_000}, gate: "gate_sh_cy", kickAt: 76},
		"WASD south-west, corrected once on the way": {from: "town01", dest: "w03", start: geom.Pt{X: 44_000, Y: 50_000},
			angle: 225_000, gate: "gate_sh_cy", kickAt: 76},
		// The other way: from the arrival town_arr_cy north-east into town, and
		// from w03's arrival cy_arr_city back through gate_cy_city.
		"click town_arr_cy to (44,50)": {from: "town01", dest: "town01", start: geom.Pt{X: 16_500, Y: 27_000},
			end: geom.Pt{X: 44_000, Y: 50_000}},
		"click w03 cy_arr_city to gate_cy_city": {from: "w03", dest: "town01", start: geom.Pt{X: 30_000, Y: 192_000},
			end: geom.Pt{X: 34_000, Y: 198_000}, gate: "gate_cy_city"},
	} {
		t.Run(name, func(t *testing.T) { clientWalk(t, c) })
	}
}

// walkClient is the honest web client of clientWalk.
type walkClient struct {
	c          walkCase
	mv         move.Mover
	seq, local uint32
	kick       geom.Pt // added to the next report
}

// begin (re)starts the client's motion from where it stands.
func (w *walkClient) begin(terr move.Terrain) {
	w.local++
	if w.c.angle != 0 {
		w.mv.Direction(w.local, w.c.angle, move.Free)
		return
	}
	w.mv.Path(w.local, []geom.Pt{w.c.end}, terr, move.Free)
}

// intent is the next move intent with the predicted (or kicked) position.
func (w *walkClient) intent() *pb.Envelope {
	w.seq++
	at := geom.Pt{X: w.mv.Pos().X + w.kick.X, Y: w.mv.Pos().Y + w.kick.Y}
	w.kick = geom.Pt{}
	if w.c.angle == 0 {
		return pathIntent(w.seq, at, w.c.end)
	}
	return &pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: w.seq,
		Mode:             &pb.MoveIntent_Direction{Direction: &pb.Direction{AngleMdeg: w.c.angle}},
		ReportedPosition: &pb.Vec2{XMm: int32(at.X), YMm: int32(at.Y)}}}}
}

// clientWalk joins character 9 on c.from at c.start and walks it like the
// web client; any correction but the gate's handoff lock (and the one
// kickAt asks for) fails. It must end on c.dest (c.from: standing at c.end).
func clientWalk(t *testing.T, c walkCase) {
	t.Helper()
	r := regionHarness(t, c.from, c.start)
	_, maps := regionRuntime(t)
	terr := maps[string(c.from)]
	gate, _ := terr.Marker(c.gate)
	e, _ := r.playerOn(c.from, 9)
	speed := e.Speed()
	w := &walkClient{c: c, mv: move.NewMover(c.start, 0, 0)}
	w.begin(terr)
	var clock num.Millis
	var up *pb.Envelope // sent this tick, delivered with the next
	corrected := false
	for i := 0; i < 1200 && r.mapOf(9) == c.from; i++ {
		if up != nil {
			r.resend(up)
			up = nil
		}
		if c.kickAt != 0 && i == c.kickAt {
			w.kick = kickAhead
		}
		if (i%4 == 0 || w.kick != geom.Pt{}) && w.mv.Moving() {
			up = w.intent()
		}
		for k := 1; k <= 5; k++ {
			w.mv.Step(clock+num.Millis(10*k), speed, terr, move.Free)
		}
		clock += 50
		r.step()
		time.Sleep(time.Millisecond)
		for _, f := range r.dl.take("c-9") {
			corr := f.GetWorldTickUpdate().GetCorrection()
			if corr == nil {
				continue
			}
			p := geom.Pt{X: int64(corr.GetPosition().GetXMm()), Y: int64(corr.GetPosition().GetYMm())}
			if c.gate != "" && corr.GetReason() == pb.CorrectionReason_CORRECTION_REASON_ACTION_LOCKED &&
				geom.InCircle(gate.Center, gate.RadiusMM, p) {
				continue
			}
			if c.kickAt != 0 && i >= c.kickAt && !corrected {
				// Take the correction as the client does and walk on from there.
				corrected = true
				w.mv.Place(p)
				w.begin(terr)
				up = w.intent()
				continue
			}
			srv, _ := r.playerOn(c.from, 9)
			t.Fatalf("tick %d: correction %v to %v, client at %v, server at %v", i, corr.GetReason(), p, w.mv.Pos(), srv.Move.Pos())
		}
		if c.dest == c.from && !w.mv.Moving() {
			r.settle(10)
			if srv, _ := r.playerOn(c.from, 9); srv.Move.Pos() != c.end {
				t.Fatalf("client stopped at %v, server at %v, want %v", w.mv.Pos(), srv.Move.Pos(), c.end)
			}
			return
		}
	}
	if c.kickAt != 0 && !corrected {
		t.Fatalf("the report 6 m ahead at tick %d was never corrected", c.kickAt)
	}
	if c.dest != c.from && !r.waitMap(9, c.dest, 400) {
		srv, _ := r.playerOn(c.from, 9)
		t.Fatalf("never reached %s; on %s, server at %v, client at %v", c.dest, r.mapOf(9), srv.Move.Pos(), w.mv.Pos())
	}
}
