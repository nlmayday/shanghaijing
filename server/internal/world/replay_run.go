package world

import (
	"context"
	"encoding/json"
	"fmt"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// The offline replay of a range record (P1-A20): a fresh range scene of
// the recorded map, built by the same assembly as a live range, driven tick
// by tick at the recorded times: each tick runs its recorded inputs in
// their recorded order (GM operations and joins, then commands, as the
// loop runs tasks before commands), then the tick's phases through
// zone.RunPhases; inputs a paused range ran after a tick follow its phases.
// The replay touches no running map and saves nothing.

// ReplayRangeRecord replays a record for a GM session of a debug build and
// returns every settlement detail and combat event.
func (s *Service) ReplayRangeRecord(_ context.Context, by port.GMCaller, req *pb.ReplayRangeRecordRequest) (*pb.ReplayRangeRecordResponse, error) {
	rt := s.deps.Runtime
	switch {
	case by.SessionID == "":
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "replays need a GM session")
	case rt == nil || !rt.debug:
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_DEBUG_DISABLED, "replays are off in this build")
	}
	var rec rangeRecord
	if err := json.Unmarshal(req.GetRecord(), &rec); err != nil {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "record: %v", err)
	}
	if rec.Version != recordVersion || rec.Truncated {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "record version %d, truncated %v", rec.Version, rec.Truncated)
	}
	res, err := rt.replay(&rec, sceneOutputs{telemetry: telemetry.Nop{}, downlink: nopDownlink{}, behaviors: s.deps.Behaviors, log: s.deps.Log})
	if err != nil {
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "replay: %v", err)
	}
	return res, nil
}

// nopDownlink drops a replay's frames (the sync phase still runs as live).
type nopDownlink struct{}

func (nopDownlink) Send(port.ConnID, port.Outbound) error        { return nil }
func (nopDownlink) Disconnect(port.ConnID, pb.ErrorCode, string) {}

// replay runs rec in a fresh range scene.
func (rt *Runtime) replay(rec *rangeRecord, out sceneOutputs) (*pb.ReplayRangeRecordResponse, error) {
	mapID := port.MapID(rec.MapID)
	if !rt.rangeOn(mapID) {
		return nil, fmt.Errorf("map %q is not run", mapID)
	}
	logs := newLogHub()
	logs.details = newDetailRing(rt.bundle.Combat.Params)
	logs.details.unbounded = true
	res := &pb.ReplayRangeRecordResponse{ConfigMismatch: rec.ConfigHash != rt.bundle.Combat.Params.ConfigHash ||
		rec.FormulaVersion != rt.bundle.Combat.Params.FormulaVersion}
	var seq uint64
	out.combatLog, out.shieldLog = logs.publisher(), logs.shieldPublisher()
	out.events = func(at num.Millis, ev api.Event) {
		seq++
		res.Events = append(res.Events, eventEntry(seq, at, ev))
	}
	sc, err := rt.buildScene(rt.rangeSpec(mapID, port.MapInstanceID(rec.Instance)), out)
	if err != nil {
		return nil, err
	}
	next, err := rt.runInputs(zone.Tick{}, sc, rec.Inputs, 0, true)
	if err != nil {
		return nil, err
	}
	for s := uint64(1); s <= uint64(len(rec.TickAt)); s++ {
		t := zone.Tick{Seq: s, At: rec.tickAt(s)}
		if next, err = rt.runInputs(t, sc, rec.Inputs, next, false); err != nil {
			return nil, err
		}
		zone.RunPhases(sc, t)
		if next, err = rt.runInputs(t, sc, rec.Inputs, next, true); err != nil {
			return nil, err
		}
	}
	res.Details = logs.details.all()
	return res, nil
}

// runInputs applies the inputs from i that belong to tick t before (post
// false) or after (post true) its phases and returns the next index.
func (rt *Runtime) runInputs(t zone.Tick, sc *scene.Scene, ins []recInput, i int, post bool) (int, error) {
	for ; i < len(ins) && ins[i].Tick == t.Seq && ins[i].Post == post; i++ {
		if err := rt.applyInput(t, sc, &ins[i]); err != nil {
			return i, fmt.Errorf("input %d (%s, tick %d): %w", i, ins[i].Op, t.Seq, err)
		}
	}
	return i, nil
}

// applyInput applies one recorded input to sc through the same code as the
// live loop.
func (rt *Runtime) applyInput(t zone.Tick, sc *scene.Scene, in *recInput) error {
	c, conn, by := port.CharacterID(in.Character), port.ConnID(in.Conn), port.GMCaller{SessionID: in.Session, Operator: in.Operator}
	switch in.Op {
	case opCommand:
		env := &pb.Envelope{}
		if err := proto.Unmarshal(in.Msg, env); err != nil {
			return err
		}
		sc.Command(t, &port.Command{Character: c, Conn: conn, Envelope: env})
	case opJoin:
		if in.Join == nil {
			return fmt.Errorf("join without state")
		}
		a, err := rt.arrivalOf(c, conn, in.Join)
		if err != nil {
			return err
		}
		_, err = joinOn(t, sc, a, in.Join.GM)
		return err
	case opLeave:
		sc.Leave(t, c, conn, in.Force)
	case opEndGM:
		sc.EndGMSession(t, by.SessionID)
	case opSpawn, opDummy, opRandom:
		return rt.applyInstanceOp(t, sc, by, in)
	default:
		e, ok := sc.Entities().Get(entity.ID(in.Entity))
		if !ok {
			return fmt.Errorf("entity %d not in the replay", in.Entity)
		}
		return applyTargetOp(t, sc, e, by, in)
	}
	return nil
}

// applyInstanceOp replays a GM operation on the range itself.
func (rt *Runtime) applyInstanceOp(t zone.Tick, sc *scene.Scene, by port.GMCaller, in *recInput) error {
	switch in.Op {
	case opSpawn:
		req := &pb.SpawnMonsterRequest{}
		if err := proto.Unmarshal(in.Msg, req); err != nil {
			return err
		}
		tpl, ok := rt.tpls[req.GetTemplateId()]
		if !ok {
			return fmt.Errorf("monster template %q", req.GetTemplateId())
		}
		rt.spawnOn(t, sc, tpl, req, by.SessionID)
	case opDummy:
		req := &pb.PlaceDummyRequest{}
		if err := proto.Unmarshal(in.Msg, req); err != nil {
			return err
		}
		rt.dummyOn(t, sc, req, by.SessionID)
	case opRandom:
		req := &pb.SetRangeRandomRequest{}
		if err := proto.Unmarshal(in.Msg, req); err != nil {
			return err
		}
		return sc.SetRandomControl(randomControl(req))
	}
	return nil
}

// applyTargetOp replays a GM operation on entity e.
func applyTargetOp(t zone.Tick, sc *scene.Scene, e *entity.Entity, by port.GMCaller, in *recInput) error {
	var err error
	switch in.Op {
	case opAttrs:
		req := &pb.SetAttributesRequest{}
		if err = proto.Unmarshal(in.Msg, req); err == nil {
			_ = setAttrsOn(t, sc, e, by, req) // a refused override was refused live as well
		}
	case opTeleport:
		req := &pb.TeleportRequest{}
		if err = proto.Unmarshal(in.Msg, req); err == nil {
			sc.Teleport(t, e, ptOf(req.GetPosition()))
		}
	case opCooldowns:
		sc.ClearCooldowns(t, e)
	case opDespawn:
		sc.DespawnGM(t, e) // ISS-411①; a refused despawn was not recorded
	case opInvincible:
		req := &pb.SetInvincibleRequest{}
		if err = proto.Unmarshal(in.Msg, req); err == nil {
			sc.SetInvincible(e, by.SessionID, req.GetEnabled())
		}
	case opUnlock:
		req := &pb.UnlockSkillsRequest{}
		if err = proto.Unmarshal(in.Msg, req); err == nil {
			unlockOn(t, sc, e, by, req)
		}
	case opManual:
		req := &pb.SwitchManualRequest{}
		if err = proto.Unmarshal(in.Msg, req); err == nil {
			e.GMSession, e.GMDebug = true, by.SessionID
			sc.SwitchManual(t, e, by, build.ManualID(req.GetManualId()))
		}
	default:
		err = fmt.Errorf("unknown operation %q", in.Op)
	}
	return err
}
