// Package calc is the numeric workbench's calculation service (P0-D15;
// proto/shj/v1/gm_calc*.proto). Every method turns a request into calls of
// server/internal/rules and holds no formula of its own. Requests and
// responses are protojson over POST /shj.v1.CalcService/<method>; errors are
// common.proto ErrorReply with a 4xx/5xx status.
package calc

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
)

const (
	routePrefix  = "/shj.v1.CalcService/"
	maxBodyBytes = 256 << 10 // nginx client_max_body_size (deploy/nginx.conf)
)

// Env is what one request computes against: a snapshot's identity and the
// formula Params bound from it.
type Env struct {
	Identity gamedata.Identity
	LoadedAt time.Time
	Bundle   bind.Bundle
	// Snapshot is the loaded snapshot (nil in fixtures and when loading failed).
	Snapshot *gamedata.Snapshot
	// Domains lists every configuration domain that has a schema.
	Domains []string
	// LoadErr is set when the configuration did not load; Issues lists why.
	LoadErr error
	Issues  []schema.Issue
}

// Override is one CalcContext override, key and JSON value.
type Override struct {
	Key   string
	Value string
}

// EnvSource hands out the base Env and request-local overlays.
type EnvSource interface {
	Base() (*Env, error)
	// Overlay applies overrides to a copy of the base snapshot; the copy
	// must pass every validator. Bad overrides return an INVALID_ARGUMENT *Error.
	Overlay(ovs []Override) (*Env, error)
}

// Binder binds the formula packages against a snapshot (bind.Bind in
// production; tests substitute fixtures).
type Binder func(bind.Source) bind.Bundle

// Config wires a Server.
type Config struct {
	Envs   EnvSource
	Clock  clock.Clock
	Logger log.Logger
	// Checks overrides the CFG-CHK catalogue shown by GetConfigStatus.
	Checks []CheckInfo
	// MatrixSeeds is the runs per cell of QueryCombatMatrix (default 200).
	MatrixSeeds int
	// QuestOccupancy is the quest content per realm for the reward ledger's
	// quest sub-accounts while quest content is not configured (P2, P7);
	// shj-sim ledger reads the same B line expectation file. Nil leaves
	// the sub-accounts' used values at 0.
	QuestOccupancy map[build.RealmID][]econ.ContentItem
}

// Server is the CalcService HTTP handler.
type Server struct {
	envs        EnvSource
	clock       clock.Clock
	logger      log.Logger
	checks      []CheckInfo
	jobs        *jobs
	combat      combatEnvs
	matrixSeeds int
	occupancy   map[build.RealmID][]econ.ContentItem
	methods     map[string]handler
	reqSeq      atomic.Uint64
	seedSeq     atomic.Uint64
}

// handler decodes body, computes and returns the response message.
type handler func(c *call, body []byte) (proto.Message, error)

// New builds a Server.
func New(cfg Config) *Server {
	s := &Server{envs: cfg.Envs, clock: cfg.Clock, logger: cfg.Logger, checks: cfg.Checks}
	if s.clock == nil {
		s.clock = clock.System{}
	}
	if s.logger == nil {
		s.logger = log.Discard()
	}
	if s.checks == nil {
		s.checks = DefaultChecks()
	}
	s.matrixSeeds = cfg.MatrixSeeds
	s.occupancy = cfg.QuestOccupancy
	if s.matrixSeeds <= 0 {
		s.matrixSeeds = defaultMatrixSeeds
	}
	s.jobs = newJobs()
	s.methods = s.routes()
	return s
}

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func (s *Server) requestID(r *http.Request) string {
	if id := r.Header.Get("X-Request-Id"); requestIDPattern.MatchString(id) {
		return id
	}
	return fmt.Sprintf("wb-%x-%d", s.clock.Now().UnixMilli(), s.reqSeq.Add(1))
}

// ServeHTTP routes POST /shj.v1.CalcService/<method>.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := s.clock.Now()
	c := &call{srv: s, requestID: s.requestID(r)}
	if base, err := s.envs.Base(); err == nil {
		c.base = base // config hash for the access log even when decoding fails
	}
	w.Header().Set("X-Request-Id", c.requestID)
	method := strings.TrimPrefix(r.URL.Path, routePrefix)
	status, code := s.serve(w, r, c, method)
	s.logger.Info(context.Background(), "workbench.access",
		log.RequestID(c.requestID),
		log.ConfigHash(c.configHash()),
		slog.String("rpc", method),
		slog.Int("status", status),
		slog.String("code", code.String()),
		slog.Int64("duration_ms", s.clock.Now().Sub(start).Milliseconds()),
	)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request, c *call, method string) (status int, code pb.ErrorCode) {
	defer func() {
		if p := recover(); p != nil {
			s.logger.Error(context.Background(), "workbench.panic", log.RequestID(c.requestID), slog.String("panic", fmt.Sprint(p)))
			e := internalErr("internal error")
			status, code = writeError(w, e), e.Code
		}
	}()
	if isReport(r) {
		return s.serveReport(w, r)
	}
	h, ok := s.methods[method]
	if !strings.HasPrefix(r.URL.Path, routePrefix) || !ok {
		e := notImplemented("unknown method " + r.URL.Path)
		e.Status = http.StatusNotFound
		return writeError(w, e), e.Code
	}
	if r.Method != http.MethodPost {
		e := invalid("use POST")
		e.Status = http.StatusMethodNotAllowed
		return writeError(w, e), e.Code
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		e := invalid("request body too large or unreadable")
		e.Status = http.StatusRequestEntityTooLarge
		return writeError(w, e), e.Code
	}
	resp, err := h(c, body)
	if err != nil {
		e := asError(err)
		return writeError(w, e), e.Code
	}
	c.stamp(resp)
	out, err := protojson.Marshal(resp)
	if err != nil {
		e := internalErr("encode response: " + err.Error())
		return writeError(w, e), e.Code
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
	return http.StatusOK, pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}

func asError(err error) *Error {
	if e, ok := err.(*Error); ok {
		return e
	}
	return fromRules(err)
}

func writeError(w http.ResponseWriter, e *Error) int {
	out, _ := protojson.Marshal(e.reply())
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(e.Status)
	_, _ = w.Write(out)
	return e.Status
}

var unmarshal = protojson.UnmarshalOptions{DiscardUnknown: false}

// unary adapts a typed method to a handler.
func unary[Req proto.Message](newReq func() Req, fn func(*call, Req) (proto.Message, error)) handler {
	return func(c *call, body []byte) (proto.Message, error) {
		req := newReq()
		if len(body) == 0 {
			body = []byte("{}")
		}
		if err := unmarshal.Unmarshal(body, req); err != nil {
			return nil, invalid("request is not valid protojson: " + err.Error())
		}
		if err := c.begin(req); err != nil {
			return nil, err
		}
		return fn(c, req)
	}
}
