package world

import (
	"context"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/spawn"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// GM debug commands (gmapi.WorldDebugger, P1-D07): every call becomes a
// task on the target's map loop and calls the scene method of the same
// name; nothing touches world memory from outside the loop. State a GM
// session creates (unlocks, manual switch, attribute override,
// invincibility, spawned entities) lives in memory only, carries the test
// mark, and EndGMSession undoes it (DEC-2026-106①).

const (
	// gmDummyID is the template ID of GM-placed dummies.
	gmDummyID = "gm_dummy"
	// dummyMonster is the monster template behind a dummy that fights
	// back or moves, and dummyLeash its home radius in millimetres (the
	// combattest choice, P1-A18 ⑥).
	dummyMonster = "m101"
	dummyLeash   = 1_000_000
)

// gmTask runs fn on in's loop and returns its result or code.
func gmTask[T any](ctx context.Context, in *instance, fn func(zone.Tick) (T, pb.ErrorCode)) (T, error) {
	type out struct {
		v    T
		code pb.ErrorCode
	}
	in.rng.touch() // a GM command keeps a test range open (P1-A19)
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
		in, ok := s.instanceByID(port.MapInstanceID(e.GetMapInstanceId()))
		if !ok {
			return targetRef{}, unavailable(e.GetMapInstanceId())
		}
		return targetRef{in: in, id: entity.ID(e.GetEntityId())}, nil
	}
	c, err := strconv.ParseInt(t.GetCharacterId(), 10, 64)
	if err != nil {
		return targetRef{}, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, "bad character id %q", t.GetCharacterId())
	}
	var ref targetRef
	s.mu.Lock()
	if p, ok := s.present[port.CharacterID(c)]; ok {
		ref = targetRef{in: p.in, id: p.entity}
	}
	s.mu.Unlock()
	if ref.in == nil {
		return targetRef{}, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, "character %d is in no map", c)
	}
	return ref, nil
}

// owned refuses a test range of another GM session (P1-A19: nobody else
// sees into or acts in it).
func owned(by port.GMCaller, in *instance) error {
	if in.rng != nil && in.rng.owner != by.SessionID {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "%s belongs to another GM session", in.id)
	}
	return nil
}

// gmInstance is the instance a GM command addresses by ID.
func (s *Service) gmInstance(by port.GMCaller, id string) (*instance, error) {
	in, ok := s.instanceByID(port.MapInstanceID(id))
	if !ok {
		return nil, unavailable(id)
	}
	return in, owned(by, in)
}

// onTarget runs fn on the target entity on its loop.
func gmOnTarget[T any](ctx context.Context, s *Service, by port.GMCaller, t *pb.GmTarget, fn func(zone.Tick, *instance, *entity.Entity) (T, pb.ErrorCode)) (T, error) {
	ref, err := s.target(t)
	if err == nil {
		err = owned(by, ref.in)
	}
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
	in, err := s.gmInstance(by, req.GetMapInstanceId())
	if err != nil {
		return nil, err
	}
	rt := s.deps.Runtime
	tpl, ok := rt.tpls[req.GetTemplateId()]
	if !ok {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN, "monster template %q", req.GetTemplateId())
	}
	if int64(req.GetCount()) > rt.rt.GMSpawnMaxCount {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "count must be 1..%d (world_runtime.gm_spawn_max_count)", rt.rt.GMSpawnMaxCount)
	}
	return gmTask(ctx, in, func(t zone.Tick) (*pb.SpawnMonsterResponse, pb.ErrorCode) {
		in.rec.gm(t, opSpawn, by, 0, req)
		return rt.spawnOn(t, in.sc, tpl, req, by.SessionID)
	})
}

// spawnOn puts req's monsters of tpl into sc (on its loop; the live
// command and the replay of a range record, P1-A20).
func (rt *Runtime) spawnOn(t zone.Tick, sc *scene.Scene, tpl spawn.Template, req *pb.SpawnMonsterRequest, session string) (*pb.SpawnMonsterResponse, pb.ErrorCode) {
	res := &pb.SpawnMonsterResponse{}
	for i := range req.GetCount() {
		at, ok := scatter(sc, ptOf(req.GetPosition()), int64(req.GetScatterRadiusMm()), i)
		if !ok {
			return res, pb.ErrorCode_ERROR_CODE_GM_DESTINATION_BLOCKED
		}
		e, err := rt.factory.Monster(tpl, at)
		if err != nil {
			return res, pb.ErrorCode_ERROR_CODE_INTERNAL
		}
		e.Home = entity.Home{Pos: at, ReturnRadius: e.Mob.Leash}
		p, err := sc.AddGM(t, e, session)
		if err != nil {
			return res, pb.ErrorCode_ERROR_CODE_INTERNAL
		}
		res.EntityIds = append(res.EntityIds, uint64(p.ID))
	}
	return res, 0
}

// SetSpawnTuning implements gmapi.WorldDebugger (P1-S07, DEC-2026-147): a
// debug build retunes a spawn pool of the instance in memory, within the
// configured bounds (world_runtime.gm_spawn_tuning_*); formal builds
// refuse it.
func (s *Service) SetSpawnTuning(ctx context.Context, by port.GMCaller, req *pb.SetSpawnTuningRequest) (*pb.SetSpawnTuningResponse, error) {
	rt := s.deps.Runtime
	if rt == nil || !rt.debug {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_DEBUG_DISABLED, "spawn tuning is off in this build")
	}
	alive, scale := int64(req.GetAliveLimit()), num.RatioFP(req.GetRespawnScaleRatioFp())
	if alive > rt.rt.GMSpawnAliveMax || (scale != 0 && (scale < rt.rt.GMRespawnScaleMin || scale > rt.rt.GMRespawnScaleMax)) {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "alive limit 0..%d, respawn scale 0 or %d..%d",
			rt.rt.GMSpawnAliveMax, rt.rt.GMRespawnScaleMin, rt.rt.GMRespawnScaleMax)
	}
	in, err := s.gmInstance(by, req.GetMapInstanceId())
	if err != nil {
		return nil, err
	}
	return gmTask(ctx, in, func(zone.Tick) (*pb.SetSpawnTuningResponse, pb.ErrorCode) {
		sp := in.sc.Spawner()
		if sp == nil {
			return nil, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN
		}
		got, ok := sp.Tune(req.GetPoolId(), int(alive), scale)
		if !ok {
			return nil, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN
		}
		return &pb.SetSpawnTuningResponse{PoolId: req.GetPoolId(), AliveLimit: uint32(got.AliveLimit),
			RespawnScaleRatioFp: uint32(got.RespawnScale)}, 0
	})
}

// scatter is the i-th place around c: c itself without a radius, else the
// first standable point of a deterministic ring walk inside the radius.
func scatter(sc *scene.Scene, c geom.Pt, radius int64, i uint32) (geom.Pt, bool) {
	if radius <= 0 || i == 0 {
		return c, sc.Standable(c)
	}
	const tries = 16 // engineering bound of the search, not a gameplay value
	for k := range int64(tries) {
		step := (int64(i) + k) % tries
		r := radius * (1 + step%4) / 4
		p := []geom.Pt{{X: c.X + r, Y: c.Y}, {X: c.X, Y: c.Y + r}, {X: c.X - r, Y: c.Y}, {X: c.X, Y: c.Y - r}}[step%4]
		if sc.Standable(p) {
			return p, true
		}
	}
	return c, sc.Standable(c)
}

// PlaceDummy implements gmapi.WorldDebugger: a dummy with the asked HP and
// defense. A still dummy is the P1-A13 dummy at the initial realm node; one
// that fights back or moves strikes and walks like the dummy monster
// template (its attack, its speed; the other off), with a wide home circle
// (P1-A19, as combattest, P1-A18 ⑥). With template_id it is that
// template's monster with the asked HP and defense (总指挥 2026-12-31 ②).
func (s *Service) PlaceDummy(ctx context.Context, by port.GMCaller, req *pb.PlaceDummyRequest) (*pb.PlaceDummyResponse, error) {
	in, err := s.gmInstance(by, req.GetMapInstanceId())
	if err != nil {
		return nil, err
	}
	if req.GetHpMax() <= 0 {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "dummy HP %d", req.GetHpMax())
	}
	return gmTask(ctx, in, func(t zone.Tick) (*pb.PlaceDummyResponse, pb.ErrorCode) {
		in.rec.gm(t, opDummy, by, 0, req)
		return s.deps.Runtime.dummyOn(t, in.sc, req, by.SessionID)
	})
}

// dummyOn puts req's dummy into sc (on its loop; live and replay).
func (rt *Runtime) dummyOn(t zone.Tick, sc *scene.Scene, req *pb.PlaceDummyRequest, session string) (*pb.PlaceDummyResponse, pb.ErrorCode) {
	at := ptOf(req.GetPosition())
	if !sc.Standable(at) {
		return nil, pb.ErrorCode_ERROR_CODE_GM_DESTINATION_BLOCKED
	}
	e, code := rt.dummy(req, at)
	if code != 0 {
		return nil, code
	}
	p, err := sc.AddGM(t, e, session)
	if err != nil {
		return nil, pb.ErrorCode_ERROR_CODE_INTERNAL
	}
	return &pb.PlaceDummyResponse{EntityId: uint64(p.ID)}, 0
}

// dummy builds the entity PlaceDummy asks for. With template_id it is that
// monster template (its skills, AI and boss phases; the phase thresholds
// are shares of HP max, so they follow the asked HP) with the template's
// home circle; fights_back=false strips its skills and moves=false roots
// it (总指挥 2026-12-31 ②). Only HP max and defense come from req.
func (rt *Runtime) dummy(req *pb.PlaceDummyRequest, at geom.Pt) (entity.Entity, pb.ErrorCode) {
	var e entity.Entity
	if id := req.GetTemplateId(); id != "" || req.GetFightsBack() || req.GetMoves() {
		if id == "" {
			id = dummyMonster
		}
		tpl, ok := rt.tpls[id] // active rows only: a draft is unknown, as in SpawnMonster
		if !ok {
			return e, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN
		}
		var err error
		if e, err = rt.factory.Monster(tpl, at); err != nil {
			return e, pb.ErrorCode_ERROR_CODE_INTERNAL
		}
		if !req.GetFightsBack() {
			e.Mob.Skills = nil
		}
		if !req.GetMoves() {
			setBaseStat(&e, attr.StatMoveSpeed, 0)
		}
		if req.GetTemplateId() == "" {
			e.Mob.Leash = dummyLeash
		}
		e.Home = entity.Home{Pos: at, ReturnRadius: e.Mob.Leash}
	} else {
		var err error
		if e, err = rt.factory.Dummy(gmDummyID, at, rt.node, req.GetHpMax()); err != nil {
			return e, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE
		}
	}
	setBaseStat(&e, attr.StatHPMax, req.GetHpMax())
	setBaseStat(&e, attr.StatDef, req.GetDefense())
	attrs.Fill(&e)
	return e, 0
}

// setBaseStat sets one stat of e's base panel (dummy settings).
func setBaseStat(e *entity.Entity, id attr.StatID, v int64) {
	b, _ := e.Attrs.Base()
	if i, ok := id.Index(); ok {
		b.Values[i] = v
	}
	e.Attrs.SetBase(b)
	e.Stats = b
}

// SetAttributes implements gmapi.WorldDebugger: each override is a fixed
// GM source of its stat (gmapi already checked IDs and bounds).
func (s *Service) SetAttributes(ctx context.Context, by port.GMCaller, req *pb.SetAttributesRequest) (*pb.SetAttributesResponse, error) {
	return gmOnTarget(ctx, s, by, req.GetTarget(), func(t zone.Tick, in *instance, e *entity.Entity) (*pb.SetAttributesResponse, pb.ErrorCode) {
		in.rec.gm(t, opAttrs, by, e.ID, req)
		if err := setAttrsOn(t, in.sc, e, by, req); err != nil {
			return nil, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE
		}
		res := &pb.SetAttributesResponse{PanelVersion: e.Stats.PanelVersion}
		for i, id := range attr.AllStats() {
			res.Stats = append(res.Stats, &pb.StatEntry{StatId: string(id), Value: e.Stats.Values[i]})
		}
		return res, 0
	})
}

// setAttrsOn applies req's overrides to e (live and replay). Each override
// adds one fixed source of its stat; it does not set the value. A
// character's sources are on the permanent layer; an entity built on a
// base panel (monster, dummy) takes only combat sources on top of it
// (attr.WithCombatSources), so its GM sources are combat sources
// (总指挥 2026-12-31 ②).
func setAttrsOn(t zone.Tick, sc *scene.Scene, e *entity.Entity, by port.GMCaller, req *pb.SetAttributesRequest) error {
	layer := attr.LayerPermanent
	if _, ok := e.Attrs.Base(); ok {
		layer = attr.LayerCombat
	}
	srcs := make([]attr.Source, 0, len(req.GetOverrides()))
	for _, o := range req.GetOverrides() {
		srcs = append(srcs, attr.Source{ID: attr.SourceID("gm." + o.GetStatId()), Stat: attr.StatID(o.GetStatId()),
			Kind: attr.KindFixed, Layer: layer, Raw: o.GetValue()})
	}
	return sc.SetGMAttributes(t, e, by.SessionID, srcs, req.GetReplaceAll())
}

// Teleport implements gmapi.WorldDebugger: within the target's instance,
// or to another instance (characters only, transfer.go, P1-A19).
func (s *Service) Teleport(ctx context.Context, by port.GMCaller, req *pb.TeleportRequest) (*pb.TeleportResponse, error) {
	if id := port.MapInstanceID(req.GetMapInstanceId()); id != "" {
		ref, err := s.target(req.GetTarget())
		if err == nil {
			err = owned(by, ref.in)
		}
		if err != nil {
			return nil, err
		}
		if ref.in.id != id {
			return s.crossTeleport(ctx, by, req)
		}
	}
	return gmOnTarget(ctx, s, by, req.GetTarget(), func(t zone.Tick, in *instance, e *entity.Entity) (*pb.TeleportResponse, pb.ErrorCode) {
		in.rec.gm(t, opTeleport, by, e.ID, req)
		if code := in.sc.Teleport(t, e, ptOf(req.GetPosition())); code != 0 {
			return nil, code
		}
		p := e.Move.Pos()
		return &pb.TeleportResponse{MapInstanceId: string(in.id), Position: &pb.Vec2{XMm: int32(p.X), YMm: int32(p.Y)}}, 0
	})
}

// ClearCooldowns implements gmapi.WorldDebugger.
func (s *Service) ClearCooldowns(ctx context.Context, by port.GMCaller, req *pb.ClearCooldownsRequest) (*pb.ClearCooldownsResponse, error) {
	return gmOnTarget(ctx, s, by, req.GetTarget(), func(t zone.Tick, in *instance, e *entity.Entity) (*pb.ClearCooldownsResponse, pb.ErrorCode) {
		in.rec.gm(t, opCooldowns, by, e.ID, nil)
		in.sc.ClearCooldowns(t, e)
		return &pb.ClearCooldownsResponse{}, 0
	})
}

// SetInvincible implements gmapi.WorldDebugger.
func (s *Service) SetInvincible(ctx context.Context, by port.GMCaller, req *pb.SetInvincibleRequest) (*pb.SetInvincibleResponse, error) {
	return gmOnTarget(ctx, s, by, req.GetTarget(), func(t zone.Tick, in *instance, e *entity.Entity) (*pb.SetInvincibleResponse, pb.ErrorCode) {
		in.rec.gm(t, opInvincible, by, e.ID, req)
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
	return gmOnTarget(ctx, s, by, req.GetTarget(), func(t zone.Tick, in *instance, e *entity.Entity) (*pb.UnlockSkillsResponse, pb.ErrorCode) {
		if e.Kind != entity.Player {
			return nil, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN
		}
		in.rec.gm(t, opUnlock, by, e.ID, req)
		return unlockOn(t, in.sc, e, by, req), 0
	})
}

// unlockOn opens req's debug unlock on player e (live and replay).
func unlockOn(t zone.Tick, sc *scene.Scene, e *entity.Entity, by port.GMCaller, req *pb.UnlockSkillsRequest) *pb.UnlockSkillsResponse {
	ids := make([]build.SkillID, 0, len(req.GetSkillIds()))
	for _, id := range req.GetSkillIds() {
		ids = append(ids, build.SkillID(id))
	}
	e.GMSession, e.GMDebug = true, by.SessionID
	res := &pb.UnlockSkillsResponse{}
	for _, id := range sc.UnlockSkills(t, e, by, req.GetUnlockAll(), ids) {
		res.UnlockedSkillIds = append(res.UnlockedSkillIds, string(id))
	}
	return res
}

// SwitchManual implements gmapi.WorldDebugger (session-only, no cost).
func (s *Service) SwitchManual(ctx context.Context, by port.GMCaller, req *pb.SwitchManualRequest) (*pb.SwitchManualResponse, error) {
	if err := s.debugAllowed(by); err != nil {
		return nil, err
	}
	return gmOnTarget(ctx, s, by, req.GetTarget(), func(t zone.Tick, in *instance, e *entity.Entity) (*pb.SwitchManualResponse, pb.ErrorCode) {
		if e.Kind != entity.Player {
			return nil, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN
		}
		in.rec.gm(t, opManual, by, e.ID, req)
		e.GMSession, e.GMDebug = true, by.SessionID
		if code := in.sc.SwitchManual(t, e, by, build.ManualID(req.GetManualId())); code != 0 {
			return nil, code
		}
		v := e.SkillView
		return &pb.SwitchManualResponse{ManualId: v.GetManualId(), EquippedSkillIds: v.GetEquippedSkillIds()}, 0
	})
}

// EndGMSession implements gmapi.SessionEnder: the session's test range
// closes (its characters go back first, P1-A19), then on every map the
// session's unlocks, manual switch, invincibility and attribute override
// end at once.
func (s *Service) EndGMSession(ctx context.Context, by port.GMCaller) error {
	if err := s.closeSessionRanges(ctx, by.SessionID); err != nil {
		return err
	}
	for _, in := range s.instances {
		if _, err := gmTask(ctx, in, func(t zone.Tick) (struct{}, pb.ErrorCode) {
			in.rec.gm(t, opEndGM, by, 0, nil)
			in.sc.EndGMSession(t, by.SessionID)
			return struct{}{}, 0
		}); err != nil {
			return err
		}
	}
	return nil
}

// DespawnEntity implements gmapi.WorldDebugger (ISS-411①): a GM-spawned
// monster or dummy leaves its map on the loop with no settlement
// (scene.DespawnGM). Anything else is PERMISSION_DENIED; an entity not on
// the instance is WORLD_NOT_IN_MAP.
func (s *Service) DespawnEntity(ctx context.Context, by port.GMCaller, req *pb.DespawnEntityRequest) (*pb.DespawnEntityResponse, error) {
	in, err := s.gmInstance(by, req.GetMapInstanceId())
	if err != nil {
		return nil, err
	}
	return gmTask(ctx, in, func(t zone.Tick) (*pb.DespawnEntityResponse, pb.ErrorCode) {
		e, ok := in.sc.Entities().Get(entity.ID(req.GetEntityId()))
		if !ok {
			return nil, pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP
		}
		res := &pb.DespawnEntityResponse{EntityId: uint64(e.ID), TemplateId: e.Template}
		if code := in.sc.DespawnGM(t, e); code != 0 {
			return nil, code
		}
		in.rec.gm(t, opDespawn, by, e.ID, nil)
		return res, 0
	})
}
