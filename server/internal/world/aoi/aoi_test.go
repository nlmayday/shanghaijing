package aoi_test

import (
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/aoi"
)

var formal struct {
	once sync.Once
	rt   bind.WorldRuntime
	err  error
}

// config builds the AOI from WORLD-RUNTIME-V1 (aoi_enter_radius_m 40,
// aoi_leave_radius_m 44) on a 1 km map.
func config(tb testing.TB) aoi.Config {
	tb.Helper()
	formal.once.Do(func() {
		data := filepath.Join("..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			formal.err = err
			return
		}
		snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))}).
			Load(filepath.Join(data, "config"))
		if err != nil {
			formal.err = err
			return
		}
		formal.rt, formal.err = bind.BindWorldRuntime(snap)
	})
	if formal.err != nil {
		tb.Fatal(formal.err)
	}
	return aoi.Config{Enter: int64(formal.rt.AOIEnterRadius), Leave: int64(formal.rt.AOILeaveRadius),
		Size: geom.Pt{X: 1_000_000, Y: 1_000_000}}
}

func newAOI(tb testing.TB) *aoi.AOI {
	tb.Helper()
	a, err := aoi.New(config(tb))
	if err != nil {
		tb.Fatal(err)
	}
	return a
}

var origin = geom.Pt{X: 500_000, Y: 500_000}

// pair is an observer at origin and a target dx millimetres east.
func pair(dx int64) []aoi.Object {
	return []aoi.Object{{ID: 1, Pos: origin, Observer: true}, {ID: 2, Pos: geom.Pt{X: origin.X + dx, Y: origin.Y}}}
}

func count(evs []aoi.Event) (enter, leave int) {
	for _, e := range evs {
		if e.Enter {
			enter++
		} else {
			leave++
		}
	}
	return enter, leave
}

// 45 m → 39.9 m enters once; 43.9 m does not leave; 44.1 m leaves once.
func TestHysteresis(t *testing.T) {
	a := newAOI(t)
	for _, c := range []struct {
		dx           int64
		enter, leave int
	}{{45_000, 0, 0}, {39_900, 1, 0}, {43_900, 0, 0}, {44_100, 0, 1}, {43_900, 0, 0}} {
		evs := a.Update(pair(c.dx))
		if e, l := count(evs); e != c.enter || l != c.leave {
			t.Fatalf("at %d mm: %d enters %d leaves (%v), want %d and %d", c.dx, e, l, evs, c.enter, c.leave)
		}
	}
	if evs := a.Update(pair(39_900)); len(evs) != 1 || evs[0] != (aoi.Event{Observer: 1, Target: 2, Enter: true}) {
		t.Fatalf("re-enter: %v", evs)
	}
	if v := a.Visible(1); len(v) != 1 || v[0] != 2 {
		t.Fatalf("visible %v", v)
	}
}

// Jittering 100 times between 40 and 44 m enters and leaves at most once.
func TestJitterBetweenRadii(t *testing.T) {
	a := newAOI(t)
	a.Update(pair(45_000))
	var enters, leaves int
	for i := 0; i < 100; i++ {
		for _, dx := range []int64{40_000, 44_000} {
			e, l := count(a.Update(pair(dx)))
			enters += e
			leaves += l
		}
	}
	if enters > 1 || leaves > 1 {
		t.Fatalf("%d enters %d leaves", enters, leaves)
	}
}

// A disappearing target leaves; a disappearing observer's view is dropped.
func TestRemoval(t *testing.T) {
	a := newAOI(t)
	a.Update(pair(10_000))
	evs := a.Update([]aoi.Object{{ID: 1, Pos: origin, Observer: true}})
	if len(evs) != 1 || evs[0] != (aoi.Event{Observer: 1, Target: 2}) {
		t.Fatalf("target removed: %v", evs)
	}
	a.Update(pair(10_000))
	if evs := a.Update([]aoi.Object{{ID: 2, Pos: origin}}); len(evs) != 0 || a.Visible(1) != nil {
		t.Fatalf("observer removed: %v visible %v", evs, a.Visible(1))
	}
}

// The view depends on server positions only: nothing the client sends
// carries a window size, resolution, quality or view distance (04_ux/02
// §2: window size never widens the AOI), and Update takes only positions.
func TestNoClientViewFields(t *testing.T) {
	bad := regexp.MustCompile(`viewport|window|resolution|graphic|render|fov|screen|zoom|view_|aoi|dpi|camera|quality`)
	seen := map[protoreflect.FullName]bool{}
	var walk func(md protoreflect.MessageDescriptor)
	walk = func(md protoreflect.MessageDescriptor) {
		if seen[md.FullName()] {
			return
		}
		seen[md.FullName()] = true
		fields := md.Fields()
		for i := 0; i < fields.Len(); i++ {
			f := fields.Get(i)
			if md.FullName() == "shj.v1.Envelope" && (f.Number() < 100 || f.Number() > 199) {
				continue // only the world upstream payloads (100–199) and what they contain
			}
			if bad.MatchString(string(f.Name())) {
				t.Errorf("%s.%s: a client-side view field", md.FullName(), f.Name())
			}
			if m := f.Message(); m != nil {
				walk(m)
			}
		}
	}
	walk((&pb.Envelope{}).ProtoReflect().Descriptor())
	walk((&pb.HandshakeRequest{}).ProtoReflect().Descriptor())
	if len(seen) < 3 {
		t.Fatalf("walked only %d messages", len(seen))
	}
}

// rng is the test's deterministic random source (no math/rand in world).
type rng uint64

func (x *rng) next() uint64 {
	*x ^= *x << 13
	*x ^= *x >> 7
	*x ^= *x << 17
	return uint64(*x)
}

// brute is the reference: views by checking every pair.
type brute struct {
	enter, leave int64
	views        map[aoi.ID][]aoi.ID
}

func (b *brute) update(objs []aoi.Object) []aoi.Event {
	var evs []aoi.Event
	next := map[aoi.ID][]aoi.ID{}
	for _, o := range objs {
		if !o.Observer {
			continue
		}
		old := b.views[o.ID]
		var v []aoi.ID
		for _, t := range objs {
			if t.ID == o.ID {
				continue
			}
			d := geom.Dist2(o.Pos, t.Pos)
			_, was := slices.BinarySearch(old, t.ID)
			if d <= b.enter*b.enter || (was && d <= b.leave*b.leave) {
				v = append(v, t.ID)
			}
		}
		for _, t := range v {
			if _, was := slices.BinarySearch(old, t); !was {
				evs = append(evs, aoi.Event{Observer: o.ID, Target: t, Enter: true})
			}
		}
		for _, t := range old {
			if _, still := slices.BinarySearch(v, t); !still {
				evs = append(evs, aoi.Event{Observer: o.ID, Target: t})
			}
		}
		next[o.ID] = v
	}
	b.views = next
	slices.SortFunc(evs, func(x, y aoi.Event) int {
		if x.Observer != y.Observer {
			return int(x.Observer) - int(y.Observer)
		}
		return int(x.Target) - int(y.Target)
	})
	return evs
}

// walkers are n entities (every third one not an observer) on a 300 m
// square, each stepping up to ±1.25 m per axis per tick.
func walkers(n int, r *rng) []aoi.Object {
	objs := make([]aoi.Object, n)
	for i := range objs {
		objs[i] = aoi.Object{ID: aoi.ID(i + 1), Observer: i%3 != 2,
			Pos: geom.Pt{X: 350_000 + int64(r.next()%300_000), Y: 350_000 + int64(r.next()%300_000)}}
	}
	return objs
}

func step(objs []aoi.Object, r *rng) {
	for i := range objs {
		p := &objs[i].Pos
		p.X = min(max(p.X+int64(r.next()%2501)-1250, 0), 1_000_000)
		p.Y = min(max(p.Y+int64(r.next()%2501)-1250, 0), 1_000_000)
	}
}

// 200 entities walking randomly for 1000 ticks: the grid gives exactly
// the events and views of the pairwise check.
func TestGridMatchesBruteForce(t *testing.T) {
	cfg := config(t)
	a := newAOI(t)
	b := &brute{enter: cfg.Enter, leave: cfg.Leave}
	r := rng(0x5eed)
	objs := walkers(200, &r)
	var total int
	for tick := 0; tick < bruteTicks; tick++ {
		got, want := a.Update(objs), b.update(objs)
		if !slices.Equal(got, want) {
			t.Fatalf("tick %d: grid %d events, brute %d", tick, len(got), len(want))
		}
		total += len(got)
		step(objs, &r)
	}
	for _, o := range objs {
		if o.Observer && !slices.Equal(a.Visible(o.ID), b.views[o.ID]) {
			t.Fatalf("view of %d differs", o.ID)
		}
	}
	if total < bruteTicks {
		t.Fatalf("only %d events in %d ticks; the sample does not exercise the edges", total, bruteTicks)
	}
}

// BenchmarkAOI200 is one update of 200 moving entities, every one an
// observer (P1-A06 完成标准: at most 2 ms, engineering initial value).
func BenchmarkAOI200(b *testing.B) {
	a := newAOI(b)
	r := rng(0xbe9c)
	objs := walkers(200, &r)
	for i := range objs {
		objs[i].Observer = true
	}
	for i := 0; i < 20; i++ { // warm the buffers
		a.Update(objs)
		step(objs, &r)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		step(objs, &r)
		a.Update(objs)
	}
}

// Once warmed up an update allocates nothing (AGENTS.md §5 hot path).
func TestUpdateAllocs(t *testing.T) {
	a := newAOI(t)
	r := rng(0xa110c)
	objs := walkers(200, &r)
	for i := 0; i < 200; i++ {
		a.Update(objs)
		step(objs, &r)
	}
	allocs := testing.AllocsPerRun(50, func() {
		step(objs, &r)
		a.Update(objs)
	})
	if allocs != 0 {
		t.Fatalf("%.1f allocs per update", allocs)
	}
}

func TestNewRejectsBadConfig(t *testing.T) {
	for _, c := range []aoi.Config{{Enter: 0, Leave: 1, Size: geom.Pt{X: 1, Y: 1}}, {Enter: 5, Leave: 4, Size: geom.Pt{X: 1, Y: 1}},
		{Enter: 1, Leave: 1}} {
		if _, err := aoi.New(c); err == nil {
			t.Errorf("config %+v accepted", c)
		}
	}
}
