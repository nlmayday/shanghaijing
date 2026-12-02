package instance

import (
	"errors"
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Primitive errors. Any error leaves the caller's transaction to roll back:
// a primitive never commits and never repairs a half-done change.
var (
	ErrNotFound        = errors.New("instance: not found")
	ErrTerminal        = errors.New("instance: terminal instance cannot change")
	ErrUnknownLocation = errors.New("instance: unknown location value")
	ErrEdgeNotAllowed  = errors.New("instance: location change not registered")
	ErrRootEvent       = errors.New("instance: missing or invalid generating root event")
	ErrStackMismatch   = errors.New("instance: stacks differ in template, binding, source class or expiry")
	ErrSplitAmount     = errors.New("instance: split amount outside 1 .. amount-1")
	ErrStackLimit      = errors.New("instance: stack limit exceeded")
	ErrSlotInvalid     = errors.New("instance: target slot missing, occupied or outside capacity")
	ErrBadInput        = errors.New("instance: bad input")
)

// VersionError is a stale expected version: the command is refused and the
// current summary goes back to the client (§2 optimistic versions, §17).
type VersionError struct {
	Expected int64
	Current  Item
}

func (e *VersionError) Error() string {
	return fmt.Sprintf("instance: item %d version %d, expected %d", e.Current.ID, e.Current.Version, e.Expected)
}

var errorCodes = []struct {
	err  error
	code pb.ErrorCode
}{
	{ErrNotFound, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND},
	{ErrTerminal, pb.ErrorCode_ERROR_CODE_ASSET_TERMINAL},
	{ErrUnknownLocation, pb.ErrorCode_ERROR_CODE_ASSET_INVARIANT_FROZEN},
	{ErrEdgeNotAllowed, pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID},
	{ErrStackMismatch, pb.ErrorCode_ERROR_CODE_BAG_STACK_MISMATCH},
	{ErrSplitAmount, pb.ErrorCode_ERROR_CODE_BAG_SPLIT_AMOUNT_INVALID},
	{ErrStackLimit, pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID},
	{ErrSlotInvalid, pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID},
}

// Code maps a primitive error to the player-facing error code; anything
// else (root event, bad input, database failures) is INTERNAL.
func Code(err error) pb.ErrorCode {
	var ve *VersionError
	if errors.As(err, &ve) {
		return pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION
	}
	for _, m := range errorCodes {
		if errors.Is(err, m.err) {
			return m.code
		}
	}
	return pb.ErrorCode_ERROR_CODE_INTERNAL
}
