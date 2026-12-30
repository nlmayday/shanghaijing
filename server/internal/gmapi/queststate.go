package gmapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"unicode/utf8"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-D09 methods of the GM range: loot sampling (lootsample.go), the quest
// state set and the read-only character inspection.

// Method names of P2-D09.
const (
	SampleLootMethod       = "SampleLoot"
	QuestStateMethod       = "SetTestQuestState"
	InspectCharacterMethod = "InspectCharacter"
)

// QuestStateSetter runs a GM quest state set through the asset kernel's
// formal command (domain/quest GM_SET_QUEST_STATE): only the state
// machine's edges, test accounts only. Declared here, at the user, and
// implemented by the game server assembly. Errors carry a port error code.
type QuestStateSetter interface {
	SetTestQuestState(ctx context.Context, by port.GMCaller, req *pb.SetTestQuestStateRequest) (*pb.SetTestQuestStateResponse, error)
}

// CharacterInspector reads a character's bag and containers, wallets,
// realm node and cultivation and quests (read-only; for end-to-end checks).
// Implemented by the game server assembly over the persistence readers.
type CharacterInspector interface {
	InspectCharacter(ctx context.Context, req *pb.InspectCharacterRequest) (*pb.InspectCharacterResponse, error)
}

func (s *DebugServer) d09Routes(routes map[string]handler) {
	if s.cfg.Loot != nil {
		routes[SampleLootMethod] = unary(func() *pb.SampleLootRequest { return &pb.SampleLootRequest{} },
			checkSampleLoot, func(_ context.Context, _ port.GMCaller, r *pb.SampleLootRequest) (*pb.SampleLootResponse, error) {
				return s.cfg.Loot.Sample(r)
			})
	}
	if s.cfg.Quests != nil {
		routes[QuestStateMethod] = s.setTestQuestState
	}
	if s.cfg.Equips != nil {
		routes[EquipTestItemMethod] = s.equipTestItem
	}
	if s.cfg.Inspector != nil {
		routes[InspectCharacterMethod] = unary(func() *pb.InspectCharacterRequest { return &pb.InspectCharacterRequest{} },
			checkInspect, func(ctx context.Context, _ port.GMCaller, r *pb.InspectCharacterRequest) (*pb.InspectCharacterResponse, error) {
				return s.cfg.Inspector.InspectCharacter(ctx, r)
			})
	}
}

// characterText checks a character ID and returns its ops text.
func characterText(id string) (string, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 {
		return "-", invalid("character_id is required")
	}
	return "character:" + id, nil
}

// maxInspectName bounds a looked-up name (bytes; names are far shorter).
const maxInspectName = 64

// checkInspect takes character_id or name, exactly one.
func checkInspect(r *pb.InspectCharacterRequest) (string, error) {
	name := r.GetName()
	switch {
	case name != "" && r.GetCharacterId() != "":
		return "-", invalid("give character_id or name, not both")
	case name == "":
		return characterText(r.GetCharacterId())
	case len(name) > maxInspectName || !utf8.ValidString(name):
		return "-", invalid("name is at most %d bytes of UTF-8", maxInspectName)
	}
	return "name:" + name, nil
}

// checkQuestState checks the request's shape; the state machine, the test
// account and idempotency are the asset command's.
func checkQuestState(r *pb.SetTestQuestStateRequest) (string, error) {
	t, err := characterText(r.GetCharacterId())
	if err != nil {
		return t, err
	}
	switch {
	case r.GetRequestId() == "" || len(r.GetRequestId()) > maxGrantRequestID:
		return t, invalid("request_id is required, at most %d characters", maxGrantRequestID)
	case !idText(r.GetQuestId()) || !idText(r.GetState()):
		return t, invalid("quest_id and state are required")
	}
	return t + " quest:" + r.GetQuestId(), nil
}

// setTestQuestState is the method's handler: the unary flow; the call's ops
// target names the edge taken, and a structured log line records it.
func (s *DebugServer) setTestQuestState(ctx context.Context, w http.ResponseWriter, c *callCtx) error {
	call := func(ctx context.Context, by port.GMCaller, req *pb.SetTestQuestStateRequest) (*pb.SetTestQuestStateResponse, error) {
		resp, err := s.cfg.Quests.SetTestQuestState(ctx, by, req)
		if err != nil {
			return nil, err
		}
		c.target = fmt.Sprintf("character:%s quest:%s %s->%s", req.GetCharacterId(), req.GetQuestId(),
			resp.GetFromState(), resp.GetToState())
		char, _ := strconv.ParseInt(req.GetCharacterId(), 10, 64)
		s.cfg.Log.Info(ctx, "gmapi: test quest state set", log.RequestID(c.reqID), log.RoleID(char),
			slog.String("operator", by.Operator), slog.String("command_request_id", req.GetRequestId()),
			slog.String("quest_id", req.GetQuestId()), slog.String("state_from", resp.GetFromState()),
			slog.String("state_to", resp.GetToState()))
		return resp, nil
	}
	return unary(func() *pb.SetTestQuestStateRequest { return &pb.SetTestQuestStateRequest{} }, checkQuestState, call)(ctx, w, c)
}
