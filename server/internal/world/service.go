// Package world is the world runtime's entry point (A line). Service owns
// the map loops; P1-S04 fixes its contract and gives an empty
// implementation that P1-A01, P1-A16 and P1-A19 replace.
//
// Service implements, without importing their packages (AGENTS.md §5):
//
//   - gateway.CommandRouter and gateway.WorldSessions (P1-B08–B11);
//   - gmapi.WorldDebugger (P1-D07), every call queued on a map loop.
//
// It uses port.Downlink (gateway), port.StateStore (persist) and
// telemetry.Emitter (telemetry). The compile-time checks that Service
// satisfies the gateway and gmapi interfaces live in those packages' tests,
// since world may not import them.
package world

import (
	"context"
	"errors"
	"fmt"
	"sync"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// Deps are Service's collaborators, wired by cmd/shj-gameserver (P1-D11).
type Deps struct {
	Clock     clock.Clock
	Downlink  port.Downlink
	Store     port.StateStore
	Telemetry telemetry.Emitter
	// Behaviors holds the content modules (P1-S06); the world reaches
	// content only through it.
	Behaviors *api.Registry
}

// Service is the world runtime facade.
type Service struct {
	deps Deps
	// routes maps a character to the loop of the map it is in. Join and
	// Leave (P1-A16) bind and unbind; Deliver only reads.
	routes sync.Map // port.CharacterID -> *zone.Zone
}

// NewService returns a Service using deps.
func NewService(deps Deps) *Service { return &Service{deps: deps} }

func stub(method string) error {
	return fmt.Errorf("world.Service.%s: %w (P1-S04 stub)", method, errors.ErrUnsupported)
}

// Deliver queues cmd on the character's map loop (gateway.CommandRouter).
// It never blocks: a full queue is WORLD_BUSY, a character in no map
// WORLD_NOT_IN_MAP.
func (s *Service) Deliver(cmd port.Command) error {
	v, ok := s.routes.Load(cmd.Character)
	if !ok {
		return port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, "character %d is in no map", cmd.Character)
	}
	return v.(*zone.Zone).Post(cmd)
}

// bindCharacter routes c's commands to z (called by Join, P1-A16).
func (s *Service) bindCharacter(c port.CharacterID, z *zone.Zone) { s.routes.Store(c, z) }

// unbindCharacter stops routing c to z; a later binding to another loop is
// left alone (called by Leave, P1-A16).
func (s *Service) unbindCharacter(c port.CharacterID, z *zone.Zone) {
	s.routes.CompareAndDelete(c, z)
}

// Join adds a character to its map (gateway.WorldSessions).
func (*Service) Join(context.Context, port.JoinRequest) (port.JoinResult, error) {
	return port.JoinResult{}, stub("Join")
}

// Leave removes a character bound to conn (gateway.WorldSessions).
func (*Service) Leave(context.Context, port.CharacterID, port.ConnID, port.LeaveReason) (port.LeaveResult, error) {
	return port.LeaveResult{}, stub("Leave")
}

// ForceLeave removes a character regardless of its connection
// (gateway.WorldSessions).
func (*Service) ForceLeave(context.Context, port.CharacterID, port.LeaveReason) (port.LeaveResult, error) {
	return port.LeaveResult{}, stub("ForceLeave")
}

// SpawnMonster implements gmapi.WorldDebugger.
func (*Service) SpawnMonster(context.Context, port.GMCaller, *pb.SpawnMonsterRequest) (*pb.SpawnMonsterResponse, error) {
	return nil, stub("SpawnMonster")
}

// PlaceDummy implements gmapi.WorldDebugger.
func (*Service) PlaceDummy(context.Context, port.GMCaller, *pb.PlaceDummyRequest) (*pb.PlaceDummyResponse, error) {
	return nil, stub("PlaceDummy")
}

// SetAttributes implements gmapi.WorldDebugger.
func (*Service) SetAttributes(context.Context, port.GMCaller, *pb.SetAttributesRequest) (*pb.SetAttributesResponse, error) {
	return nil, stub("SetAttributes")
}

// Teleport implements gmapi.WorldDebugger.
func (*Service) Teleport(context.Context, port.GMCaller, *pb.TeleportRequest) (*pb.TeleportResponse, error) {
	return nil, stub("Teleport")
}

// ClearCooldowns implements gmapi.WorldDebugger.
func (*Service) ClearCooldowns(context.Context, port.GMCaller, *pb.ClearCooldownsRequest) (*pb.ClearCooldownsResponse, error) {
	return nil, stub("ClearCooldowns")
}

// SetInvincible implements gmapi.WorldDebugger.
func (*Service) SetInvincible(context.Context, port.GMCaller, *pb.SetInvincibleRequest) (*pb.SetInvincibleResponse, error) {
	return nil, stub("SetInvincible")
}

// UnlockSkills implements gmapi.WorldDebugger.
func (*Service) UnlockSkills(context.Context, port.GMCaller, *pb.UnlockSkillsRequest) (*pb.UnlockSkillsResponse, error) {
	return nil, stub("UnlockSkills")
}

// SwitchManual implements gmapi.WorldDebugger.
func (*Service) SwitchManual(context.Context, port.GMCaller, *pb.SwitchManualRequest) (*pb.SwitchManualResponse, error) {
	return nil, stub("SwitchManual")
}

// OpenRange implements gmapi.WorldDebugger.
func (*Service) OpenRange(context.Context, port.GMCaller, *pb.OpenRangeRequest) (*pb.OpenRangeResponse, error) {
	return nil, stub("OpenRange")
}

// CloseRange implements gmapi.WorldDebugger.
func (*Service) CloseRange(context.Context, port.GMCaller, *pb.CloseRangeRequest) (*pb.CloseRangeResponse, error) {
	return nil, stub("CloseRange")
}

// SubscribeCombatLog implements gmapi.WorldDebugger.
func (*Service) SubscribeCombatLog(context.Context, port.GMCaller, *pb.SubscribeCombatLogRequest, func(*pb.SubscribeCombatLogResponse) error) error {
	return stub("SubscribeCombatLog")
}
