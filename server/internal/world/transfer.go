package world

import (
	"context"
	"log/slog"
	"slices"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Moving a character between instances (GM Teleport with another
// map_instance_id, P1-A19) and the rules of entering and leaving a test
// range:
//
//   - Only a living character moves, only the owning GM session moves one
//     into a range; monsters and dummies stay in their instance.
//   - The character leaves its loop (onlookers see it leave) and joins the
//     destination loop at the asked point; the client gets a WorldSnapshot
//     with reason MAP_CHANGE. Its GM debug unlock and manual switch go
//     along; invincibility and GM attribute overrides stay behind (they
//     end when the entity leaves a map).
//   - Entering a range from an open map saves the character's world state
//     as usual and keeps it as the return point (map, place, HP, MP,
//     cooldowns, loadout).
//   - Nothing that happens in a range is saved. Leaving a range for an
//     open map restores the return point's state at the asked place;
//     closing the range (CloseRange, idle, GM session end) puts its
//     characters back at their return points; logging out inside saves
//     the return point, so the next login is there.

// returnPoint is where a character inside a test range goes back to.
type returnPoint struct {
	in      *instance
	state   port.CharacterState
	loadout entity.Loadout
	gm      bool
}

// carried is what goes along with a character between instances.
type carried struct {
	conn    port.ConnID
	profile entity.Profile
	loadout entity.Loadout
	gm      bool
}

// savedState is what a leave saves: the return point's state (stamped with
// the leave time) for a character inside a range, else st.
func (s *Service) savedState(p *presence, st port.CharacterState) port.CharacterState {
	s.mu.Lock()
	ret := p.ret
	s.mu.Unlock()
	if ret == nil {
		return st
	}
	out := ret.state
	out.Cooldowns, out.Statuses = slices.Clone(out.Cooldowns), slices.Clone(out.Statuses)
	out.SnapshotUnixMs = st.SnapshotUnixMs
	return out
}

// crossTeleport moves the target character to another instance.
func (s *Service) crossTeleport(ctx context.Context, by port.GMCaller, req *pb.TeleportRequest) (*pb.TeleportResponse, error) {
	dst, ok := s.instanceByID(port.MapInstanceID(req.GetMapInstanceId()))
	if !ok {
		return nil, unavailable(req.GetMapInstanceId())
	}
	if dst.rng != nil && dst.rng.owner != by.SessionID {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "%s belongs to another GM session", dst.id)
	}
	c, err := strconv.ParseInt(req.GetTarget().GetCharacterId(), 10, 64)
	if err != nil {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_DESTINATION_BLOCKED, "only characters move between instances")
	}
	at := ptOf(req.GetPosition())
	if _, err := gmTask(ctx, dst, func(zone.Tick) (struct{}, pb.ErrorCode) {
		if !dst.sc.Standable(at) {
			return struct{}{}, pb.ErrorCode_ERROR_CODE_GM_DESTINATION_BLOCKED
		}
		return struct{}{}, 0
	}); err != nil {
		return nil, err
	}
	p, err := s.transfer(ctx, port.CharacterID(c), dst, &at)
	if err != nil {
		return nil, err
	}
	return &pb.TeleportResponse{MapInstanceId: string(dst.id), Position: &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}}, nil
}

// evacuate sends every character inside range in back to its return point.
func (s *Service) evacuate(ctx context.Context, in *instance) error {
	s.mu.Lock()
	var inside []port.CharacterID
	for c, p := range s.present {
		if p.in == in {
			inside = append(inside, c)
		}
	}
	s.mu.Unlock()
	slices.Sort(inside)
	var first error
	for _, c := range inside {
		if _, err := s.transfer(ctx, c, nil, nil); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// transfer moves character c to dst at *at; a nil dst is c's return point
// (or the new character spawn when it has none) and a nil at the return
// point's place. It returns where c stands.
func (s *Service) transfer(ctx context.Context, c port.CharacterID, dst *instance, at *geom.Pt) (geom.Pt, error) {
	s.mu.Lock()
	p, ok := s.present[c]
	var src *instance
	if ok {
		src = p.in
	}
	s.mu.Unlock()
	if src == nil {
		return geom.Pt{}, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, "character %d is in no map", c)
	}
	type out struct {
		st port.CharacterState
		cr carried
		ok bool
	}
	o, err := onLoop(ctx, src.z, func(t zone.Tick) out {
		e, ok := src.sc.Entities().ByCharacter(c)
		if !ok || (!e.Alive && dst != nil) {
			return out{}
		}
		cr := carried{conn: e.Conn, profile: e.Profile, loadout: e.Skills, gm: e.GMSession}
		cr.loadout.Bar = slices.Clone(cr.loadout.Bar)
		src.rec.add(t, recInput{Op: opLeave, Character: int64(c), Force: true})
		st, ok := src.sc.Leave(t, c, "", true)
		return out{st: st, cr: cr, ok: ok}
	})
	if err != nil {
		return geom.Pt{}, err
	}
	if !o.ok {
		return geom.Pt{}, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_DESTINATION_BLOCKED, "character %d cannot move now (dead or gone)", c)
	}
	s.unbindCharacter(c, src.z)
	dst, st, cr, entering := s.destination(p, src, dst, o.st, o.cr)
	if entering {
		_ = s.save(ctx, o.st) // a failure is logged and counted; the move goes on
	}
	if at != nil {
		st.PosXMM, st.PosYMM = int32(at.X), int32(at.Y)
	}
	a, err := s.arrive(ctx, dst, c, cr, st)
	if err != nil {
		s.deps.Log.Error(ctx, "instance move failed", slog.Int64("character_id", int64(c)),
			slog.String("to", string(dst.id)), slog.String("error", err.Error()))
		return geom.Pt{}, err
	}
	s.mu.Lock()
	p.in, p.entity = dst, a.id
	s.mu.Unlock()
	s.bindInstance(c, dst)
	dst.rng.touch()
	return a.at, nil
}

// destination settles the return point and the state c arrives with;
// entering reports a move from an open map into a range.
func (s *Service) destination(p *presence, src, dst *instance, st port.CharacterState, cr carried) (*instance, port.CharacterState, carried, bool) {
	rt := s.deps.Runtime
	s.mu.Lock()
	defer s.mu.Unlock()
	if dst == nil {
		dst = s.instances[rt.spawnMap]
		if p.ret != nil {
			dst = p.ret.in
		} else if sp, ok := rt.maps[rt.spawnMap].in.Map.SpawnPoint(rt.spawnPt); ok {
			st.PosXMM, st.PosYMM = int32(sp.Center.X), int32(sp.Center.Y)
		}
	}
	entering := src.rng == nil && dst.rng != nil
	switch {
	case entering:
		p.ret = &returnPoint{in: src, state: st, loadout: cr.loadout, gm: cr.gm}
	case src.rng != nil && dst.rng == nil && p.ret != nil: // leaving
		sub := cr.loadout.AttrDetail // the window subscription is the client's now, not the return point's
		st, cr.loadout, cr.gm = p.ret.state, p.ret.loadout, p.ret.gm
		cr.loadout.AttrDetail = sub
		st.Cooldowns, st.Statuses = slices.Clone(st.Cooldowns), slices.Clone(st.Statuses)
		p.ret = nil
	}
	st.Map = dst.mapID
	return dst, st, cr, entering
}

// arrived is where a moved character stands in its new instance.
type arrived struct {
	id entity.ID
	at geom.Pt
}

// arrive joins c to dst's loop with st and sends it the MAP_CHANGE
// snapshot.
func (s *Service) arrive(ctx context.Context, dst *instance, c port.CharacterID, cr carried, st port.CharacterState) (arrived, error) {
	cr.loadout = s.deps.Runtime.withMap(cr.loadout, dst.mapID)
	ji := joinInput{Profile: cr.profile, Loadout: cr.loadout, State: st, GM: cr.gm, Reason: pb.SnapshotReason_SNAPSHOT_REASON_MAP_CHANGE}
	a, err := s.deps.Runtime.arrivalOf(c, cr.conn, &ji)
	if err != nil {
		return arrived{}, err
	}
	type out struct {
		a   arrived
		err error
	}
	r, err := onLoop(ctx, dst.z, func(t zone.Tick) out {
		dst.rec.add(t, recInput{Op: opJoin, Character: int64(c), Conn: string(cr.conn), Join: &ji})
		j, err := joinOn(t, dst.sc, a, ji.GM)
		if err != nil {
			return out{err: err}
		}
		if j.Snapshot != nil && cr.conn != "" {
			_ = s.deps.Downlink.Send(cr.conn, port.Outbound{Envelope: &pb.Envelope{ServerTick: j.Tick,
				Payload: &pb.Envelope_WorldSnapshot{WorldSnapshot: j.Snapshot}}})
		}
		return out{a: arrived{id: j.Entity.ID, at: j.Entity.Move.Pos()}}
	})
	if err == nil {
		err = r.err
	}
	if err == nil {
		s.recordDiscovery(c, dst.mapID)
	}
	return r.a, err
}

// arrivalOf builds the scene arrival of character c from what it brings
// (live moves and the replay of a range record, P1-A20).
func (rt *Runtime) arrivalOf(c port.CharacterID, conn port.ConnID, ji *joinInput) (scene.Arrival, error) {
	lo := ji.Loadout // the scene owns its copy; the record keeps its own
	lo.Bar, lo.Debug.Skills, lo.Debug.Bar = slices.Clone(lo.Bar), slices.Clone(lo.Debug.Skills), slices.Clone(lo.Debug.Bar)
	an, err := realm.Anchors(rt.bundle.Realm.Params, lo.Node)
	if err != nil {
		return scene.Arrival{}, port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "anchors: %v", err)
	}
	st := ji.State
	st.Cooldowns, st.Statuses, st.Shields = slices.Clone(st.Cooldowns), slices.Clone(st.Statuses), slices.Clone(st.Shields)
	return scene.Arrival{Character: c, Conn: conn, Profile: ji.Profile, Loadout: lo, Anchors: an, Saved: &st,
		Realm:  attrs.Realm{Params: rt.bundle.Realm.Params, Node: lo.Node, Class: lo.Class, Base: rt.base},
		Reason: ji.Reason}, nil
}

// joinOn joins a to sc with its GM permission.
func joinOn(t zone.Tick, sc *scene.Scene, a scene.Arrival, gm bool) (scene.Joined, error) {
	j, err := sc.Join(t, a)
	if err != nil {
		return j, err
	}
	j.Entity.GMSession = gm
	return j, nil
}
