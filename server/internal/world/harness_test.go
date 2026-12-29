package world

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

var epoch = time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)

var formal struct {
	once sync.Once
	snap *gamedata.Snapshot
	w01  *mapdata.Map
	// rng is the default test range field data/maps/test_range (P1-D15
	// follow-up) and rngHash its bake's content hash.
	rng     *mapdata.Map
	rngHash string
	err     error
}

// formalWorld loads the repository configuration and bakes w01 in process.
func formalWorld(tb testing.TB) (*gamedata.Snapshot, *mapdata.Map) {
	tb.Helper()
	f := &formal
	f.once.Do(func() {
		data := filepath.Join("..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			f.err = err
			return
		}
		if f.snap, err = (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(epoch)}).Load(filepath.Join(data, "config")); err != nil {
			f.err = err
			return
		}
		src, err := os.ReadFile(filepath.Join(data, "maps", "w01", "map.yaml"))
		if err != nil {
			f.err = err
			return
		}
		res, err := mapbake.Bake(src, mapbake.Rules{})
		if err != nil {
			f.err = err
			return
		}
		sc, err := mapdata.SceneOf(f.snap, "w01")
		if err != nil {
			f.err = err
			return
		}
		if f.w01, f.err = mapdata.Load(res.Bake, mapdata.Options{Scene: sc, Source: src}); f.err != nil {
			return
		}
		f.rng, f.rngHash, f.err = bakeRange(filepath.Join(data, "maps", "test_range", "map.yaml"))
	})
	if f.err != nil {
		tb.Fatal(f.err)
	}
	return f.snap, f.w01
}

// bakeRange bakes and loads the test range field at file.
func bakeRange(file string) (*mapdata.Map, string, error) {
	src, err := os.ReadFile(file)
	if err != nil {
		return nil, "", err
	}
	res, err := mapbake.Bake(src, mapbake.Rules{})
	if err != nil {
		return nil, "", err
	}
	var head struct {
		Hash string `json:"content_hash"`
	}
	if err := json.Unmarshal(res.Bake, &head); err != nil {
		return nil, "", err
	}
	m, err := mapdata.LoadTestRange(res.Bake, src)
	return m, head.Hash, err
}

// formalRuntime is the formally wired runtime on w01 (active templates).
func formalRuntime(tb testing.TB, opt Options) *Runtime {
	tb.Helper()
	snap, w01 := formalWorld(tb)
	opt.Maps = []MapInput{{Map: w01, ContentHash: "w01-hash"}, {Map: formal.rng, ContentHash: formal.rngHash}}
	r, err := Assemble(snap, opt)
	if err != nil {
		tb.Fatal(err)
	}
	return r
}

// memStore is an in-memory port.StateStore; down makes every call fail and
// block holds Save until released.
type memStore struct {
	mu    sync.Mutex
	rows  map[port.CharacterID]port.CharacterState
	saves []port.CharacterState
	down  bool
	block chan struct{}
}

func newMemStore() *memStore { return &memStore{rows: map[port.CharacterID]port.CharacterState{}} }

func (m *memStore) Load(_ context.Context, c port.CharacterID) (port.CharacterState, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.down {
		return port.CharacterState{}, false, errors.New("database down")
	}
	st, ok := m.rows[c]
	return st, ok, nil
}

func (m *memStore) Save(_ context.Context, st port.CharacterState) (bool, error) {
	if m.block != nil {
		<-m.block
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.down {
		return false, errors.New("database down")
	}
	m.saves = append(m.saves, st)
	if old, ok := m.rows[st.Character]; ok && old.SnapshotUnixMs >= st.SnapshotUnixMs {
		return false, nil
	}
	m.rows[st.Character] = st
	return true, nil
}

func (m *memStore) row(c port.CharacterID) (port.CharacterState, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.rows[c]
	return st, ok
}

// frames records downlink frames per connection.
type frames struct {
	mu  sync.Mutex
	got map[port.ConnID][]*pb.Envelope
	// dropped are the connections disconnected, with the code.
	dropped map[port.ConnID]pb.ErrorCode
}

func (f *frames) Send(c port.ConnID, out port.Outbound) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.got == nil {
		f.got = map[port.ConnID][]*pb.Envelope{}
	}
	f.got[c] = append(f.got[c], out.Envelope)
	return nil
}

func (f *frames) Disconnect(c port.ConnID, code pb.ErrorCode, _ string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dropped == nil {
		f.dropped = map[port.ConnID]pb.ErrorCode{}
	}
	f.dropped[c] = code
}

func (f *frames) droppedCode(c port.ConnID) (pb.ErrorCode, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	code, ok := f.dropped[c]
	return code, ok
}

func (f *frames) take(c port.ConnID) []*pb.Envelope {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.got[c]
	delete(f.got, c)
	return out
}

// events records telemetry.
type events struct {
	mu  sync.Mutex
	got []telemetry.Event
}

func (e *events) Emit(ev telemetry.Event) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.got = append(e.got, ev)
	return nil
}

func (e *events) named(name string) []telemetry.Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []telemetry.Event
	for _, ev := range e.got {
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

// harness drives a Service on a fake clock: every step advances one tick
// and pumps every map loop.
type harness struct {
	t     testing.TB
	clk   *clock.Fake
	s     *Service
	store *memStore
	dl    *frames
	ev    *events
	rt    *Runtime
}

func newFakeClock() *clock.Fake { return clock.NewFake(epoch) }

func newHarness(t testing.TB, store *memStore, at time.Time) *harness {
	t.Helper()
	rt := formalRuntime(t, Options{})
	h := &harness{t: t, clk: clock.NewFake(at), store: store, dl: &frames{}, ev: &events{}, rt: rt}
	h.s = h.service()
	return h
}

func (h *harness) service() *Service {
	h.t.Helper()
	s, err := NewService(Deps{Clock: h.clk, Downlink: h.dl, Store: h.store, Telemetry: h.ev, Runtime: h.rt})
	if err != nil {
		h.t.Fatal(err)
	}
	return s
}

func (h *harness) step() {
	h.clk.Advance(50 * time.Millisecond)
	for _, z := range h.s.loops() {
		z.Pump()
	}
}

func (h *harness) steps(n int) {
	for range n {
		h.step()
	}
}

// await runs fn (a blocking Service call) and steps the loops until it
// returns.
func await[T any](h *harness, fn func() (T, error)) (T, error) {
	h.t.Helper()
	type res struct {
		v   T
		err error
	}
	ch := make(chan res, 1)
	go func() {
		v, err := fn()
		ch <- res{v, err}
	}()
	for i := 0; ; i++ {
		select {
		case r := <-ch:
			return r.v, r.err
		default:
		}
		if i > 2000 {
			h.t.Fatal("service call never returned")
		}
		h.step()
		time.Sleep(time.Millisecond)
	}
}

func (h *harness) join(c port.CharacterID, conn port.ConnID) (port.JoinResult, error) {
	return await(h, func() (port.JoinResult, error) {
		return h.s.Join(context.Background(), port.JoinRequest{Character: c, Conn: conn, RequestID: "enter",
			Profile: port.Profile{Account: 7, Name: "青云", ClassID: "qmj", AppearanceID: "p1"}})
	})
}

func (h *harness) leave(c port.CharacterID, conn port.ConnID, r port.LeaveReason) (port.LeaveResult, error) {
	return await(h, func() (port.LeaveResult, error) {
		return h.s.Leave(context.Background(), c, conn, r)
	})
}

// onLoop runs fn on character c's map loop and waits for it.
func (h *harness) onLoop(c port.CharacterID, fn func(zone.Tick)) {
	h.t.Helper()
	in := h.s.instances[h.rt.spawnMap]
	done := make(chan struct{})
	if err := in.z.Exec(func(t zone.Tick) { fn(t); close(done) }); err != nil {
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
