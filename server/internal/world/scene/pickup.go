package scene

import (
	"errors"
	"slices"
	"strconv"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Pickups (P2-A13; world_loot.proto PickupRequest; CONTRACT.md §7): the
// loop prechecks each drop of a request in order — the player's state,
// the drop on the ground, the pickup range, the protection and one pickup
// in flight per drop — answers the refused ones itself and hands the rest
// out of the loop (each drop its own B line transaction). The outcomes come
// back through PickupDone and go to the player as one AssetCommandResult
// with a pickups entry per drop, in the request's order.

// PickupRequest is the part of a pickup that passed the loop precheck.
type PickupRequest struct {
	Character      port.CharacterID
	RequestID      string
	Drops          []int64
	Tick           uint64
	ReceivedUnixMs int64
}

// Requests are the per-drop kernel requests of the pickup.
func (q PickupRequest) Requests() []lootplan.PickupRequest {
	out := make([]lootplan.PickupRequest, len(q.Drops))
	for i, d := range q.Drops {
		out[i] = lootplan.PickupRequest{CharacterID: int64(q.Character), RequestID: q.RequestID, DropID: d,
			Tick: q.Tick, ReceivedUnixMs: q.ReceivedUnixMs}
	}
	return out
}

// PickupOutcome is one drop's pickup outcome: the kernel's result, or an
// error (a *port.Error refusal; anything else leaves the outcome unknown).
type PickupOutcome struct {
	DropID int64
	Result *pb.AssetCommandResult
	Err    error
}

type pickKey struct {
	c   port.CharacterID
	req string
}

// pickWait is a pickup request in flight: its drops in order and the
// results the loop already gave.
type pickWait struct {
	conn  port.ConnID
	order []string
	items map[string]*pb.PickupItemResult
	res   []*pb.AssetCommandResult
	// q is the request handed out, deadline when it is handed out again
	// if its outcome has not come back (0: no outcome wait; ISS-394).
	q        PickupRequest
	deadline int64
}

func refusal(drop string, r pb.AssetResult, code pb.ErrorCode) *pb.PickupItemResult {
	return &pb.PickupItemResult{DropId: drop, Result: r, ErrorCode: code}
}

// pickupCommand takes a PickupRequest of player e and reports whether it
// was one (without ground drops it goes to the asset gateway as before).
func (s *Scene) pickupCommand(t zone.Tick, cmd *port.Command, e *entity.Entity) bool {
	p := cmd.Envelope.GetPickupRequest()
	if p == nil || s.gnd == nil || e.Kind != entity.Player {
		return false
	}
	req := cmd.Envelope.GetRequestId()
	key := pickKey{cmd.Character, req}
	if _, busy := s.gnd.picks[key]; busy {
		return true // a resend while in flight: the result follows
	}
	w := &pickWait{conn: cmd.Conn, order: dedupe(p.GetDropIds()), items: map[string]*pb.PickupItemResult{}}
	if req == "" || len(w.order) == 0 {
		s.answerPickup(t, cmd.Character, req, w, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
		return true
	}
	if code := pickupState(e); code != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		s.answerPickup(t, cmd.Character, req, w, code)
		return true
	}
	fwd := s.precheckDrops(t, e, w)
	if len(fwd) == 0 {
		s.answerPickup(t, cmd.Character, req, w, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
		return true
	}
	s.gnd.picks[key] = w
	if s.cfg.Assets != nil {
		s.cfg.Assets.Begin(t.Seq, cmd.Character, cmd.Conn, &pb.AssetCommand{RequestId: req,
			Operation: pb.AssetOperation_ASSET_OPERATION_PICKUP, TargetIds: w.order}, cmd.ReceivedUnixMs)
	}
	q := PickupRequest{Character: cmd.Character, RequestID: req, Drops: fwd, Tick: t.Seq, ReceivedUnixMs: cmd.ReceivedUnixMs}
	if s.cfg.Pickup == nil {
		outs := make([]PickupOutcome, len(fwd))
		for i, d := range fwd {
			outs[i] = PickupOutcome{DropID: d, Err: port.Errorf(pb.ErrorCode_ERROR_CODE_UNAVAILABLE, "pickup not wired")}
		}
		s.PickupDone(t, q, outs)
		return true
	}
	w.q = q
	if s.gnd.rules.OutcomeWait > 0 {
		w.deadline = int64(t.At) + s.gnd.rules.OutcomeWait
	}
	s.cfg.Pickup(q)
	return true
}

// pickupState is the player state column of the precheck: dead,
// channelling (读条) or leaving the map cannot pick.
func pickupState(e *entity.Entity) pb.ErrorCode {
	switch {
	case !e.Alive:
		return pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD
	case e.Channel.Active():
		return pb.ErrorCode_ERROR_CODE_WORLD_CHANNELING
	case e.Handoff:
		return pb.ErrorCode_ERROR_CODE_WORLD_BUSY
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

// precheckDrops checks each drop and returns those to commit; refused
// drops get their result in w. A drop closed on this loop (a resend after
// a lost response) goes to the kernel, which answers from the database.
func (s *Scene) precheckDrops(t zone.Tick, e *entity.Entity, w *pickWait) []int64 {
	now, c := int64(t.At), int64(e.Character)
	r2 := s.gnd.rules.PickupRange * s.gnd.rules.PickupRange
	var fwd []int64
	for _, ids := range w.order {
		id, err := strconv.ParseInt(ids, 10, 64)
		d, live := s.gnd.table.Get(id)
		var code pb.ErrorCode
		switch {
		case err != nil || id <= 0:
			code = pb.ErrorCode_ERROR_CODE_LOOT_NOT_FOUND
		case !live && s.gnd.table.Closed(id):
			fwd = append(fwd, id)
			continue
		case !live:
			code = pb.ErrorCode_ERROR_CODE_LOOT_NOT_FOUND
		case now >= d.ExpiresAt:
			code = pb.ErrorCode_ERROR_CODE_LOOT_EXPIRED
		case geom.Dist2(e.Move.Pos(), d.Pos) > r2:
			code = pb.ErrorCode_ERROR_CODE_LOOT_OUT_OF_RANGE
		case !d.PickableBy(c, now):
			code = pb.ErrorCode_ERROR_CODE_LOOT_PROTECTED
		case !s.gnd.table.BeginPick(id, c):
			w.items[ids] = refusal(ids, pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE, pb.ErrorCode_ERROR_CODE_ASSET_PENDING)
			continue
		default:
			fwd = append(fwd, id)
			continue
		}
		w.items[ids] = refusal(ids, pb.AssetResult_ASSET_RESULT_REJECTED, code)
	}
	return fwd
}

// PickupDone takes the outcomes of a forwarded pickup on the loop: a drop
// picked (by this player or, as the kernel says, already by someone) or
// expired leaves the ground; bag full, protected or unknown keep it. The
// player gets the merged result. A late duplicate (the request was handed
// out again after the outcome wait and already answered; ISS-394) only
// brings the ground in line with the kernel: no second answer, no second
// quest count. Call it on the loop.
func (s *Scene) PickupDone(t zone.Tick, q PickupRequest, outs []PickupOutcome) {
	s.begin(t)
	if s.gnd == nil {
		return
	}
	key := pickKey{q.Character, q.RequestID}
	w := s.gnd.picks[key]
	if w == nil {
		s.latePickup(t, q, outs)
		return
	}
	delete(s.gnd.picks, key)
	for _, o := range outs {
		s.gnd.table.EndPick(o.DropID)
		res := o.result(q.RequestID)
		s.closeByPickup(o.DropID, res, int64(t.At))
		s.questsAfterPickup(q.Character, res)
		ids := strconv.FormatInt(o.DropID, 10)
		w.items[ids] = refusal(ids, res.GetResult(), res.GetErrorCode())
		w.res = append(w.res, res)
	}
	s.answerPickup(t, q.Character, q.RequestID, w, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
}

// result is the kernel's result of o, or one made from its error: a
// *port.Error is a definite refusal (nothing changed), anything else
// unknown.
func (o PickupOutcome) result(req string) *pb.AssetCommandResult {
	if o.Result != nil {
		return o.Result
	}
	r := pb.AssetResult_ASSET_RESULT_UNKNOWN
	if pe := (*port.Error)(nil); errors.As(o.Err, &pe) {
		r = pb.AssetResult_ASSET_RESULT_REJECTED
	}
	return &pb.AssetCommandResult{RequestId: req, Result: r, ErrorCode: port.CodeOf(o.Err)}
}

// latePickup applies a late duplicate pickup outcome to the ground only.
func (s *Scene) latePickup(t zone.Tick, q PickupRequest, outs []PickupOutcome) {
	for _, o := range outs {
		s.closeByPickup(o.DropID, o.result(q.RequestID), int64(t.At))
	}
}

// closeByPickup applies one drop's pickup outcome to the ground.
func (s *Scene) closeByPickup(drop int64, res *pb.AssetCommandResult, now int64) {
	switch {
	case res.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS,
		res.GetErrorCode() == pb.ErrorCode_ERROR_CODE_LOOT_ALREADY_PICKED:
		_ = s.gnd.table.Close(drop, lootplan.StatePicked, now)
	case res.GetErrorCode() == pb.ErrorCode_ERROR_CODE_LOOT_EXPIRED:
		_ = s.gnd.table.Close(drop, lootplan.StateExpired, now)
	}
}

// answerPickup sends the merged result of a pickup request. A request-wide
// code (player state, malformed request) refuses every drop with it.
func (s *Scene) answerPickup(t zone.Tick, c port.CharacterID, req string, w *pickWait, all pb.ErrorCode) {
	out := &pb.AssetCommandResult{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_PICKUP}
	for _, id := range w.order {
		it := w.items[id]
		if all != pb.ErrorCode_ERROR_CODE_UNSPECIFIED || it == nil {
			code := all
			if code == pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
				code = pb.ErrorCode_ERROR_CODE_LOOT_NOT_FOUND
			}
			it = refusal(id, pb.AssetResult_ASSET_RESULT_REJECTED, code)
		}
		out.Pickups = append(out.Pickups, it)
	}
	out.Result, out.ErrorCode = overall(out.Pickups, all)
	for _, r := range w.res {
		mergeResult(out, r)
	}
	s.sendPickup(t, c, w.conn, out)
}

// overall is the result of the whole request (asset.proto pickups): any
// SUCCESS is SUCCESS, else any UNKNOWN is UNKNOWN, else the first failure.
func overall(items []*pb.PickupItemResult, all pb.ErrorCode) (pb.AssetResult, pb.ErrorCode) {
	if len(items) == 0 {
		return pb.AssetResult_ASSET_RESULT_REJECTED, all
	}
	for _, want := range []pb.AssetResult{pb.AssetResult_ASSET_RESULT_SUCCESS, pb.AssetResult_ASSET_RESULT_UNKNOWN} {
		if slices.ContainsFunc(items, func(it *pb.PickupItemResult) bool { return it.GetResult() == want }) {
			return want, pb.ErrorCode_ERROR_CODE_UNSPECIFIED
		}
	}
	return items[0].GetResult(), items[0].GetErrorCode()
}

// mergeResult folds one drop's kernel result into the request's result:
// grants add up, views merge (later container and item states replace
// earlier ones), the last commit time and the first root event stay.
func mergeResult(out, r *pb.AssetCommandResult) {
	out.Grants = append(out.Grants, r.GetGrants()...)
	out.CommittedAtUnixMs = max(out.CommittedAtUnixMs, r.GetCommittedAtUnixMs())
	if out.RootEventId == "" {
		out.RootEventId = r.GetRootEventId()
	}
	if v := r.GetViews(); v != nil {
		if out.Views == nil {
			out.Views = &pb.AssetViewSync{}
		}
		mergeViews(out.Views, v)
	}
}

func mergeViews(dst, src *pb.AssetViewSync) {
	for _, c := range src.GetContainers() {
		dst.Containers = slices.DeleteFunc(dst.Containers, func(x *pb.ContainerView) bool { return x.GetKind() == c.GetKind() })
		dst.Containers = append(dst.Containers, c)
	}
	for _, it := range src.GetItems() {
		dst.Items = slices.DeleteFunc(dst.Items, func(x *pb.ItemInstanceView) bool { return x.GetInstanceId() == it.GetInstanceId() })
		dst.Items = append(dst.Items, it)
	}
	for _, st := range src.GetStacks() {
		dst.Stacks = slices.DeleteFunc(dst.Stacks, func(x *pb.StackView) bool { return x.GetStackId() == st.GetStackId() })
		dst.Stacks = append(dst.Stacks, st)
	}
	for _, id := range src.GetRemovedItemIds() {
		if !slices.Contains(dst.RemovedItemIds, id) {
			dst.RemovedItemIds = append(dst.RemovedItemIds, id)
		}
	}
	for _, id := range src.GetPendingCleared() {
		if !slices.Contains(dst.PendingCleared, id) {
			dst.PendingCleared = append(dst.PendingCleared, id)
		}
	}
	for _, k := range src.GetKindsIncluded() {
		if !slices.Contains(dst.KindsIncluded, k) {
			dst.KindsIncluded = append(dst.KindsIncluded, k)
		}
	}
	if src.GetConfigHash() != "" {
		dst.ConfigHash = src.GetConfigHash()
	}
}

// sendPickup sends a pickup result through the asset gateway (pending
// marks) or, without one, straight to the player's connection.
func (s *Scene) sendPickup(t zone.Tick, c port.CharacterID, conn port.ConnID, res *pb.AssetCommandResult) {
	if s.cfg.Assets != nil {
		if _, here := s.ents.ByCharacter(c); !here {
			return // left the map: its marks went with it (Gate.Forget)
		}
		s.cfg.Assets.Track(c, conn)
		s.cfg.Assets.Finish(t.Seq, c, res)
		return
	}
	if s.cfg.Downlink == nil {
		return
	}
	if e, ok := s.ents.ByCharacter(c); ok && e.Conn != "" {
		conn = e.Conn
	}
	if res.GetResult() != pb.AssetResult_ASSET_RESULT_UNKNOWN {
		if res.Views == nil {
			res.Views = &pb.AssetViewSync{}
		}
		if !slices.Contains(res.Views.PendingCleared, res.GetRequestId()) {
			res.Views.PendingCleared = append(res.Views.PendingCleared, res.GetRequestId())
		}
	}
	env := &pb.Envelope{RequestId: res.GetRequestId(), ServerTick: t.Seq,
		Payload: &pb.Envelope_AssetCommandResult{AssetCommandResult: proto.Clone(res).(*pb.AssetCommandResult)}}
	_ = s.cfg.Downlink.Send(conn, port.Outbound{Envelope: env})
}

// dedupe keeps the first of each drop ID, in order (world_loot.proto).
func dedupe(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}
