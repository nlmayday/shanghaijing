package gmapi

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi/rangecase"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// SaveRangeCaseMethod saves the caller's range session as a case file
// (P1-D17, TR-25; the page's button comes with P1-D16). It is served when
// the world keeps range records (world.Service does, P1-A20); like every
// route it needs the GM key and session and writes ops.action.executed.
const SaveRangeCaseMethod = "SaveRangeCase"

func (s *DebugServer) rangeCaseRoutes(routes map[string]handler) {
	src, ok := s.cfg.World.(rangecase.Source)
	if !ok {
		return
	}
	routes[SaveRangeCaseMethod] = unary(func() *pb.SaveRangeCaseRequest { return &pb.SaveRangeCaseRequest{} }, checkSaveRangeCase,
		func(ctx context.Context, by port.GMCaller, r *pb.SaveRangeCaseRequest) (*pb.SaveRangeCaseResponse, error) {
			return rangecase.Save(ctx, src, by, r)
		})
}

// checkSaveRangeCase checks the request before the world is read.
func checkSaveRangeCase(r *pb.SaveRangeCaseRequest) (string, error) {
	target, err := instanceText(r.GetMapInstanceId())
	if err != nil {
		return target, err
	}
	return target, rangecase.CheckOptions(r.GetCaseId(), int64(r.GetDpsBandBps()), r.GetSinceUnixMs())
}
