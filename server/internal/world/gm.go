package world

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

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
