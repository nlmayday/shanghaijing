package account

import (
	"errors"
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Error is a player-facing failure: an account.proto error code, the
// request field it concerns (when field-level) and a developer detail that
// never contains passwords or tokens.
type Error struct {
	Code   pb.ErrorCode
	Field  string
	Detail string
}

func (e *Error) Error() string {
	if e.Field != "" {
		return fmt.Sprintf("account: %s (%s): %s", e.Code, e.Field, e.Detail)
	}
	return fmt.Sprintf("account: %s: %s", e.Code, e.Detail)
}

func failf(code pb.ErrorCode, field, format string, args ...any) *Error {
	return &Error{Code: code, Field: field, Detail: fmt.Sprintf(format, args...)}
}

// CodeOf returns the error code carried by err, or INTERNAL.
func CodeOf(err error) pb.ErrorCode {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return pb.ErrorCode_ERROR_CODE_INTERNAL
}
