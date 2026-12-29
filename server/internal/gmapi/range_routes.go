package gmapi

import (
	"context"
	"net/http"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// RangeObserver is the world side of the test-range observation and
// control routes (P1-A20; docs/architecture/test-range.md TR-14, TR-15,
// TR-19 to TR-21; P1-D16):
//
//	POST /shj.v1.GmDebugService/GetSettlementDetails   (GetSettlementDetailsRequest)
//	POST /shj.v1.GmDebugService/GetAttributeSources    (GetAttributeSourcesRequest)
//	POST /shj.v1.GmDebugService/SubscribeCombatEvents  (stream, one response per line)
//	POST /shj.v1.GmDebugService/SetRangeTime           (SetRangeTimeRequest)
//	POST /shj.v1.GmDebugService/SetRangeRandom         (SetRangeRandomRequest)
//	POST /shj.v1.GmDebugService/ExportRangeRecord      (ExportRangeRecordRequest)
//	POST /shj.v1.GmDebugService/ReplayRangeRecord      (ReplayRangeRecordRequest)
//
// Bodies are protojson of the A line's world_range.proto messages; the
// methods are not declared as rpcs in gm.proto (that needs a contract task),
// they are served by name like SaveRangeCase. Like every route they need
// the GM key and session and write ops.action.executed; the world answers
// GM_RANGE_ONLY on a normal map and PERMISSION_DENIED for another session's
// range. world.Service implements it (contract_test.go).
type RangeObserver interface {
	GetSettlementDetails(ctx context.Context, by port.GMCaller, req *pb.GetSettlementDetailsRequest) (*pb.GetSettlementDetailsResponse, error)
	GetAttributeSources(ctx context.Context, by port.GMCaller, req *pb.GetAttributeSourcesRequest) (*pb.GetAttributeSourcesResponse, error)
	SubscribeCombatEvents(ctx context.Context, by port.GMCaller, req *pb.SubscribeCombatEventsRequest, sink func(*pb.SubscribeCombatEventsResponse) error) error
	SetRangeTime(ctx context.Context, by port.GMCaller, req *pb.SetRangeTimeRequest) (*pb.SetRangeTimeResponse, error)
	SetRangeRandom(ctx context.Context, by port.GMCaller, req *pb.SetRangeRandomRequest) (*pb.SetRangeRandomResponse, error)
	ExportRangeRecord(ctx context.Context, by port.GMCaller, req *pb.ExportRangeRecordRequest) (*pb.ExportRangeRecordResponse, error)
	ReplayRangeRecord(ctx context.Context, by port.GMCaller, req *pb.ReplayRangeRecordRequest) (*pb.ReplayRangeRecordResponse, error)
}

// ReplayRangeRecordMethod takes an uploaded record, larger than the other
// bodies.
const ReplayRangeRecordMethod = "ReplayRangeRecord"

// maxReplayBody bounds a replay upload (an engineering guard: a record
// keeps at most 200000 inputs, base64 in protojson).
const maxReplayBody = 16 << 20

// bodyLimit is the request size bound of a method.
func bodyLimit(method string) int {
	if method == ReplayRangeRecordMethod {
		return maxReplayBody
	}
	return maxDebugBody
}

func (s *DebugServer) rangeRoutes(routes map[string]handler) {
	o, ok := s.cfg.World.(RangeObserver)
	if !ok {
		return
	}
	routes["GetSettlementDetails"] = unary(func() *pb.GetSettlementDetailsRequest { return &pb.GetSettlementDetailsRequest{} },
		instanceOf[*pb.GetSettlementDetailsRequest], o.GetSettlementDetails)
	routes["GetAttributeSources"] = unary(func() *pb.GetAttributeSourcesRequest { return &pb.GetAttributeSourcesRequest{} },
		targetOf[*pb.GetAttributeSourcesRequest], o.GetAttributeSources)
	routes["SetRangeTime"] = unary(func() *pb.SetRangeTimeRequest { return &pb.SetRangeTimeRequest{} },
		instanceOf[*pb.SetRangeTimeRequest], o.SetRangeTime)
	routes["SetRangeRandom"] = unary(func() *pb.SetRangeRandomRequest { return &pb.SetRangeRandomRequest{} },
		instanceOf[*pb.SetRangeRandomRequest], o.SetRangeRandom)
	routes["ExportRangeRecord"] = unary(func() *pb.ExportRangeRecordRequest { return &pb.ExportRangeRecordRequest{} },
		instanceOf[*pb.ExportRangeRecordRequest], o.ExportRangeRecord)
	routes[ReplayRangeRecordMethod] = unary(func() *pb.ReplayRangeRecordRequest { return &pb.ReplayRangeRecordRequest{} },
		checkReplay, o.ReplayRangeRecord)
	routes["SubscribeCombatEvents"] = s.subscribeCombatEvents(o)
}

type instanced interface{ GetMapInstanceId() string }

func instanceOf[R instanced](r R) (string, error) { return instanceText(r.GetMapInstanceId()) }

func checkReplay(r *pb.ReplayRangeRecordRequest) (string, error) {
	if len(r.GetRecord()) == 0 {
		return "-", invalid("record is required")
	}
	return "replay", nil
}

// subscribeCombatEvents streams the range's combat events, one protojson
// SubscribeCombatEventsResponse per line, until the client disconnects.
func (s *DebugServer) subscribeCombatEvents(o RangeObserver) handler {
	return func(ctx context.Context, w http.ResponseWriter, c *callCtx) error {
		req := &pb.SubscribeCombatEventsRequest{}
		if err := protojson.Unmarshal(c.body, req); err != nil {
			e := invalid("request: %v", err)
			writeError(w, http.StatusBadRequest, e)
			return e
		}
		target, err := instanceText(req.GetMapInstanceId())
		c.target = target
		if err != nil {
			writeError(w, statusOf(err), err)
			return err
		}
		s.sessions.stream(c.by, 1, s.cfg.Clock.Now())
		defer func() { s.sessions.stream(c.by, -1, s.cfg.Clock.Now()) }()
		out := &ndjson{w: w}
		err = o.SubscribeCombatEvents(ctx, c.by, req, func(r *pb.SubscribeCombatEventsResponse) error { return out.write(r) })
		return out.finish(err)
	}
}

// ndjson writes a stream reply: one protojson message per line, flushed.
// An error before the first line is answered as an error reply.
type ndjson struct {
	w       http.ResponseWriter
	started bool
}

func (n *ndjson) write(m proto.Message) error {
	b, err := protojson.Marshal(m)
	if err != nil {
		return err
	}
	if !n.started {
		n.w.Header().Set("Content-Type", "application/x-ndjson")
		n.started = true
	}
	if _, err := n.w.Write(append(b, '\n')); err != nil {
		return err
	}
	if f, ok := n.w.(http.Flusher); ok {
		f.Flush()
	}
	return nil
}

func (n *ndjson) finish(err error) error {
	if err != nil && !n.started {
		writeError(n.w, statusOf(err), err)
		return err
	}
	if !n.started {
		n.w.Header().Set("Content-Type", "application/x-ndjson")
		n.w.WriteHeader(http.StatusOK)
	}
	return nil
}
