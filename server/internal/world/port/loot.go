package port

import (
	"context"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// KillSettler is the B line's kill settlement transaction as the world uses
// it (P2-S04 击杀结算提交, P2-S05; server/internal/world/loot/CONTRACT.md).
// Declared here, implemented by the B line (P2-B06), wired in
// cmd/shj-gameserver. The world calls it outside every map loop and may
// block until the transaction ends or ctx does; the result goes back to the
// loop as a command, and only then does the loop spawn the ground drops and
// announce spirit stone and cultivation.
//
// Idempotency key: plan.DeathEvent (kill_settlements primary key). A resend
// of the same death returns the stored result with Replayed set, whatever
// the resent plan holds (PlanMismatch flags a different PlanHash; the first
// plan stays). The whole plan commits in one transaction or nothing does:
// a refusal (invalid plan, template or grade not allowed by the config
// snapshot) is an *Error and writes nothing, and the loop moves the planned
// drops to CANCELLED. Any other error leaves the outcome unknown: the world
// resends the same plan (same death event ID) until it gets a result.
type KillSettler interface {
	SettleKill(ctx context.Context, plan lootplan.Plan) (lootplan.SettleResult, error)
}

// GroundLoot is the B line's ground drop transactions as the world uses
// them (05_technology/02 §5; P2-A13, P2-B06). Declared here, implemented by
// the B line, wired in cmd/shj-gameserver; called outside every map loop.
type GroundLoot interface {
	// Pickup commits one drop of a PickupRequest frame (each drop its own
	// transaction, DEC-2026-160②), after the loop's world precheck. The B
	// line serialises it with the character's other asset commands.
	// Idempotency: (character, request ID, drop ID); a resend returns the
	// stored result. The result is an AssetCommandResult with operation
	// PICKUP and exactly one pickups entry (the world merges the drops of
	// one request into one result). UNKNOWN, a nil result or an error
	// that is not an *Error leave the outcome unknown.
	Pickup(ctx context.Context, req lootplan.PickupRequest) (*pb.AssetCommandResult, error)
	// Expire destroys a drop whose ground expiry the loop's timer reached.
	// Idempotency: the drop ID. Expire and Pickup race on the same row
	// and only one wins: the result says which (EXPIRED or PICKED).
	Expire(ctx context.Context, req lootplan.ExpireRequest) (lootplan.ExpireResult, error)
	// LiveDrops lists the PROTECTED and PUBLIC drops of a map instance for
	// a (re)starting loop; drops whose expiry has passed are included and
	// the loop expires them through Expire.
	LiveDrops(ctx context.Context, instance MapInstanceID) ([]lootplan.GroundDropRecord, error)
}
