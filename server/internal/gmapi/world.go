package gmapi

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// WorldDebugger is the world side of the GM debug service (gm.proto
// GmDebugService; P1-D07). It is declared here, where it is used, and
// implemented by world.Service, which turns every call into a debug command
// queued on the target's map loop: no call touches world memory directly
// (P1-S04). Each call blocks the HTTP handler until the loop answered.
//
// Errors carry GM_* and WORLD_* codes (port.CodeOf). GetDamagePerSecond is
// not here: gmapi computes it from the combat log it subscribes to, so the
// two always agree (P1-D07).
type WorldDebugger interface {
	SpawnMonster(ctx context.Context, by port.GMCaller, req *pb.SpawnMonsterRequest) (*pb.SpawnMonsterResponse, error)
	PlaceDummy(ctx context.Context, by port.GMCaller, req *pb.PlaceDummyRequest) (*pb.PlaceDummyResponse, error)
	// DespawnEntity removes a GM-spawned monster or dummy with no
	// settlement; any other entity is PERMISSION_DENIED (ISS-411①).
	DespawnEntity(ctx context.Context, by port.GMCaller, req *pb.DespawnEntityRequest) (*pb.DespawnEntityResponse, error)
	SetAttributes(ctx context.Context, by port.GMCaller, req *pb.SetAttributesRequest) (*pb.SetAttributesResponse, error)
	Teleport(ctx context.Context, by port.GMCaller, req *pb.TeleportRequest) (*pb.TeleportResponse, error)
	ClearCooldowns(ctx context.Context, by port.GMCaller, req *pb.ClearCooldownsRequest) (*pb.ClearCooldownsResponse, error)
	SetInvincible(ctx context.Context, by port.GMCaller, req *pb.SetInvincibleRequest) (*pb.SetInvincibleResponse, error)
	UnlockSkills(ctx context.Context, by port.GMCaller, req *pb.UnlockSkillsRequest) (*pb.UnlockSkillsResponse, error)
	SwitchManual(ctx context.Context, by port.GMCaller, req *pb.SwitchManualRequest) (*pb.SwitchManualResponse, error)
	// OpenRange starts a private test-range instance owned by the caller's
	// GM session; CloseRange stops one the same session opened (DEC-2026-110,
	// P1-A19). Everything inside carries the test mark (DEC-2026-106①).
	OpenRange(ctx context.Context, by port.GMCaller, req *pb.OpenRangeRequest) (*pb.OpenRangeResponse, error)
	CloseRange(ctx context.Context, by port.GMCaller, req *pb.CloseRangeRequest) (*pb.CloseRangeResponse, error)
	// SetSpawnTuning changes a spawn pool's alive limit and respawn scale
	// on one map instance, in memory (dev environments, P1-S07).
	SetSpawnTuning(ctx context.Context, by port.GMCaller, req *pb.SetSpawnTuningRequest) (*pb.SetSpawnTuningResponse, error)
	// SubscribeCombatLog streams log entries to sink until ctx ends or sink
	// returns an error. sink runs outside the map loop (the loop exports
	// entries to a buffered channel and drops for slow subscribers, counting
	// the drops).
	SubscribeCombatLog(ctx context.Context, by port.GMCaller, req *pb.SubscribeCombatLogRequest, sink func(*pb.SubscribeCombatLogResponse) error) error
}
