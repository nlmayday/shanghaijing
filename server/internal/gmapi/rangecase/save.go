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

// SaveRequest is the body of a save ("保存为用例"; JSON, the same field
// spelling as the GM routes' protojson). It is a plain JSON message, not a
// gm.proto one: a protocol message needs a contract task (P1-D16 may move
// it there).
type SaveRequest struct {
	// MapInstanceID is the caller's range (the local range fills it in).
	MapInstanceID string `json:"mapInstanceId"`
	// CaseID is the case id (schema id pattern) and file name stem.
	CaseID string `json:"caseId"`
	Note   string `json:"note,omitempty"`
	// SinceUnixMs starts the window of casts and hits (0: whole record).
	SinceUnixMs int64 `json:"sinceUnixMs,omitempty"`
	// DPSBandBps adds a damage-per-second band (observed ± bp; 0 none).
	DPSBandBps int64 `json:"dpsBandBps,omitempty"`
	// Seed is the case's combat seed.
	Seed uint64 `json:"seed,omitempty"`
}

// SaveResponse is the saved case for download (nothing is written on the
// server).
type SaveResponse struct {
	FileName   string   `json:"fileName"`
	CaseYAML   string   `json:"caseYaml"`
	ConfigHash string   `json:"configHash"`
	Warnings   []string `json:"warnings,omitempty"`
}

// Check checks a request before the world is read.
func (r SaveRequest) Check() error {
	if r.MapInstanceID == "" {
		return invalid("mapInstanceId is required")
	}
	return r.options().check()
}

func (r SaveRequest) options() Options {
	return Options{ID: r.CaseID, Note: r.Note, SinceUnixMs: r.SinceUnixMs, DPSBandBP: r.DPSBandBps, Seed: r.Seed}
}

// Save builds the case of the caller's range req names. The record is read
// before the details, so every kept settlement's cast is in it.
func Save(ctx context.Context, src Source, by port.GMCaller, req SaveRequest) (*SaveResponse, error) {
	if err := req.Check(); err != nil {
		return nil, err
	}
	rec, err := src.ExportRangeRecord(ctx, by, &pb.ExportRangeRecordRequest{MapInstanceId: req.MapInstanceID})
	if err != nil {
		return nil, err
	}
	ds, err := src.GetSettlementDetails(ctx, by, &pb.GetSettlementDetailsRequest{MapInstanceId: req.MapInstanceID})
	if err != nil {
		return nil, err
	}
	res, err := Build(rec.GetRecord(), ds.GetDetails(), req.options())
	if err != nil {
		return nil, err
	}
	return &SaveResponse{FileName: res.FileName, CaseYAML: string(res.YAML), ConfigHash: res.ConfigHash, Warnings: res.Warnings}, nil
}
