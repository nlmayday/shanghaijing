package world

import (
	"context"
	"errors"
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Telemetry events of entering and leaving (06_data/03 §3).
const (
	eventSessionEntered = "world.session.entered"
	eventSessionEnded   = "world.session.ended"
)

// Join loads the character's world state (in the caller's goroutine,
// P1-S04), puts its entity on its map's loop and returns the initial
// snapshot (gateway.WorldSessions). A character never saved enters at
// NEW-CHARACTER-SPAWN-V1's point.
func (s *Service) Join(ctx context.Context, req port.JoinRequest) (port.JoinResult, error) {
	if err := s.reserve(req.Character); err != nil {
		return port.JoinResult{}, err
	}
	res, err := s.join(ctx, req)
	if err != nil {
		s.release(req.Character, nil)
	}
	return res, err
}

// reserve marks c as joining; a character already in the world (or
// joining) is WORLD_ALREADY_ENTERED.
func (s *Service) reserve(c port.CharacterID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.present[c]; ok {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_ALREADY_ENTERED, "character %d already in the world", c)
	}
	s.present[c] = &presence{}
	return nil
}

// release forgets c's presence if it is p (nil: whatever is there).
func (s *Service) release(c port.CharacterID, p *presence) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, ok := s.present[c]; ok && (p == nil || cur == p) {
		delete(s.present, c)
		s.runForget(c)
	}
}

func (s *Service) join(ctx context.Context, req port.JoinRequest) (port.JoinResult, error) {
	rt := s.deps.Runtime
	if rt == nil {
		return port.JoinResult{}, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, "no map runs")
	}
	if s.deps.Store == nil {
		return port.JoinResult{}, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "no state store")
	}
	saved, found, err := s.deps.Store.Load(ctx, req.Character)
	if err != nil {
		return port.JoinResult{}, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "load world state of %d: %v", req.Character, err)
	}
	mapID := rt.spawnMap
	if found {
		mapID = saved.Map
	}
	in, ok := s.instances[mapID]
	if !ok {
		return port.JoinResult{}, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, "map %s does not run", mapID)
	}
	a, err := rt.arrival(req, mapID, saved, found)
	if err != nil {
		return port.JoinResult{}, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, "%v", err)
	}
	if a.Loadout.Gear, err = s.joinGear(ctx, req.Character); err != nil {
		return port.JoinResult{}, err
	}
	a.Loadout.GearLoaded = true
	if err := s.joinProgress(ctx, req.Character, &a); err != nil {
		return port.JoinResult{}, err
	}
	if err := s.joinLoadout(ctx, req.Character, &a); err != nil {
		return port.JoinResult{}, err
	}
	if err := s.joinQuests(ctx, req.Character, &a); err != nil {
		return port.JoinResult{}, err
	}
	s.joinTutorial(ctx, req, &a)
	discovered := s.joinDiscoveries(ctx, req.Character, mapID, &a)
	s.joinWaystones(ctx, req.Character, &a)
	type out struct {
		j   scene.Joined
		at  int64
		err error
	}
	o, err := onLoop(ctx, in.z, func(t zone.Tick) out {
		j, err := in.sc.Join(t, a)
		if err == nil {
			s.emitEntered(t, req, mapID, j.SpawnID)
		}
		return out{j: j, at: int64(t.At), err: err}
	})
	if err == nil {
		err = o.err
	}
	if errors.Is(err, scene.ErrAlreadyInMap) {
		return port.JoinResult{}, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_ALREADY_ENTERED, "%v", err)
	}
	if err != nil {
		return port.JoinResult{}, err
	}
	s.mu.Lock()
	s.present[req.Character] = &presence{in: in, entity: o.j.Entity.ID, joinedAt: o.at, test: req.Profile.IsTest,
		account: req.Profile.Account}
	s.mu.Unlock()
	s.bindCharacter(req.Character, in.z)
	s.recordDiscovery(req.Character, discovered...)
	return port.JoinResult{Instance: in.id, Snapshot: o.j.Snapshot}, nil
}

// arrival builds what the scene needs to add the character: P1 keeps no
// realm, manual or bar, so the character is at the initial node with its
// class's first manual (DEC-2026-108).
func (r *Runtime) arrival(req port.JoinRequest, mapID port.MapID, saved port.CharacterState, found bool) (scene.Arrival, error) {
	class := build.ClassID(req.Profile.ClassID)
	manual, ok := r.manuals[class]
	if !ok {
		return scene.Arrival{}, fmt.Errorf("class %q has no manual", class)
	}
	an, err := realm.Anchors(r.bundle.Realm.Params, r.node)
	if err != nil {
		return scene.Arrival{}, err
	}
	a := scene.Arrival{Character: req.Character, Conn: req.Conn,
		Profile: entity.Profile{Name: req.Profile.Name, ClassID: req.Profile.ClassID, Appearance: req.Profile.AppearanceID,
			TestAccount: req.Profile.IsTest},
		Loadout: entity.Loadout{Class: class, Manual: manual, Node: r.node, Basic: r.book.Basic(class)},
		Realm:   attrs.Realm{Params: r.bundle.Realm.Params, Node: r.node, Class: class, Base: r.base},
		Anchors: an,
	}
	if found {
		a.Saved = &saved
	}
	if mapID == r.spawnMap {
		a.Spawn, _ = r.maps[mapID].in.Map.SpawnPoint(r.spawnPt)
	} else if sps := r.maps[mapID].in.Map.SpawnPoints(); len(sps) > 0 {
		a.Spawn = sps[0]
	} else {
		a.Spawn = mapdata.Spot{}
	}
	return a, nil
}

func (s *Service) emitEntered(t zone.Tick, req port.JoinRequest, mapID port.MapID, spawnID string) {
	_ = s.deps.Telemetry.Emit(telemetry.Event{Name: eventSessionEntered, Class: telemetry.ClassDomain,
		OccurredUnixMs: int64(t.At), ServerTick: t.Seq, Character: int64(req.Character), Account: int64(req.Profile.Account),
		RequestID: req.RequestID, TestMarked: req.Profile.IsTest, Fields: []telemetry.Field{telemetry.String("map_id", string(mapID)),
			telemetry.String("spawn_id", spawnID), telemetry.Int("queue_ms", 0)}})
}

// Leave removes the character only while conn is its bound connection; a
// leave from a replaced connection is WORLD_NOT_IN_MAP (gateway.WorldSessions).
func (s *Service) Leave(ctx context.Context, c port.CharacterID, conn port.ConnID, r port.LeaveReason) (port.LeaveResult, error) {
	return s.leave(ctx, c, conn, false, r)
}

// ForceLeave removes the character regardless of its connection
// (gateway.WorldSessions).
func (s *Service) ForceLeave(ctx context.Context, c port.CharacterID, r port.LeaveReason) (port.LeaveResult, error) {
	return s.leave(ctx, c, "", true, r)
}

// leave takes the final snapshot on the loop, removes the entity, then
// saves the snapshot before returning (P1-S04: leaves return after the
// save; P1 has no lingering).
func (s *Service) leave(ctx context.Context, c port.CharacterID, conn port.ConnID, force bool, r port.LeaveReason) (port.LeaveResult, error) {
	s.mu.Lock()
	p, ok := s.present[c]
	var in *instance
	if ok {
		in = p.in
	}
	s.mu.Unlock()
	if in == nil {
		return port.LeaveResult{}, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, "character %d is in no map", c)
	}
	type out struct {
		st port.CharacterState
		ok bool
	}
	o, err := onLoop(ctx, in.z, func(t zone.Tick) out {
		in.rec.add(t, recInput{Op: opLeave, Character: int64(c), Conn: string(conn), Force: force})
		st, ok := in.sc.Leave(t, c, conn, force)
		if ok {
			s.emitEnded(t, c, p, r)
		}
		return out{st, ok}
	})
	if err != nil {
		return port.LeaveResult{}, err
	}
	if !o.ok {
		return port.LeaveResult{}, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, "character %d is not bound to %q", c, conn)
	}
	s.unbindCharacter(c, in.z)
	s.release(c, p)
	o.st = s.savedState(p, o.st)
	if err := s.save(ctx, o.st); err != nil {
		return port.LeaveResult{Final: o.st}, port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "save final snapshot: %v", err)
	}
	return port.LeaveResult{Final: o.st, Saved: true}, nil
}

// exitReasons name the leave reasons in world.session.ended.
var exitReasons = map[port.LeaveReason]string{
	port.LeaveLogout: "LOGOUT", port.LeaveDisconnect: "DISCONNECT", port.LeaveTakeover: "TAKEOVER",
	port.LeaveRevoked: "REVOKED", port.LeaveViolation: "VIOLATION",
}

// emitEnded sends world.session.ended. P1 has no activity sampling, so the
// effective time is the whole session.
func (s *Service) emitEnded(t zone.Tick, c port.CharacterID, p *presence, r port.LeaveReason) {
	reason, ok := exitReasons[r]
	if !ok {
		reason = "UNSPECIFIED"
	}
	dur := max(int64(t.At)-p.joinedAt, 0) / 1000
	_ = s.deps.Telemetry.Emit(telemetry.Event{Name: eventSessionEnded, Class: telemetry.ClassDomain,
		OccurredUnixMs: int64(t.At), ServerTick: t.Seq, Character: int64(c), TestMarked: p.test,
		Fields: []telemetry.Field{telemetry.Int("duration_s", dur), telemetry.Int("effective_s", dur),
			telemetry.String("exit_reason", reason)}})
}
