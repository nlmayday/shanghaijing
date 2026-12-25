// Package api serves the HTTP interfaces of the player client. The account
// service (account.proto, P1-B02 onwards) is protojson over
// POST /shj.v1.AccountService/<method>; every 4xx/5xx carries an ErrorReply
// body (DEC-2026-115). Request bodies may hold passwords and are never
// logged.
package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

// AccountRoutePrefix is the path prefix of the account service.
const AccountRoutePrefix = "/shj.v1.AccountService/"

// maxBodyBytes bounds a request body; account requests are a few hundred
// bytes (transport limit, not a gameplay value).
const maxBodyBytes = 16 << 10

// AccountBackend is what the HTTP layer needs from the account service.
type AccountBackend interface {
	Register(ctx context.Context, in account.RegisterInput) (int64, error)
	Login(ctx context.Context, in account.LoginInput) (account.LoginResult, error)
	ConfirmTakeover(ctx context.Context, takeoverToken string, confirm bool) (account.IssuedSession, error)
	Logout(ctx context.Context, sessionToken string) error
	Authenticate(ctx context.Context, sessionToken string) (account.Principal, error)
	CreateCharacter(ctx context.Context, p account.Principal, in account.CreateCharacterInput) (account.Character, error)
	InitialRealmNode() int
	ListCharacters(ctx context.Context, p account.Principal) (account.Roster, error)
	SelectCharacter(ctx context.Context, p account.Principal, characterID int64) (account.IssuedTicket, error)
}

// AccountServer routes the account service methods.
type AccountServer struct {
	backend AccountBackend
	log     log.Logger
	ip      ClientIPFunc
	methods map[string]func(*http.Request, []byte) (proto.Message, error)
	// lifecycle serves the P2-B16 deletion routes (nil: not routed).
	lifecycle LifecycleBackend
	// portal serves the P2-B18 pre-login reads (nil: not routed; WithPortal).
	portal PortalBackend
}

// NewAccountServer wires the routes.
func NewAccountServer(backend AccountBackend, logger log.Logger, ip ClientIPFunc) *AccountServer {
	if ip == nil {
		ip = RemoteAddrIP
	}
	s := &AccountServer{backend: backend, log: logger, ip: ip}
	s.methods = map[string]func(*http.Request, []byte) (proto.Message, error){
		"Register":        s.register,
		"Login":           s.login,
		"ConfirmTakeover": s.confirmTakeover,
		"Logout":          s.logout,
		"CreateCharacter": s.createCharacter,
		"ListCharacters":  s.listCharacters,
		"SelectCharacter": s.selectCharacter,
	}
	s.addLifecycleRoutes()
	return s
}

var unmarshal = protojson.UnmarshalOptions{DiscardUnknown: false}

// ServeHTTP implements http.Handler.
func (s *AccountServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	method := strings.TrimPrefix(r.URL.Path, AccountRoutePrefix)
	h, ok := s.methods[method]
	switch {
	case !strings.HasPrefix(r.URL.Path, AccountRoutePrefix) || !ok:
		s.writeError(w, r, method, http.StatusNotFound, &pb.ErrorReply{Code: pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED, Detail: "unknown method"})
		return
	case r.Method != http.MethodPost:
		s.writeError(w, r, method, http.StatusMethodNotAllowed, &pb.ErrorReply{Code: pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, Detail: "use POST"})
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		s.writeError(w, r, method, http.StatusRequestEntityTooLarge, &pb.ErrorReply{Code: pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, Detail: "body too large or unreadable"})
		return
	}
	resp, err := h(r, body)
	if err != nil {
		status, reply := s.toReply(r.Context(), method, err)
		s.writeError(w, r, method, status, reply)
		return
	}
	out, err := protojson.Marshal(resp)
	if err != nil {
		s.writeError(w, r, method, http.StatusInternalServerError, &pb.ErrorReply{Code: pb.ErrorCode_ERROR_CODE_INTERNAL, Detail: "encode response"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
}

func decode(body []byte, m proto.Message) error {
	if len(body) == 0 {
		body = []byte("{}")
	}
	if err := unmarshal.Unmarshal(body, m); err != nil {
		// The decoder's message may quote the input; do not pass it on.
		return &account.Error{Code: pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, Detail: "request is not valid protojson"}
	}
	return nil
}

func (s *AccountServer) register(r *http.Request, body []byte) (proto.Message, error) {
	var req pb.RegisterRequest
	if err := decode(body, &req); err != nil {
		return nil, err
	}
	id, err := s.backend.Register(r.Context(), account.RegisterInput{
		RequestID: req.GetRequestId(), AccountName: req.GetAccountName(), Password: req.GetPassword(),
		DeviceID: req.GetDeviceId(), ClientBuild: req.GetClientBuild(), RemoteIP: s.ip(r),
		AgreementVersion: req.GetAgreementVersion(),
	})
	if err != nil {
		return nil, err
	}
	return &pb.RegisterResponse{AccountId: strconv.FormatInt(id, 10)}, nil
}

// statusOf maps an error code to its HTTP status.
func statusOf(code pb.ErrorCode) int {
	switch code {
	case pb.ErrorCode_ERROR_CODE_ACCOUNT_NAME_TAKEN, pb.ErrorCode_ERROR_CODE_CHARACTER_NAME_TAKEN,
		pb.ErrorCode_ERROR_CODE_CHARACTER_ONLINE, pb.ErrorCode_ERROR_CODE_CHARACTER_LEASE_HELD,
		pb.ErrorCode_ERROR_CODE_REQUEST_ID_REUSED,
		// P2-B16: the character's state or the account's quota is in the way.
		pb.ErrorCode_ERROR_CODE_CHARACTER_PENDING_DELETE, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_PENDING_DELETE,
		pb.ErrorCode_ERROR_CODE_CHARACTER_DELETE_QUOTA, pb.ErrorCode_ERROR_CODE_CHARACTER_DELETE_BLOCKED,
		pb.ErrorCode_ERROR_CODE_CHARACTER_RESTORE_NO_SLOT, pb.ErrorCode_ERROR_CODE_CHARACTER_RESTORE_EXPIRED:
		return http.StatusConflict
	case pb.ErrorCode_ERROR_CODE_AUTH_INVALID_CREDENTIALS, pb.ErrorCode_ERROR_CODE_AUTH_SESSION_INVALID,
		pb.ErrorCode_ERROR_CODE_AUTH_SESSION_REVOKED, pb.ErrorCode_ERROR_CODE_AUTH_TAKEOVER_EXPIRED,
		pb.ErrorCode_ERROR_CODE_AUTH_REVERIFY_REQUIRED:
		return http.StatusUnauthorized
	case pb.ErrorCode_ERROR_CODE_AUTH_ACCOUNT_LOCKED, pb.ErrorCode_ERROR_CODE_AUTH_DEVICE_RATE_LIMITED,
		pb.ErrorCode_ERROR_CODE_AUTH_IP_RATE_LIMITED, pb.ErrorCode_ERROR_CODE_AUTH_REGISTER_IP_RATE_LIMITED,
		pb.ErrorCode_ERROR_CODE_RATE_LIMITED:
		return http.StatusTooManyRequests
	case pb.ErrorCode_ERROR_CODE_AUTH_ACCOUNT_FROZEN, pb.ErrorCode_ERROR_CODE_AUTH_REAL_NAME_REQUIRED,
		pb.ErrorCode_ERROR_CODE_AUTH_REAL_NAME_FAILED, pb.ErrorCode_ERROR_CODE_AUTH_REAL_NAME_REVIEW,
		pb.ErrorCode_ERROR_CODE_AUTH_MINOR_TIME_RESTRICTED, pb.ErrorCode_ERROR_CODE_CHARACTER_CLASS_NOT_OPEN:
		return http.StatusForbidden
	case pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND:
		return http.StatusNotFound
	case pb.ErrorCode_ERROR_CODE_UNAVAILABLE, pb.ErrorCode_ERROR_CODE_MAINTENANCE, pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE:
		return http.StatusServiceUnavailable
	case pb.ErrorCode_ERROR_CODE_INTERNAL:
		return http.StatusInternalServerError
	}
	return http.StatusBadRequest
}

func (s *AccountServer) toReply(ctx context.Context, method string, err error) (int, *pb.ErrorReply) {
	var e *account.Error
	if errors.As(err, &e) {
		reply := &pb.ErrorReply{Code: e.Code, Detail: e.Detail}
		if e.Field != "" {
			reply.FieldPaths = []string{e.Field}
		}
		return statusOf(e.Code), reply
	}
	s.log.Error(ctx, "account api internal error", slog.String("rpc", method), slog.String("error", err.Error()))
	return http.StatusInternalServerError, &pb.ErrorReply{Code: pb.ErrorCode_ERROR_CODE_INTERNAL, Detail: "internal error"}
}

func (s *AccountServer) writeError(w http.ResponseWriter, r *http.Request, method string, status int, reply *pb.ErrorReply) {
	out, err := protojson.Marshal(reply)
	if err != nil {
		out = []byte(fmt.Sprintf(`{"code":%q}`, pb.ErrorCode_ERROR_CODE_INTERNAL.String()))
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(out)
	s.log.Info(r.Context(), "account api error", slog.String("rpc", method), slog.Int("status", status), slog.String("code", reply.GetCode().String()))
}
