package gmapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// RunRangeCaseMethod runs a case file headlessly, for the range page's
// "replay case" (P1-D16, TR-25): the same combattest run make check-cases
// does, so the page and CI agree by construction.
//
//	POST /shj.v1.GmDebugService/RunRangeCase
//	{"caseYaml":"…"}
//	→ {"id":"…","verdict":"PASS|WARN|FAIL","error":"…","warnings":[…],"elapsedMs":12}
//
// Plain JSON (not a gm.proto message, like SaveRangeCase). Served only
// when DebugConfig.Cases is set; needs the GM key and session and writes
// ops.action.executed like every route.
const RunRangeCaseMethod = "RunRangeCase"

// CaseRunner runs one case file (YAML text) headlessly. Err in the result
// is a failed case; a returned error is a runner failure.
type CaseRunner interface {
	RunCase(ctx context.Context, caseYAML []byte) (CaseRunResult, error)
}

// CaseRunResult is one case's outcome.
type CaseRunResult struct {
	ID        string
	Err       string
	Warnings  []string
	ElapsedMs int64
}

// RunCaseRequest is the body of RunRangeCase.
type RunCaseRequest struct {
	CaseYAML string `json:"caseYaml"`
}

// RunCaseResponse is the reply of RunRangeCase.
type RunCaseResponse struct {
	ID        string   `json:"id"`
	Verdict   string   `json:"verdict"`
	Error     string   `json:"error,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
	ElapsedMs int64    `json:"elapsedMs"`
}

// Verdicts of a case run (the shj-cases words).
const (
	verdictPass = "PASS"
	verdictWarn = "WARN"
	verdictFail = "FAIL"
)

func (s *DebugServer) runCaseRoute(routes map[string]handler) {
	if s.cfg.Cases == nil {
		return
	}
	routes[RunRangeCaseMethod] = func(ctx context.Context, w http.ResponseWriter, c *callCtx) error {
		var req RunCaseRequest
		dec := json.NewDecoder(bytes.NewReader(c.body))
		dec.DisallowUnknownFields()
		err := dec.Decode(&req)
		if err == nil && req.CaseYAML == "" {
			err = port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "caseYaml is required")
		}
		if err != nil {
			e := port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "request: %v", err)
			writeError(w, http.StatusBadRequest, e)
			return e
		}
		res, err := s.cfg.Cases.RunCase(ctx, []byte(req.CaseYAML))
		if err != nil {
			e := port.Errorf(pb.ErrorCode_ERROR_CODE_INTERNAL, "run case: %v", err)
			writeError(w, http.StatusInternalServerError, e)
			return e
		}
		c.target = "case:" + res.ID
		w.Header().Set("Content-Type", "application/json")
		return json.NewEncoder(w).Encode(caseReply(res))
	}
}

func caseReply(r CaseRunResult) RunCaseResponse {
	out := RunCaseResponse{ID: r.ID, Verdict: verdictPass, Error: r.Err, Warnings: r.Warnings, ElapsedMs: r.ElapsedMs}
	switch {
	case r.Err != "":
		out.Verdict = verdictFail
	case len(r.Warnings) > 0:
		out.Verdict = verdictWarn
	}
	return out
}
