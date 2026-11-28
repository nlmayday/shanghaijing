package calc

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/pk"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// Error is a workbench error: an ErrorReply plus its HTTP status
// (gm_calc.proto: 出错时返回 HTTP 4xx/5xx 和 ErrorReply).
type Error struct {
	Code   pb.ErrorCode
	Status int
	Detail string
	Fields []string
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Detail) }

func (e *Error) reply() *pb.ErrorReply {
	return &pb.ErrorReply{Code: e.Code, Detail: strings.ToValidUTF8(e.Detail, "?"), FieldPaths: e.Fields}
}

func invalid(detail string, fields ...string) *Error {
	return &Error{Code: pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, Status: http.StatusBadRequest, Detail: detail, Fields: fields}
}

func notImplemented(detail string) *Error {
	return &Error{Code: pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED, Status: http.StatusNotImplemented, Detail: detail}
}

func internalErr(detail string) *Error {
	return &Error{Code: pb.ErrorCode_ERROR_CODE_INTERNAL, Status: http.StatusInternalServerError, Detail: detail}
}

// unbound turns a binding failure into NOT_IMPLEMENTED naming the missing
// table and the task that enters it.
func unbound(p bind.Package, err error) *Error {
	var mt *bind.MissingTableError
	if errors.As(err, &mt) {
		return notImplemented(fmt.Sprintf("等 %s：%s 缺表 %s", mt.Task, p, mt.Table))
	}
	if errors.Is(err, bind.ErrMissingParam) {
		return notImplemented(fmt.Sprintf("等数据录入：%s %v", p, err))
	}
	if errors.Is(err, bind.ErrNotBound) {
		return notImplemented(fmt.Sprintf("等 P0-D11：%s 的参数绑定尚未接上", p))
	}
	return internalErr(fmt.Sprintf("%s 参数绑定失败：%v", p, err))
}

// fromRules maps a formula-library error: bad input → INVALID_ARGUMENT,
// anything else (bad params, overflow) → INTERNAL.
func fromRules(err error, fields ...string) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	if errors.Is(err, combat.ErrInvalidInput) || errors.Is(err, combat.ErrUnknownStatus) || badInput(err) {
		return invalid(err.Error(), fields...)
	}
	return internalErr(err.Error())
}

// badInput reports the input and unknown-ID errors of the item, production,
// soul and realm formula packages.
func badInput(err error) bool {
	for _, target := range []error{forge.ErrBadInput, forge.ErrUnknown, item.ErrBadInput, item.ErrUnknown,
		soul.ErrBadInput, soul.ErrUnknown, realm.ErrUnknown, pk.ErrInvalidInput} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
