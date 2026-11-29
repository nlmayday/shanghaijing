// Package gateway is the WebSocket entry (B line, P1-B07–B11). P1-S04 fixes
// its contract with the world runtime:
//
//   - CommandRouter and WorldSessions are declared here, where they are
//     used, and implemented by world.Service.
//   - Conns implements the world's port.Downlink.
//
// Nobody imports gateway except cmd (AGENTS.md §5; shj-check imports).
package gateway

import (
	"context"
	"errors"
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// CommandRouter delivers one authenticated upstream command to the map loop
// the character is in (05_technology/02 §1.1 "命令投递"; P1-B08). Deliver
// never blocks on the loop: a full queue is rejected with WORLD_BUSY, a
// character in no map with WORLD_NOT_IN_MAP (read the code with
// port.CodeOf). A nil error means the command was queued, not processed.
type CommandRouter interface {
	Deliver(cmd port.Command) error
}

// WorldSessions is the enter / leave orchestration the gateway drives
// (P1-B09–B11 call into P1-A16). All three block the calling connection
// goroutine, never a map loop.
type WorldSessions interface {
	// Join loads the character's world state, adds the entity to its map and
	// returns the initial snapshot. Errors carry WORLD_MAP_UNAVAILABLE,
	// WORLD_ALREADY_ENTERED or UNAVAILABLE (database down: never enter with
	// empty data).
	Join(ctx context.Context, req port.JoinRequest) (port.JoinResult, error)
	// Leave takes a final snapshot, saves it and removes the entity, only if
	// conn is still the connection bound to the character (a late leave from
	// a replaced connection is a no-op with WORLD_NOT_IN_MAP).
	Leave(ctx context.Context, c port.CharacterID, conn port.ConnID, reason port.LeaveReason) (port.LeaveResult, error)
	// ForceLeave does the same regardless of the bound connection; takeover
	// waits for it before the new session joins (P1-B10).
	ForceLeave(ctx context.Context, c port.CharacterID, reason port.LeaveReason) (port.LeaveResult, error)
}

// Conns is the connection table. It implements port.Downlink; P1-B07
// replaces this empty implementation.
type Conns struct{}

var _ port.Downlink = (*Conns)(nil)

// Send implements port.Downlink.
func (*Conns) Send(conn port.ConnID, _ port.Outbound) error {
	return fmt.Errorf("gateway: send to %s: %w (P1-S04 stub)", conn, errors.ErrUnsupported)
}

// Disconnect implements port.Downlink.
func (*Conns) Disconnect(port.ConnID, pb.ErrorCode, string) {}
