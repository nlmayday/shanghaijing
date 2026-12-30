package tx

import (
	"context"
	"log/slog"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// querySubKeys answers a query by request_id alone that found no row
// under the empty sub key (ISS-409, 总指挥裁定 2026-12-31; TX-017): the
// request's per-sub-key results (pickup: one per drop) merged by the
// handler's MergeSubKeys into one FOUND result. IN_PROGRESS while any sub
// key of the request is being executed here or when the results cannot be
// read; NOT_FOUND, as before, when the request has no sub-key result or
// the store cannot list them. Commands without sub keys never store one,
// so they keep their single-row answers.
func (e *Executor) querySubKeys(ctx context.Context, k Key) *pb.AssetResultQueryReply {
	reply := &pb.AssetResultQueryReply{RequestId: k.RequestID, Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_IN_PROGRESS}
	lk, ok := e.d.Store.(SubKeyLookup)
	if !ok {
		return notFound(k)
	}
	if e.inflight.hasRequest(k) {
		return reply
	}
	recs, err := lk.LookupSubKeys(ctx, k)
	if err != nil {
		e.queryWarn(ctx, k, "asset result query: sub-key results unreadable", err)
		return reply
	}
	if len(recs) == 0 {
		return notFound(k)
	}
	subs := make([]SubResult, 0, len(recs))
	for _, rec := range recs {
		var r pb.AssetCommandResult
		if err := proto.Unmarshal(rec.Result, &r); err != nil {
			e.queryWarn(ctx, k, "asset result query: stored sub-key result unreadable", err)
			return reply
		}
		subs = append(subs, SubResult{SubKey: rec.SubKey, CommittedAt: rec.CommittedAt, Result: &r})
	}
	h, ok := e.d.Registry.Lookup(subs[0].Result.GetOperation())
	if !ok || h.MergeSubKeys == nil {
		e.d.Log.ErrorContext(ctx, "asset result query: sub-key results without a merge", slog.String("request_id", k.RequestID),
			slog.Int64("actor", k.Actor), slog.String("operation", OperationName(subs[0].Result.GetOperation())))
		return reply
	}
	reply.Status, reply.Result = pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND, h.MergeSubKeys(k.RequestID, subs)
	return reply
}

func (e *Executor) queryWarn(ctx context.Context, k Key, msg string, err error) {
	e.d.Log.WarnContext(ctx, msg, slog.String("request_id", k.RequestID), slog.Int64("actor", k.Actor),
		slog.String("error", err.Error()))
}

// notFound is the answer for a request never received (P2-S07b).
func notFound(k Key) *pb.AssetResultQueryReply {
	return &pb.AssetResultQueryReply{RequestId: k.RequestID, Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND,
		ErrorCode: pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN}
}
