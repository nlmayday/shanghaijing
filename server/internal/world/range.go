package world

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Private test range instances (P1-A19, TR-01, DEC-2026-110). A range is
// its own map loop (single writer) and scene, owned by the GM session that
// opened it: only that session's commands reach it, and it closes when the
// session closes it, when the session ends, or after RangeIdle without a GM
// command on it or a command of a character in it. Its scene is a test
// range: everything there carries the test mark, kills grant nothing,
// deaths cost nothing, dummies stand up again, and no world state of it
// is ever saved. How characters enter and leave is in transfer.go.

const (
	// DefaultRangeMap is the default range map: flat ground without
	// obstacles, not a baked map (OpenRangeRequest.map_id empty). A range
	// with obstacles copies the geometry of a map the runtime runs.
	DefaultRangeMap port.MapID = "test_range"
	// DefaultRangeIdle is the placeholder idle time until
	// WORLD-RUNTIME-V1 has a key for it (D line request, P1-A19).
	DefaultRangeIdle = 30 * time.Minute
	// rangeArenaSide is the default range's side in millimetres (a tool
	// size, not a gameplay value): wider than the view, so a whole fight
	// fits.
	rangeArenaSide = 100_000
	// maxRanges bounds the open ranges (each is a goroutine and a scene).
	maxRanges = 64
	// rangeSweepEvery is how often Run checks the idle times.
	rangeSweepEvery = time.Second
)

// arena is the default range's flat ground.
type arena struct{}

func (arena) Size() geom.Pt { return geom.Pt{X: rangeArenaSide, Y: rangeArenaSide} }
func (arena) Standable(p geom.Pt) bool {
	return p.X >= 0 && p.Y >= 0 && p.X <= rangeArenaSide && p.Y <= rangeArenaSide
}
func (arena) SegmentBlocked(_, _ geom.Pt) bool { return false }

// rangeInfo is a range instance's ownership and idle clock.
type rangeInfo struct {
	owner string // GM session ID
	clk   clock.Clock
	idle  time.Duration
	// expire is the absolute idle expiry (Unix ms); closing is set once
	// the range stops taking commands.
	expire  atomic.Int64
	closing atomic.Bool
	cancel  context.CancelFunc
}

// touch pushes the idle expiry back from now.
func (r *rangeInfo) touch() {
	if r != nil {
		r.expire.Store(r.clk.Now().Add(r.idle).UnixMilli())
	}
}

// rangeBook is the open ranges by owning session (guarded by rmu).
type rangeBook struct {
	next      uint64
	bySession map[string]*instance
}

// loops are every running instance's loop.
func (s *Service) loops() []*zone.Zone {
	s.rmu.RLock()
	defer s.rmu.RUnlock()
	out := make([]*zone.Zone, 0, len(s.byID))
	for _, in := range s.byID {
		out = append(out, in.z)
	}
	return out
}

// instanceByID is a running instance that takes commands.
func (s *Service) instanceByID(id port.MapInstanceID) (*instance, bool) {
	s.rmu.RLock()
	in, ok := s.byID[id]
	s.rmu.RUnlock()
	if !ok || (in.rng != nil && in.rng.closing.Load()) {
		return nil, false
	}
	return in, true
}

func unavailable(id string) error {
	return port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, "instance %q does not run", id)
}

// OpenRange implements gmapi.WorldDebugger: a GM session of a debug build
// opens one range; a second call returns the range it has.
func (s *Service) OpenRange(_ context.Context, by port.GMCaller, req *pb.OpenRangeRequest) (*pb.OpenRangeResponse, error) {
	rt := s.deps.Runtime
	switch {
	case rt == nil || !rt.debug:
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_DEBUG_DISABLED, "test ranges are off in this build")
	case by.SessionID == "":
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "test ranges need a GM session")
	}
	mapID := port.MapID(req.GetMapId())
	if mapID == "" {
		mapID = DefaultRangeMap
	}
	if _, ok := rt.maps[mapID]; !ok && mapID != DefaultRangeMap {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN, "range map %q", mapID)
	}
	s.rmu.Lock()
	defer s.rmu.Unlock()
	if in, ok := s.ranges.bySession[by.SessionID]; ok {
		in.rng.touch()
		return rangeReply(in), nil
	}
	if len(s.ranges.bySession) >= maxRanges {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, "%d test ranges open", maxRanges)
	}
	s.ranges.next++
	in, err := s.newRange(mapID, by.SessionID, s.ranges.next)
	if err != nil {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "open range: %v", err)
	}
	if s.ranges.bySession == nil {
		s.ranges.bySession = map[string]*instance{}
	}
	s.ranges.bySession[by.SessionID], s.byID[in.id] = in, in
	s.startLoop(in)
	return rangeReply(in), nil
}

func rangeReply(in *instance) *pb.OpenRangeResponse {
	return &pb.OpenRangeResponse{MapInstanceId: string(in.id), IdleExpireUnixMs: in.rng.expire.Load()}
}

// newRange builds range n of mapID: the flat arena or a copy of a run
// map's geometry without its spawn pools; no periodic snapshots. Its loop
// runs on a range clock (time control, TR-20), its scene keeps settlement
// details and a combat event stream, and its inputs are recorded (P1-A20).
func (s *Service) newRange(mapID port.MapID, owner string, n uint64) (*instance, error) {
	rt := s.deps.Runtime
	id := port.MapInstanceID(fmt.Sprintf("%s#r%d", mapID, n))
	in := &instance{id: id, mapID: mapID, logs: newLogHub(), events: newEventHub(), rec: newRecorder(rt, mapID, id),
		rng: &rangeInfo{owner: owner, clk: s.deps.Clock, idle: rt.rangeIdle}}
	in.logs.details = newDetailRing(rt.bundle.Combat.Params)
	sc, err := rt.buildScene(rt.rangeSpec(mapID, id), in.rangeOutputs(sceneOutputs{telemetry: s.deps.Telemetry,
		downlink: s.deps.Downlink, behaviors: s.deps.Behaviors, log: s.deps.Log}))
	if err != nil {
		return nil, err
	}
	cfg := rt.zoneConfig()
	cfg.Controllable = true
	z, err := zone.New(cfg, s.deps.Clock, &recStepper{Stepper: sc, census: sc, rec: in.rec})
	if err != nil {
		return nil, err
	}
	in.sc, in.z = sc, z
	in.rng.touch()
	return in, nil
}

// rangeSpec is the scene of a range of mapID.
func (rt *Runtime) rangeSpec(mapID port.MapID, id port.MapInstanceID) sceneSpec {
	spec := sceneSpec{mapID: mapID, instance: id, terrain: arena{}, testRange: true}
	if mr, ok := rt.maps[mapID]; ok {
		spec.terrain, spec.pather, spec.hash = mr.in.Map, mr.finder(), mr.in.ContentHash
	}
	return spec
}

// rangeOutputs adds a range's detail outputs to out.
func (in *instance) rangeOutputs(out sceneOutputs) sceneOutputs {
	out.combatLog, out.shieldLog, out.events = in.logs.publisher(), in.logs.shieldPublisher(), in.events.publisher()
	return out
}

// CloseRange implements gmapi.WorldDebugger: only the owning session
// closes a range; its characters go back to their return points.
func (s *Service) CloseRange(ctx context.Context, by port.GMCaller, req *pb.CloseRangeRequest) (*pb.CloseRangeResponse, error) {
	in, ok := s.instanceByID(port.MapInstanceID(req.GetMapInstanceId()))
	switch {
	case !ok:
		return nil, unavailable(req.GetMapInstanceId())
	case in.rng == nil:
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_RANGE_ONLY, "%s is not a test range", in.id)
	case in.rng.owner != by.SessionID:
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "%s belongs to another GM session", in.id)
	}
	if err := s.closeRange(ctx, in); err != nil {
		return nil, err
	}
	return &pb.CloseRangeResponse{}, nil
}

// closeRange stops in taking commands, sends its characters back, then
// stops its loop and forgets it. Its monsters and dummies go with it.
func (s *Service) closeRange(ctx context.Context, in *instance) error {
	if !in.rng.closing.CompareAndSwap(false, true) {
		return nil
	}
	err := s.evacuate(ctx, in)
	s.rmu.Lock()
	delete(s.byID, in.id)
	if s.ranges.bySession[in.rng.owner] == in {
		delete(s.ranges.bySession, in.rng.owner)
	}
	if in.rng.cancel != nil {
		in.rng.cancel()
	}
	s.rmu.Unlock()
	return err
}

// SweepRanges closes every range idle past its expiry (Run calls it every
// rangeSweepEvery).
func (s *Service) SweepRanges(ctx context.Context) {
	now := s.deps.Clock.Now().UnixMilli()
	s.rmu.RLock()
	var idle []*instance
	for _, in := range s.ranges.bySession {
		if in.rng.expire.Load() <= now {
			idle = append(idle, in)
		}
	}
	s.rmu.RUnlock()
	for _, in := range idle {
		if err := s.closeRange(ctx, in); err != nil {
			s.deps.Log.Error(ctx, "idle test range close failed", slog.String("instance", string(in.id)), slog.String("error", err.Error()))
		}
	}
}

// closeSessionRanges closes the ranges of an ended GM session.
func (s *Service) closeSessionRanges(ctx context.Context, session string) error {
	s.rmu.RLock()
	in, ok := s.ranges.bySession[session]
	s.rmu.RUnlock()
	if !ok {
		return nil
	}
	return s.closeRange(ctx, in)
}

// runSweeper sweeps idle ranges until ctx ends.
func (s *Service) runSweeper(ctx context.Context) {
	t := time.NewTicker(rangeSweepEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.SweepRanges(ctx)
		}
	}
}
