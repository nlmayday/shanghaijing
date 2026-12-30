package gmapi

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// EquipTestItemMethod is the GM workshop's equip (P2-D09 工坊页装备部分).
const EquipTestItemMethod = "EquipTestItem"

// TestEquipper puts a piece from a test account character's bag on
// through the asset kernel's GM_EQUIP_ITEM (the ITEM_EQUIP handler after a
// test-account check) and answers the panel before and after and the
// piece's budget recheck. Declared here, at the user, and implemented by
// the game server assembly. Errors carry a port error code.
type TestEquipper interface {
	EquipTestItem(ctx context.Context, by port.GMCaller, req *pb.EquipTestItemRequest) (*pb.EquipTestItemResponse, error)
}

// slotID is the shape of a configuration slot ID (item slots "weapon",
// "ring_1").
var slotID = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// checkEquip checks the request's shape; the test account, the piece and
// the slot are the asset command's.
func checkEquip(r *pb.EquipTestItemRequest) (string, error) {
	t, err := characterText(r.GetCharacterId())
	if err != nil {
		return t, err
	}
	n, err := strconv.ParseInt(r.GetItemId(), 10, 64)
	switch {
	case r.GetRequestId() == "" || len(r.GetRequestId()) > maxGrantRequestID:
		return t, invalid("request_id is required, at most %d characters", maxGrantRequestID)
	case err != nil || n <= 0:
		return t, invalid("item_id is required")
	case r.GetEquipSlot() != "" && !slotID.MatchString(r.GetEquipSlot()):
		return t, invalid("equip_slot is not a slot ID")
	}
	t += " item:" + r.GetItemId()
	if r.GetEquipSlot() != "" {
		t += " slot:" + r.GetEquipSlot()
	}
	return t, nil
}

// equipTestItem is the method's handler: the unary flow; the ops target
// names the slot worn, and a structured log line records the equip.
func (s *DebugServer) equipTestItem(ctx context.Context, w http.ResponseWriter, c *callCtx) error {
	call := func(ctx context.Context, by port.GMCaller, req *pb.EquipTestItemRequest) (*pb.EquipTestItemResponse, error) {
		resp, err := s.cfg.Equips.EquipTestItem(ctx, by, req)
		if err != nil {
			return nil, err
		}
		c.target = "character:" + req.GetCharacterId() + " item:" + req.GetItemId() + " slot:" + resp.GetEquipSlot()
		char, _ := strconv.ParseInt(req.GetCharacterId(), 10, 64)
		s.cfg.Log.Info(ctx, "gmapi: test item equipped", log.RequestID(c.reqID), log.RoleID(char),
			slog.String("operator", by.Operator), slog.String("command_request_id", req.GetRequestId()),
			slog.String("item_id", req.GetItemId()), slog.String("equip_slot", resp.GetEquipSlot()),
			slog.Bool("replayed", resp.GetReplayed()), slog.Bool("in_world", resp.GetInWorld()))
		return resp, nil
	}
	return unary(func() *pb.EquipTestItemRequest { return &pb.EquipTestItemRequest{} }, checkEquip, call)(ctx, w, c)
}
