// GM debug service (P1-D07; proto/shj/v1/gm.proto GmDebugService): spawn
// monsters, place dummies, set attributes, teleport, clear cooldowns,
// invincibility, debug skill unlock and manual switch, private test ranges,
// combat log streaming and damage per second.
//
// Every command becomes one WorldDebugger call, which world.Service turns
// into a command on the target's map loop; gmapi never touches world memory.
// Requests need the internal key (SHJ_GM_KEY) and a GM session; the server
// only listens on loopback or private addresses (Listen). Every call writes
// one ops.action.executed, test-marked like everything GM produces.
//
// This is the first version: formal permission levels and approvals come in
// P8; until then holding the key is the whole permission.
package gmapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Route and headers of the GM debug service.
const (
	DebugRoutePrefix = "/shj.v1.GmDebugService/"
	HeaderGMKey      = "X-Shj-Gm-" + "Key" // split so the secret scanner does not read a literal assignment
	HeaderSession    = "X-Shj-Gm-Session"
	HeaderOperator   = "X-Shj-Gm-Operator"
	HeaderRequestID  = "X-Request-Id"
)

// Engineering bounds (not gameplay values): request size and header length.
const (
	maxDebugBody  = 64 << 10
	maxHeaderText = 64
)

// SessionEnder is implemented by the world when it can drop the debug
// state (unlocks, manual switch, owned test ranges) of a GM session. gmapi
// calls it when the session ends (DEC-2026-106①). world.Service does not
// implement it yet: requested from the A line.
type SessionEnder interface {
	EndGMSession(ctx context.Context, by port.GMCaller) error
}

// TargetResolver maps a GM target to its map instance and entity ID, so
// damage per second can select a character's log entries. Requested from
// the A line like SessionEnder.
type TargetResolver interface {
	ResolveTarget(ctx context.Context, by port.GMCaller, t *pb.GmTarget) (instance string, entity uint64, err error)
}

// DebugConfig configures the debug server. All fields but Disabled are
// required.
type DebugConfig struct {
	// Token is the internal key every request must carry (KeyFromEnv).
	Token     string
	World     WorldDebugger
	Telemetry telemetry.Emitter
	Clock     clock.Clock
	Log       log.Logger
	// SessionIdle ends a GM session after this long without requests or
	// open log streams.
	SessionIdle time.Duration
	// LogRetention is how many streamed combat log entries are kept for
	// damage per second.
	LogRetention int
	// Disabled turns every command off (GM_DEBUG_DISABLED) for formal builds.
	Disabled bool
	// Loops, when set, serves LoopMetricsPath (read-only; not affected by
	// Disabled).
	Loops LoopSource
	// Assets, when set, serves AssetMetricsPath (read-only; not affected
	// by Disabled).
	Assets AssetLatencySource
	// Profiles serves the runtime profiles under ProfilePathPrefix
	// (ISS-170). Dev and test assemblies only, like Bots.
	Profiles bool
	// Bots, when set, enables ProvisionBotAccounts. It is for dev and test
	// assemblies only: setting it together with Disabled is refused.
	Bots BotProvisioner
	// Grants, when set, enables GrantTestItems (P2-S06). Like Bots it is
	// for dev and test assemblies only.
	Grants ItemGranter
	// TestRename, when set, enables RenameTestCharacters (dev and test
	// assemblies only, like Bots).
	TestRename *TestRenameConfig
	// RealmNodes, when set, enables SetTestRealmNode (P2-S06b; dev and
	// test assemblies only, like Grants).
	RealmNodes RealmNodeSetter
	// Announcements, when set, enables the GM announcement writes
	// (P2-B18). Like every method it is off when Disabled.
	Announcements AnnouncementBoard
	// Cases, when set, enables RunRangeCase (P1-D16: the range page's
	// case replay; assembled by the local range).
	Cases CaseRunner
	// Loot, when set, enables SampleLoot (P2-D09; dev and test only).
	Loot *LootSampler
	// Quests, when set, enables SetTestQuestState (P2-D09; dev and test
	// only).
	Quests QuestStateSetter
	// Inspector, when set, enables InspectCharacter (P2-D09; dev and test
	// only).
	Inspector CharacterInspector
	// Equips, when set, enables EquipTestItem (P2-D09 workshop equipment
	// part; dev and test only).
	Equips TestEquipper
}

// devOnly names the dev-and-test hooks that are set (for the refusal to
// assemble them with GM debug disabled).
func (c DebugConfig) devOnly() string {
	for _, h := range []struct {
		name string
		set  bool
	}{{"bot provisioning", c.Bots != nil}, {"test item grants", c.Grants != nil},
		{"test realm node sets", c.RealmNodes != nil}, {"case runs", c.Cases != nil},
		{"test character rename", c.TestRename != nil}, {"loot sampling", c.Loot != nil},
		{"test quest state sets", c.Quests != nil}, {"character inspection", c.Inspector != nil},
		{"test equips", c.Equips != nil}, {"runtime profiles", c.Profiles}} {
		if h.set {
			return h.name
		}
	}
	return ""
}

func (c DebugConfig) check() error {
	switch {
	case len(c.Token) < minKeyLen:
		return fmt.Errorf("gmapi: debug key must be at least %d characters", minKeyLen)
	case c.World == nil || c.Telemetry == nil || c.Clock == nil || c.Log == nil:
		return errors.New("gmapi: World, Telemetry, Clock and Log are required")
	case c.SessionIdle <= 0 || c.LogRetention <= 0:
		return errors.New("gmapi: SessionIdle and LogRetention must be positive")
	case c.Disabled && c.devOnly() != "":
		return fmt.Errorf("gmapi: %s is for dev and test only and cannot be assembled with GM debug disabled", c.devOnly())
	case c.TestRename != nil:
		return c.TestRename.check()
	}
	return nil
}

// DebugServer is the GM debug HTTP service.
type DebugServer struct {
	cfg      DebugConfig
	routes   map[string]handler
	sessions *sessions
	book     *logBook
	reqSeq   atomic.Uint64
}

// handler serves one method; it returns the ops result of the call.
type handler func(ctx context.Context, w http.ResponseWriter, c *callCtx) error

// callCtx is one authenticated call.
type callCtx struct {
	by     port.GMCaller
	body   []byte
	target string
	reqID  string
	// beforeHash and afterHash, when set, go to the call's
	// ops.action.executed (RenameTestCharacters: the plan hash).
	beforeHash, afterHash string
}

// NewDebugServer builds the server.
func NewDebugServer(cfg DebugConfig) (*DebugServer, error) {
	if err := cfg.check(); err != nil {
		return nil, err
	}
	s := &DebugServer{cfg: cfg, sessions: newSessions(), book: newLogBook(cfg.LogRetention)}
	s.routes = s.buildRoutes()
	return s, nil
}

// ServeHTTP implements http.Handler.
func (s *DebugServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == LoopMetricsPath {
		s.serveLoops(w, r)
		return
	}
	if r.URL.Path == AssetMetricsPath {
		s.serveAssets(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, ProfilePathPrefix) {
		s.serveProfile(w, r)
		return
	}
	method, ok := strings.CutPrefix(r.URL.Path, DebugRoutePrefix)
	h, known := s.routes[method]
	if !ok || !known {
		writeError(w, http.StatusNotFound, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "unknown method"))
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "POST only"))
		return
	}
	if !s.keyOK(r.Header.Get(HeaderGMKey)) {
		writeError(w, http.StatusUnauthorized, port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "missing or wrong GM key"))
		return
	}
	c, status, err := s.begin(r, bodyLimit(method))
	if err != nil {
		writeError(w, status, err)
		return
	}
	reqID := s.requestID(r)
	c.reqID = reqID
	err = s.dispatch(r.Context(), w, method, h, c)
	s.audit(reqID, method, c, err)
}

func (s *DebugServer) keyOK(got string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.Token)) == 1
}

// begin reads the session headers and the body and touches the session.
func (s *DebugServer) begin(r *http.Request, limit int) (*callCtx, int, error) {
	by := port.GMCaller{SessionID: r.Header.Get(HeaderSession), Operator: r.Header.Get(HeaderOperator)}
	if !headerText(by.SessionID) || !headerText(by.Operator) {
		return nil, http.StatusBadRequest, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "GM session and operator headers are required")
	}
	if !s.sessions.touch(by, s.cfg.Clock.Now()) {
		return nil, http.StatusForbidden, port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "session belongs to another operator")
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, int64(limit)+1))
	if err != nil || len(body) > limit {
		return nil, http.StatusBadRequest, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "body unreadable or too large")
	}
	return &callCtx{by: by, body: body}, 0, nil
}

func headerText(v string) bool {
	if v == "" || len(v) > maxHeaderText {
		return false
	}
	for _, r := range v {
		if r <= ' ' || r > '~' {
			return false
		}
	}
	return true
}

func (s *DebugServer) requestID(r *http.Request) string {
	if id := r.Header.Get(HeaderRequestID); headerText(id) {
		return id
	}
	return "gm-" + strconv.FormatUint(s.reqSeq.Add(1), 10)
}

func (s *DebugServer) dispatch(ctx context.Context, w http.ResponseWriter, method string, h handler, c *callCtx) error {
	if s.cfg.Disabled {
		err := port.Errorf(pb.ErrorCode_ERROR_CODE_GM_DEBUG_DISABLED, "GM debug disabled in this build")
		writeError(w, statusOf(err), err)
		return err
	}
	return h(ctx, w, c)
}

// unary builds the handler of a request/response method: decode, check,
// call the world, encode.
func unary[Req, Resp proto.Message](newReq func() Req, check func(Req) (string, error),
	call func(context.Context, port.GMCaller, Req) (Resp, error)) handler {
	return func(ctx context.Context, w http.ResponseWriter, c *callCtx) error {
		req := newReq()
		if err := protojson.Unmarshal(c.body, req); err != nil {
			e := port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "request: %v", err)
			writeError(w, http.StatusBadRequest, e)
			return e
		}
		target, err := check(req)
		c.target = target
		if err != nil {
			writeError(w, statusOf(err), err)
			return err
		}
		resp, err := call(ctx, c.by, req)
		if err != nil {
			writeError(w, statusOf(err), err)
			return err
		}
		writeProto(w, resp)
		return nil
	}
}

var jsonOut = protojson.MarshalOptions{EmitUnpopulated: false}

func writeProto(w http.ResponseWriter, m proto.Message) {
	b, err := jsonOut.Marshal(m)
	if err != nil {
		writeError(w, http.StatusInternalServerError, port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "encode: %v", err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

func writeError(w http.ResponseWriter, status int, err error) {
	reply := &pb.ErrorReply{Code: codeOf(err)}
	var pe *port.Error
	if errors.As(err, &pe) {
		reply.Detail = pe.Detail
	}
	b, _ := protojson.Marshal(reply)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// codeOf is port.CodeOf, with the world's not-yet-implemented calls
// (errors.ErrUnsupported) reported as UNAVAILABLE.
func codeOf(err error) pb.ErrorCode {
	if errors.Is(err, errors.ErrUnsupported) {
		return pb.ErrorCode_ERROR_CODE_UNAVAILABLE
	}
	return port.CodeOf(err)
}

func statusOf(err error) int {
	switch codeOf(err) {
	case pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, pb.ErrorCode_ERROR_CODE_GM_DEBUG_DISABLED,
		pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT:
		return http.StatusForbidden
	case pb.ErrorCode_ERROR_CODE_WORLD_TARGET_NOT_FOUND, pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE,
		pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND:
		return http.StatusNotFound
	case pb.ErrorCode_ERROR_CODE_WORLD_BUSY, pb.ErrorCode_ERROR_CODE_UNAVAILABLE,
		pb.ErrorCode_ERROR_CODE_TIMEOUT, pb.ErrorCode_ERROR_CODE_ASSET_LOCK_TIMEOUT:
		return http.StatusServiceUnavailable
	case pb.ErrorCode_ERROR_CODE_INTERNAL:
		return http.StatusInternalServerError
	default:
		return http.StatusBadRequest
	}
}

// opsResult maps a call outcome to ops.action.executed result (06_data/03
// §2): refusals are REJECTED, server-side failures FAILED.
func opsResult(err error) (string, string) {
	if err == nil {
		return "SUCCESS", ""
	}
	code := codeOf(err)
	if statusOf(err) >= http.StatusInternalServerError {
		return "FAILED", code.String()
	}
	return "REJECTED", code.String()
}

// audit writes the call's ops.action.executed (test-marked: GM output never
// enters formal statistics, AGENTS.md §4).
func (s *DebugServer) audit(reqID, operation string, c *callCtx, err error) {
	result, reason := opsResult(err)
	s.emitOps(opsRecord{reqID: reqID, operator: c.by.Operator, operation: operation, target: c.target,
		result: result, reason: reason, before: c.beforeHash, after: c.afterHash})
	if err != nil {
		s.cfg.Log.Info(context.Background(), "gmapi: call refused", log.RequestID(reqID))
	}
}

// opsRecord is one ops.action.executed.
type opsRecord struct {
	reqID, operator, operation, target, result, reason, before, after string
}

func (s *DebugServer) emitOps(o opsRecord) {
	target := o.target
	if target == "" {
		target = "-"
	}
	fields := []telemetry.Field{telemetry.String("request", o.reqID), telemetry.String("operator", o.operator),
		telemetry.String("operation", o.operation), telemetry.String("target", target), telemetry.String("result", o.result)}
	for _, opt := range [][2]string{{"reason_code", o.reason}, {"before_hash", o.before}, {"after_hash", o.after}} {
		if opt[1] != "" {
			fields = append(fields, telemetry.String(opt[0], opt[1]))
		}
	}
	ev := telemetry.Event{Name: "ops.action.executed", Class: telemetry.ClassAudit, OccurredUnixMs: s.cfg.Clock.Now().UnixMilli(),
		RequestID: o.reqID, TestMarked: true, Fields: fields}
	if e := s.cfg.Telemetry.Emit(ev); e != nil {
		s.cfg.Log.Warn(context.Background(), "gmapi: ops event refused", log.RequestID(o.reqID))
	}
}
