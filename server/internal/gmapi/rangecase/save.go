package rangecase

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Source is the world's range record and settlement details (P1-A20),
// declared where it is used; world.Service implements it. Both calls only
// answer for the caller's own range (GM_RANGE_ONLY, PERMISSION_DENIED).
type Source interface {
	ExportRangeRecord(ctx context.Context, by port.GMCaller, req *pb.ExportRangeRecordRequest) (*pb.ExportRangeRecordResponse, error)
	GetSettlementDetails(ctx context.Context, by port.GMCaller, req *pb.GetSettlementDetailsRequest) (*pb.GetSettlementDetailsResponse, error)
}

// Save builds the case of the caller's range req names (SaveRangeCase,
// gm.proto). The record is read before the details, so every kept
// settlement's cast is in it.
func Save(ctx context.Context, src Source, by port.GMCaller, req *pb.SaveRangeCaseRequest) (*pb.SaveRangeCaseResponse, error) {
	id := req.GetMapInstanceId()
	rec, err := src.ExportRangeRecord(ctx, by, &pb.ExportRangeRecordRequest{MapInstanceId: id})
	if err != nil {
		return nil, err
	}
	ds, err := src.GetSettlementDetails(ctx, by, &pb.GetSettlementDetailsRequest{MapInstanceId: id})
	if err != nil {
		return nil, err
	}
	res, err := Build(rec.GetRecord(), ds.GetDetails(), Options{ID: req.GetCaseId(), Note: req.GetNote(),
		SinceUnixMs: req.GetSinceUnixMs(), DPSBandBP: int64(req.GetDpsBandBps()), Seed: req.GetSeed()})
	if err != nil {
		return nil, err
	}
	return &pb.SaveRangeCaseResponse{FileName: res.FileName, CaseYaml: string(res.YAML), ConfigHash: res.ConfigHash,
		Warnings: res.Warnings}, nil
}
