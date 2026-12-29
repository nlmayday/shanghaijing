package relocdb

import (
	"context"
	"errors"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Mover is the teleport's position transaction in the shape domain/transport's
// Mover interface asks for (that package defines the interface and does not
// import the world; this adapter owns the port types). The zero value is
// ready to use.
type Mover struct{}

// MoveIn commits a teleport's map and landing point in the caller's
// transaction (RelocateIn with reason TELEPORT). A refusal comes back as its
// error code with a nil error; any other failure is err.
func (Mover) MoveIn(ctx context.Context, q tx.Querier, now time.Time, character int64, requestID, from, to string,
	xMM, yMM int32) (pb.ErrorCode, error) {
	_, err := RelocateIn(ctx, q, now, port.Relocation{Character: port.CharacterID(character), RequestID: requestID,
		Reason: pb.MapTransferReason_MAP_TRANSFER_REASON_TELEPORT, From: port.MapID(from), To: port.MapID(to),
		PosXMM: xMM, PosYMM: yMM})
	var pe *port.Error
	if errors.As(err, &pe) {
		return pe.Code, nil
	}
	return pb.ErrorCode_ERROR_CODE_UNSPECIFIED, err
}
