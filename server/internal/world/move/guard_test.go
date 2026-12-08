package move_test

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
)

const (
	reasonBudget = pb.CorrectionReason_CORRECTION_REASON_BUDGET
	reasonJump   = pb.CorrectionReason_CORRECTION_REASON_JUMP
	reasonLag    = pb.CorrectionReason_CORRECTION_REASON_LAG
	reasonDrift  = pb.CorrectionReason_CORRECTION_REASON_DRIFT
)

var formalAC struct {
	once sync.Once
	ac   bind.AntiCheat
	err  error
}

// formalRules binds anti_cheat_rules from the repository configuration at
// 20 Hz.
func formalRules(t testing.TB) move.GuardRules {
	t.Helper()
	formalAC.once.Do(func() {
		data := filepath.Join("..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			formalAC.err = err
			return
		}
		l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))}
		snap, err := l.Load(filepath.Join(data, "config"))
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
	return r
}

// Every movement parameter comes from anti_cheat_rules (P1-A04 实现 1).
func TestGuardRulesFromConfig(t *testing.T) {
	r := formalRules(t)
	if r.Budget != budgetRules {
		t.Errorf("budget %+v, want %+v", r.Budget, budgetRules)
	}
	if r.Lag != 1000 || r.Correction != 1000 || r.PathMaxPoints != 32 {
		t.Errorf("lag %d correction %d path max %d", r.Lag, r.Correction, r.PathMaxPoints)
	}
	want := []move.SpeedWindow{{Window: 10000, Count: 3}, {Window: 60000, Count: 10, Disconnect: true}}
	if len(r.Windows) != 2 || r.Windows[0] != want[0] || r.Windows[1] != want[1] {
		t.Errorf("windows %+v, want %+v", r.Windows, want)
	}
	if r.History != 41 {
		t.Errorf("history %d, want 41 (2 × 1000 ms at 20 Hz, both ends)", r.History)
	}
}

const speed = 5000 // mm/s; cap 6000 mm

var home = geom.Pt{X: 100_000, Y: 100_000}

func east(mm int64) geom.Pt { return geom.Pt{X: home.X + mm, Y: home.Y} }

func newGuard(t *testing.T) (*move.Guard, *move.GuardRules) {
	t.Helper()
	r := formalRules(t)
	g := &move.Guard{}
	g.Init(&r, home, 0, speed)
	return g, &r
}

// A reported position within client_correction_m of the authority is
// consistent: no correction; the claimed 0.9 m is a client displacement and
// is charged.
func TestGuardWithinCorrection(t *testing.T) {
	g, r := newGuard(t)
	v := g.Check(r, 50, speed, home, east(900), false, open)
	if v.Reason != 0 || v.Rejected || g.Balance() != 5100 {
		t.Fatalf("verdict %+v balance %d", v, g.Balance())
	}
}

// SEC-001: a segment longer than the balance is rejected and pulled back to
// the authoritative position.
func TestGuardSegmentOverBalanceRejectedSEC001(t *testing.T) {
	g, r := newGuard(t)
	if v := g.Check(r, 50, speed, home, east(4000), false, open); v.Reason != reasonDrift || v.Rejected || g.Balance() != 2000 {
		t.Fatalf("4 m within a 6 m bucket: %+v balance %d", v, g.Balance())
	}
	v := g.Check(r, 60, speed, home, east(6500), false, open)
	if v.Reason != reasonBudget || !v.Rejected || !v.Violation {
		t.Fatalf("2.5 m over a 2 m balance: %+v", v)
	}
	// From the last claim; 10 ms of refill at 5.5 mm/ms = 55 mm.
	if v.From != east(4000) || v.To != east(6500) || v.Allowed != 2055 || v.Actual != 2500 {
		t.Fatalf("detail %+v", v)
	}
}

// SEC-001: packets held for 800 ms and sent at once with the distance the
// speed allows are not rejected; a burst beyond the cap is rejected from the
// segment that overruns the balance.
func TestGuardHeldPacketsSEC001(t *testing.T) {
	g, r := newGuard(t)
	for k := int64(1); k <= 16; k++ { // 16 × 250 mm = 4 m = 800 ms at 5 m/s
		if v := g.Check(r, 800, speed, home, east(250*k), false, open); v.Rejected {
			t.Fatalf("held packet %d (%d mm): %+v", k, 250*k, v)
		}
	}
	g, r = newGuard(t)
	var first int64
	for k := int64(1); k <= 28; k++ { // up to 7 m, beyond the 6 m cap
		v := g.Check(r, 800, speed, home, east(250*k), false, open)
		if v.Rejected && first == 0 {
			first = 250 * k
		}
		if first != 0 && !v.Rejected {
			t.Fatalf("segment %d mm accepted after %d mm was rejected", 250*k, first)
		}
	}
	// 24 segments of 250 mm spend the 6 m cap exactly; the 25th overruns.
	if first != 6250 {
		t.Fatalf("first rejected at %d mm, want 6250", first)
	}
}

// SEC-001: a coordinate jump beyond a full bucket is JUMP.
func TestGuardJumpSEC001(t *testing.T) {
	g, r := newGuard(t)
	v := g.Check(r, 50, speed, home, east(20_000), false, open)
	if v.Reason != reasonJump || !v.Rejected || !v.Violation {
		t.Fatalf("20 m jump: %+v", v)
	}
}

// SEC-004: an overrun more than lag_threshold_ms after the last accepted
// report is LAG: pulled back, not counted.
func TestGuardLagSEC004(t *testing.T) {
	g, r := newGuard(t)
	g.Check(r, 100, speed, home, home, false, open) // accepted at 100
	v := g.Check(r, 1200, speed, home, east(20_000), false, open)
	if v.Reason != reasonLag || !v.Rejected || v.Violation || v.SinceAccept != 1100 {
		t.Fatalf("after 1100 ms: %+v", v)
	}
	g.Check(r, 1300, speed, home, home, false, open)
	if v := g.Check(r, 1400, speed, home, east(20_000), false, open); v.Reason != reasonJump {
		t.Fatalf("100 ms after an accepted report: %+v", v)
	}
}

// The client's report is compared with the authority's recent path, not only
// its current point: a report one latency behind a walking entity is
// consistent.
func TestGuardComparesRecentPath(t *testing.T) {
	g, r := newGuard(t)
	for k := int64(1); k <= 20; k++ { // walk east 250 mm per tick for 1 s
		g.Record(east(250*k), num.Millis(50*k))
	}
	if v := g.Check(r, 1000, speed, home, east(2000), false, open); v.Reason != 0 {
		t.Fatalf("report 600 ms behind: %+v", v)
	}
}

// A drift within the budget is corrected and charged once; reports sent
// before the correction can arrive are not charged again.
func TestGuardDriftChargedOnce(t *testing.T) {
	g, r := newGuard(t)
	off := geom.Pt{X: home.X, Y: home.Y + 3000}
	if v := g.Check(r, 50, speed, home, off, false, open); v.Reason != reasonDrift || g.Balance() != 3000 {
		t.Fatalf("3 m drift: %+v balance %d", v, g.Balance())
	}
	if v := g.Check(r, 100, speed, home, off, false, open); v.Reason != 0 || g.Balance() != 3000+275 {
		t.Fatalf("same drift before the correction arrives: %+v balance %d", v, g.Balance())
	}
}

// Server teleports and skill displacement do not charge the player's
// budget; reports from the old place are ignored until the client follows.
func TestGuardServerPlacementNotCharged(t *testing.T) {
	g, r := newGuard(t)
	far := geom.Pt{X: 500_000, Y: 500_000}
	g.Placed(r, far, 100)
	if v := g.Check(r, 150, speed, home, home, false, open); v.Rejected || g.Balance() != 6000 {
		t.Fatalf("old place after a teleport: %+v balance %d", v, g.Balance())
	}
	if v := g.Check(r, 400, speed, home, far, false, open); v.Reason != 0 {
		t.Fatalf("client at the new place: %+v", v)
	}
	if v := g.Check(r, 450, speed, home, home, false, open); v.Reason != reasonJump {
		t.Fatalf("back at the old place after following: %+v", v)
	}
}

// Speed windows: 3 non-LAG rejections in 10 s raise a signal (once per
// window); 10 in 60 s ask for a disconnect. Nothing bans.
func TestGuardSpeedWindows(t *testing.T) {
	g, r := newGuard(t)
	var signals, disconnects []int
	for k := 1; k <= 10; k++ {
		now := num.Millis(k * 4000)
		g.Check(r, now-100, speed, home, home, false, open) // keeps the last acceptance recent
		v := g.Check(r, now, speed, home, east(20_000), false, open)
		if !v.Violation {
			t.Fatalf("jump %d not a violation: %+v", k, v)
		}
		if v.Signal {
			signals = append(signals, k)
		}
		if v.Disconnect {
			disconnects = append(disconnects, k)
		}
	}
	// 4 s apart: the 10 s window first holds 3 at k=3 (4, 8, 12 s); the
	// 60 s window holds 10 at k=10 (4…40 s).
	if len(signals) == 0 || signals[0] != 3 {
		t.Fatalf("signals at %v, want the first at the 3rd rejection", signals)
	}
	if len(disconnects) != 1 || disconnects[0] != 10 {
		t.Fatalf("disconnects at %v, want once at the 10th", disconnects)
	}
}

// walked records 30 ticks (1.5 s) of walking east at 5 m/s from home, the
// client claiming the same positions.
func walked(t *testing.T) (*move.Guard, *move.GuardRules) {
	g, r := newGuard(t)
	for k := int64(1); k <= 30; k++ {
		g.Check(r, num.Millis(50*k), speed, east(250*(k-1)), east(250*k), false, open)
		g.Record(east(250*k), num.Millis(50*k))
	}
	return g, r
}

// At a change of motion (new direction, stop, polyline) the leg starts where
// the client turned when that point lies on the authority's recent path no
// more than lag_threshold_ms back: the client turned there one latency ago,
// and starting the server's leg anywhere else leaves the two paths
// parallel, drifting apart after every correction. The server then runs
// the new leg for the time it rewound (Rewind), so it loses no time.
// Rewinding is free; a point beside or beyond the path costs its distance
// from it. A repeated input never moves the leg.
func TestGuardAdoptsTurnPoint(t *testing.T) {
	at := east(7500)
	for _, c := range []struct {
		name   string
		rep    geom.Pt
		change bool
		adopt  bool
		rewind num.Millis
	}{
		{"turn 2.5 m back on the path", east(5000), true, true, 500},
		{"repeated input", east(5000), false, false, 0},
		{"turn 1.1 s back (beyond lag_threshold_ms)", east(2000), true, false, 0},
		{"turn 0.8 m beyond the path", east(8300), true, true, 0},
		{"turn 0.6 m beside the path", geom.Pt{X: home.X + 6000, Y: home.Y + 600}, true, true, 300},
	} {
		g, r := walked(t)
		v := g.Check(r, 1500, speed, at, c.rep, c.change, open)
		if v.Adopt != c.adopt || v.Rewind != c.rewind || v.Reason != 0 {
			t.Errorf("%s: %+v", c.name, v)
		}
	}
	g, r := walked(t)
	if v := g.Check(r, 1500, speed, at, geom.Pt{X: home.X + 6000, Y: home.Y + 3000}, true, open); v.Adopt || v.Reason != reasonDrift {
		t.Errorf("turn 3 m off the path: %+v", v)
	}
}

// DRIFT 4.4 m (WASD 来回走): a stop adopted 0.5 m back on the path, the
// server standing there, then a start whose claim is 0.1 m on. The claim
// also lies on the 0.5 m the server overshot before the stop, but that leg
// was left: the rewind is measured from the adopted stop on, where the
// server stood still until now, so it is 0. Taking it from the overshoot
// counted the standstill as walking time and put the server ahead by it,
// more with every stop and start, until past lag_threshold_ms nothing was
// adopted any more and the next turn drifted.
func TestGuardRestartAfterStopRewindsNothing(t *testing.T) {
	g, r := walked(t)
	if v := g.Check(r, 1550, speed, east(7500), east(7000), true, open); !v.Adopt || v.Rewind != 100 {
		t.Fatalf("stop: %+v", v)
	}
	for now := num.Millis(1550); now <= 2000; now += 50 {
		g.Record(east(7000), now)
	}
	if v := g.Check(r, 2050, speed, east(7000), east(7100), true, open); !v.Adopt || v.Rewind != 0 || v.Reason != 0 {
		t.Fatalf("start after the stop: %+v, want adopted with no rewind", v)
	}
}
