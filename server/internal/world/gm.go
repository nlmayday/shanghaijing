package world

import (
	"context"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// GM debug commands (gmapi.WorldDebugger, P1-D07): every call becomes a
// task on the target's map loop and calls the scene method of the same
// name; nothing touches world memory from outside the loop. State a GM
// session creates (unlocks, manual switch, attribute override,
// invincibility, spawned entities) lives in memory only, carries the test
// mark, and EndGMSession undoes it (DEC-2026-106①).

// gmDummyID is the template ID of GM-placed dummies.
const gmDummyID = "gm_dummy"

// gmTask runs fn on in's loop and returns its result or code.
func gmTask[T any](ctx context.Context, in *instance, fn func(zone.Tick) (T, pb.ErrorCode)) (T, error) {
	type out struct {
		v    T
		code pb.ErrorCode
	}
	o, err := onLoop(ctx, in.z, func(t zone.Tick) out { v, c := fn(t); return out{v, c} })
	if err != nil {
		return o.v, err
	}
	if o.code != 0 {
		return o.v, port.Errorf(o.code, "gm command refused")
	}
	return o.v, nil
}

// targetRef is a resolved GM target: its instance and entity.
type targetRef struct {
	in *instance
	id entity.ID
}

func (s *Service) target(t *pb.GmTarget) (targetRef, error) {
	if e := t.GetEntity(); e != nil {
		in, ok := s.byID[port.MapInstanceID(e.GetMapInstanceId())]
		if !ok {
			return targetRef{}, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, "instance %q does not run", e.GetMapInstanceId())
		}
		return targetRef{in: in, id: entity.ID(e.GetEntityId())}, nil
	}
	c, err := strconv.ParseInt(t.GetCharacterId(), 10, 64)
	if err != nil {
		return targetRef{}, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, "bad character id %q", t.GetCharacterId())
	}
	s.mu.Lock()
	p, ok := s.present[port.CharacterID(c)]
	s.mu.Unlock()
	if !ok || p.in == nil {
		return targetRef{}, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, "character %d is in no map", c)
	}
	return targetRef{in: p.in, id: p.entity}, nil
}

// onTarget runs fn on the target entity on its loop.
func gmOnTarget[T any](ctx context.Context, s *Service, t *pb.GmTarget, fn func(zone.Tick, *instance, *entity.Entity) (T, pb.ErrorCode)) (T, error) {
	ref, err := s.target(t)
	if err != nil {
		var zero T
		return zero, err
	}
	return gmTask(ctx, ref.in, func(tk zone.Tick) (T, pb.ErrorCode) {
		e, ok := ref.in.sc.Entities().Get(ref.id)
		if !ok {
			var zero T
			return zero, pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP
		}
		return fn(tk, ref.in, e)
	})
}

func ptOf(v *pb.Vec2) geom.Pt { return geom.Pt{X: int64(v.GetXMm()), Y: int64(v.GetYMm())} }

// ResolveTarget implements gmapi.TargetResolver.
func (s *Service) ResolveTarget(_ context.Context, _ port.GMCaller, t *pb.GmTarget) (string, uint64, error) {
	ref, err := s.target(t)
	if err != nil {
		return "", 0, err
	}
	return string(ref.in.id), uint64(ref.id), nil
}

// SpawnMonster implements gmapi.WorldDebugger: monsters of the template
// at the position, scattered over standable points of the radius.
func (s *Service) SpawnMonster(ctx context.Context, by port.GMCaller, req *pb.SpawnMonsterRequest) (*pb.SpawnMonsterResponse, error) {
	in, ok := s.byID[port.MapInstanceID(req.GetMapInstanceId())]
	if !ok {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, "instance %q does not run", req.GetMapInstanceId())
	}
	rt := s.deps.Runtime
	tpl, ok := rt.tpls[req.GetTemplateId()]
	if !ok {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN, "monster template %q", req.GetTemplateId())
	}
	return gmTask(ctx, in, func(t zone.Tick) (*pb.SpawnMonsterResponse, pb.ErrorCode) {
		res := &pb.SpawnMonsterResponse{}
		for i := range req.GetCount() {
			at, ok := scatter(in, ptOf(req.GetPosition()), int64(req.GetScatterRadiusMm()), i)
			if !ok {
				return res, pb.ErrorCode_ERROR_CODE_GM_DESTINATION_BLOCKED
			}
			e, err := rt.factory.Monster(tpl, at)
			if err != nil {
				return res, pb.ErrorCode_ERROR_CODE_INTERNAL
			}
			e.Home = entity.Home{Pos: at, ReturnRadius: e.Mob.Leash}
			p, err := in.sc.AddGM(t, e, by.SessionID)
			if err != nil {
				return res, pb.ErrorCode_ERROR_CODE_INTERNAL
			}
			res.EntityIds = append(res.EntityIds, uint64(p.ID))
		}
		return res, 0
	})
}

// scatter is the i-th place around c: c itself without a radius, else the
// first standable point of a deterministic ring walk inside the radius.
func scatter(in *instance, c geom.Pt, radius int64, i uint32) (geom.Pt, bool) {
	if radius <= 0 || i == 0 {
		return c, in.sc.Standable(c)
	}
	const tries = 16 // engineering bound of the search, not a gameplay value
	for k := range int64(tries) {
		step := (int64(i) + k) % tries
		r := radius * (1 + step%4) / 4
		p := []geom.Pt{{X: c.X + r, Y: c.Y}, {X: c.X, Y: c.Y + r}, {X: c.X - r, Y: c.Y}, {X: c.X, Y: c.Y - r}}[step%4]
		if in.sc.Standable(p) {
			return p, true
		}
	}
	return c, in.sc.Standable(c)
}

// PlaceDummy implements gmapi.WorldDebugger: a dummy at the initial realm
// node with the asked HP and defense. It neither moves nor strikes back in
// P1 (fights_back and moves arrive with the test range, P1-A19).
func (s *Service) PlaceDummy(ctx context.Context, by port.GMCaller, req *pb.PlaceDummyRequest) (*pb.PlaceDummyResponse, error) {
	in, ok := s.byID[port.MapInstanceID(req.GetMapInstanceId())]
	if !ok {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE, "instance %q does not run", req.GetMapInstanceId())
	}
	rt := s.deps.Runtime
	return gmTask(ctx, in, func(t zone.Tick) (*pb.PlaceDummyResponse, pb.ErrorCode) {
		at := ptOf(req.GetPosition())
		if !in.sc.Standable(at) {
			return nil, pb.ErrorCode_ERROR_CODE_GM_DESTINATION_BLOCKED
		}
		e, err := rt.factory.Dummy(gmDummyID, at, rt.node, req.GetHpMax())
		if err != nil {
			return nil, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE
		}
		base, _ := e.Attrs.Base()
		if i, ok := attr.StatDef.Index(); ok {
			base.Values[i] = req.GetDefense()
		}
		e.Attrs.SetBase(base)
		e.Stats = base
		p, err := in.sc.AddGM(t, e, by.SessionID)
		if err != nil {
			return nil, pb.ErrorCode_ERROR_CODE_INTERNAL
		}
		return &pb.PlaceDummyResponse{EntityId: uint64(p.ID)}, 0
	})
}

// SetAttributes implements gmapi.WorldDebugger: each override is a fixed
// GM source of its stat (gmapi already checked IDs and bounds).
func (s *Service) SetAttributes(ctx context.Context, by port.GMCaller, req *pb.SetAttributesRequest) (*pb.SetAttributesResponse, error) {
	srcs := make([]attr.Source, 0, len(req.GetOverrides()))
	for _, o := range req.GetOverrides() {
		srcs = append(srcs, attr.Source{ID: attr.SourceID("gm." + o.GetStatId()), Stat: attr.StatID(o.GetStatId()),
			Kind: attr.KindFixed, Layer: attr.LayerPermanent, Raw: o.GetValue()})
	}
	return gmOnTarget(ctx, s, req.GetTarget(), func(t zone.Tick, in *instance, e *entity.Entity) (*pb.SetAttributesResponse, pb.ErrorCode) {
		if err := in.sc.SetGMAttributes(t, e, by.SessionID, srcs, req.GetReplaceAll()); err != nil {
			return nil, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE
		}
		res := &pb.SetAttributesResponse{PanelVersion: e.Stats.PanelVersion}
		for i, id := range attr.AllStats() {
			res.Stats = append(res.Stats, &pb.StatEntry{StatId: string(id), Value: e.Stats.Values[i]})
		}
		return res, 0
	})
}

// Teleport implements gmapi.WorldDebugger within the target's instance
// (moving to another instance arrives with the test range, P1-A19).
func (s *Service) Teleport(ctx context.Context, _ port.GMCaller, req *pb.TeleportRequest) (*pb.TeleportResponse, error) {
	return gmOnTarget(ctx, s, req.GetTarget(), func(t zone.Tick, in *instance, e *entity.Entity) (*pb.TeleportResponse, pb.ErrorCode) {
		if id := req.GetMapInstanceId(); id != "" && port.MapInstanceID(id) != in.id {
			return nil, pb.ErrorCode_ERROR_CODE_GM_DESTINATION_BLOCKED
		}
		if code := in.sc.Teleport(t, e, ptOf(req.GetPosition())); code != 0 {
			return nil, code
		}
		p := e.Move.Pos()
		return &pb.TeleportResponse{MapInstanceId: string(in.id), Position: &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}}, 0
	})
}

// ClearCooldowns implements gmapi.WorldDebugger.
func (s *Service) ClearCooldowns(ctx context.Context, _ port.GMCaller, req *pb.ClearCooldownsRequest) (*pb.ClearCooldownsResponse, error) {
	return gmOnTarget(ctx, s, req.GetTarget(), func(t zone.Tick, in *instance, e *entity.Entity) (*pb.ClearCooldownsResponse, pb.ErrorCode) {
		in.sc.ClearCooldowns(t, e)
		return &pb.ClearCooldownsResponse{}, 0
	})
}

// SetInvincible implements gmapi.WorldDebugger.
func (s *Service) SetInvincible(ctx context.Context, by port.GMCaller, req *pb.SetInvincibleRequest) (*pb.SetInvincibleResponse, error) {
	return gmOnTarget(ctx, s, req.GetTarget(), func(_ zone.Tick, in *instance, e *entity.Entity) (*pb.SetInvincibleResponse, pb.ErrorCode) {
		in.sc.SetInvincible(e, by.SessionID, req.GetEnabled())
		return &pb.SetInvincibleResponse{Enabled: e.Invincible}, 0
	})
}

// debugAllowed checks a debug unlock or manual switch: the build must
// allow it and the caller must be a GM session (DEC-2026-106①).
func (s *Service) debugAllowed(by port.GMCaller) error {
	if s.deps.Runtime == nil || !s.deps.Runtime.debug {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_GM_DEBUG_DISABLED, "debug unlocks are off in this build")
	}
	if by.SessionID == "" {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_GM_RANGE_ONLY, "debug unlocks need a GM session or a test range")
	}
	return nil
}

// UnlockSkills implements gmapi.WorldDebugger: a session-only unlock that
// gives the target GM permission until the session ends.
func (s *Service) UnlockSkills(ctx context.Context, by port.GMCaller, req *pb.UnlockSkillsRequest) (*pb.UnlockSkillsResponse, error) {
	if err := s.debugAllowed(by); err != nil {
		return nil, err
	}
	ids := make([]build.SkillID, 0, len(req.GetSkillIds()))
	for _, id := range req.GetSkillIds() {
		ids = append(ids, build.SkillID(id))
	}
	return gmOnTarget(ctx, s, req.GetTarget(), func(t zone.Tick, in *instance, e *entity.Entity) (*pb.UnlockSkillsResponse, pb.ErrorCode) {
		if e.Kind != entity.Player {
			return nil, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN
		}
		e.GMSession, e.GMDebug = true, by.SessionID
		res := &pb.UnlockSkillsResponse{}
		for _, id := range in.sc.UnlockSkills(t, e, by, req.GetUnlockAll(), ids) {
			res.UnlockedSkillIds = append(res.UnlockedSkillIds, string(id))
		}
		return res, 0
	})
}

// SwitchManual implements gmapi.WorldDebugger (session-only, no cost).
func (s *Service) SwitchManual(ctx context.Context, by port.GMCaller, req *pb.SwitchManualRequest) (*pb.SwitchManualResponse, error) {
	if err := s.debugAllowed(by); err != nil {
		return nil, err
	}
	return gmOnTarget(ctx, s, req.GetTarget(), func(t zone.Tick, in *instance, e *entity.Entity) (*pb.SwitchManualResponse, pb.ErrorCode) {
		if e.Kind != entity.Player {
			return nil, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN
		}
		e.GMSession, e.GMDebug = true, by.SessionID
		if code := in.sc.SwitchManual(t, e, by, build.ManualID(req.GetManualId())); code != 0 {
			return nil, code
		}
		v := e.SkillView
		return &pb.SwitchManualResponse{ManualId: v.GetManualId(), EquippedSkillIds: v.GetEquippedSkillIds()}, 0
	})
}

// EndGMSession implements gmapi.SessionEnder: on every map, the session's
// unlocks, manual switch, invincibility and attribute override end at
// once (its test ranges close with P1-A19).
func (s *Service) EndGMSession(ctx context.Context, by port.GMCaller) error {
	for _, in := range s.instances {
		if _, err := gmTask(ctx, in, func(t zone.Tick) (struct{}, pb.ErrorCode) {
			in.sc.EndGMSession(t, by.SessionID)
			return struct{}{}, 0
		}); err != nil {
			return err
		}
	}
	return nil
}

// OpenRange implements gmapi.WorldDebugger; private test ranges are
// P1-A19.
func (*Service) OpenRange(context.Context, port.GMCaller, *pb.OpenRangeRequest) (*pb.OpenRangeResponse, error) {
	return nil, stub("OpenRange")
}

// CloseRange implements gmapi.WorldDebugger; private test ranges are
// P1-A19.
func (*Service) CloseRange(context.Context, port.GMCaller, *pb.CloseRangeRequest) (*pb.CloseRangeResponse, error) {
	return nil, stub("CloseRange")
}
