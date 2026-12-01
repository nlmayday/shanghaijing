package world

import (
	"context"
	"errors"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Time and random control of a private test range (TR-20, TR-21,
// P1-A20). Both are the owning GM session's, on its range only: an open
// map answers GM_RANGE_ONLY (and neither its loop nor its scene takes a
// control at all), another session's range PERMISSION_DENIED.

// SetRangeTime pauses, steps or changes the speed of the caller's range.
func (s *Service) SetRangeTime(_ context.Context, by port.GMCaller, req *pb.SetRangeTimeRequest) (*pb.SetRangeTimeResponse, error) {
	in, err := s.rangeOf(by, req.GetMapInstanceId())
	if err != nil {
		return nil, err
	}
	in.rng.touch()
	st, err := in.z.SetTime(zone.TimeControl{Paused: req.GetPaused(), StepTicks: req.GetStepTicks(), SpeedBps: int64(req.GetSpeedBps())})
	switch {
	case errors.Is(err, zone.ErrTimeControl):
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, "%v", err)
	case err != nil:
		return nil, port.Errorf(pb.ErrorCode_ERROR_CODE_GM_RANGE_ONLY, "%v", err)
	}
	return &pb.SetRangeTimeResponse{Paused: st.Paused, SpeedBps: uint32(st.SpeedBps), RangeNowUnixMs: st.Now.UnixMilli()}, nil
}

// randomControl is the resolver control a request asks for.
func randomControl(req *pb.SetRangeRandomRequest) resolve.Control {
	c := resolve.Control{Seed: req.GetFixedSeed()}
	switch req.GetCritControl() {
	case pb.RangeCritControl_RANGE_CRIT_CONTROL_FORCE_CRIT:
		c.Crit = resolve.CritAlways
	case pb.RangeCritControl_RANGE_CRIT_CONTROL_FORCE_NO_CRIT:
		c.Crit = resolve.CritNever
	}
	return c
}

// SetRangeRandom sets the fixed seed and crit control of the caller's
// range; the settlements after it carry the forced mark.
func (s *Service) SetRangeRandom(ctx context.Context, by port.GMCaller, req *pb.SetRangeRandomRequest) (*pb.SetRangeRandomResponse, error) {
	in, err := s.rangeOf(by, req.GetMapInstanceId())
	if err != nil {
		return nil, err
	}
	ctl := randomControl(req)
	return gmTask(ctx, in, func(t zone.Tick) (*pb.SetRangeRandomResponse, pb.ErrorCode) {
		in.rec.gm(t, opRandom, by, 0, req)
		if err := in.sc.SetRandomControl(ctl); err != nil {
			return nil, pb.ErrorCode_ERROR_CODE_GM_RANGE_ONLY
		}
		return &pb.SetRangeRandomResponse{FixedSeed: ctl.Seed, CritControl: critControl(ctl.Crit)}, 0
	})
}
