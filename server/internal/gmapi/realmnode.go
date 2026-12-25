package gmapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// RealmNodeMethod is the GM debug method that sets a test character's
// realm node (P2-S06b, 总指挥 2026-12-25).
const RealmNodeMethod = "SetTestRealmNode"

// RealmNodeSetter runs a GM realm node set through the asset kernel's
// formal command (domain/realm GM_SET_REALM_NODE). It is declared here, at
// the user, and implemented by the game server assembly. Errors carry a
// port error code (port.CodeOf): the asset result's code when refused.
type RealmNodeSetter interface {
	SetTestRealmNode(ctx context.Context, by port.GMCaller, req *pb.SetTestRealmNodeRequest) (*pb.SetTestRealmNodeResponse, error)
}

// checkRealmNode checks the request's shape; the rules (test account, the
// configured node range, idempotency) are the asset command's.
func checkRealmNode(r *pb.SetTestRealmNodeRequest) (string, error) {
	id, err := strconv.ParseInt(r.GetCharacterId(), 10, 64)
	if err != nil || id <= 0 {
		return "-", invalid("character_id is required")
	}
	t := "character:" + r.GetCharacterId()
	switch {
	case r.GetRequestId() == "" || len(r.GetRequestId()) > maxGrantRequestID:
		return t, invalid("request_id is required, at most %d characters", maxGrantRequestID)
	case r.GetNode() == 0:
		return t, invalid("node is required")
	}
	return t, nil
}

// setTestRealmNode is the method's handler: the unary flow, then the
// call's ops target names the nodes from and to, and a structured log line
// records the operator and the change.
func (s *DebugServer) setTestRealmNode(ctx context.Context, w http.ResponseWriter, c *callCtx) error {
	call := func(ctx context.Context, by port.GMCaller, req *pb.SetTestRealmNodeRequest) (*pb.SetTestRealmNodeResponse, error) {
		resp, err := s.cfg.RealmNodes.SetTestRealmNode(ctx, by, req)
		if err != nil {
			return nil, err
		}
		c.target = fmt.Sprintf("character:%s node:%d->%d", req.GetCharacterId(), resp.GetFromNode(), resp.GetToNode())
		char, _ := strconv.ParseInt(req.GetCharacterId(), 10, 64)
		s.cfg.Log.Info(ctx, "gmapi: test realm node set", log.RequestID(c.reqID), log.RoleID(char),
			slog.String("operator", by.Operator), slog.String("command_request_id", req.GetRequestId()),
			slog.Int("node_from", int(resp.GetFromNode())), slog.Int("node_to", int(resp.GetToNode())))
		return resp, nil
	}
	return unary(func() *pb.SetTestRealmNodeRequest { return &pb.SetTestRealmNodeRequest{} }, checkRealmNode, call)(ctx, w, c)
}
