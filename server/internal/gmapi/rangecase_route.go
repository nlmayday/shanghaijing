package gmapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi/rangecase"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// SaveRangeCaseMethod saves the caller's range session as a case file
// (P1-D17, TR-25; the page's button comes with P1-D16):
//
//	POST /shj.v1.GmDebugService/SaveRangeCase
//	{"mapInstanceId":"…","caseId":"…","note":"…","sinceUnixMs":0,"dpsBandBps":2000,"seed":0}
//	→ {"fileName":"<caseId>.testcase.yaml","caseYaml":"…","configHash":"…","warnings":[…]}
//
// The body is plain JSON (rangecase.SaveRequest), not a gm.proto message.
// It is served when the world keeps range records (world.Service does,
// P1-A20); like every route it needs the GM key and session and writes
// ops.action.executed.
const SaveRangeCaseMethod = "SaveRangeCase"

func (s *DebugServer) rangeCaseRoutes(routes map[string]handler) {
	src, ok := s.cfg.World.(rangecase.Source)
	if !ok {
		return
	}
	routes[SaveRangeCaseMethod] = func(ctx context.Context, w http.ResponseWriter, c *callCtx) error {
		var req rangecase.SaveRequest
		dec := json.NewDecoder(bytes.NewReader(c.body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			e := port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "request: %v", err)
			writeError(w, http.StatusBadRequest, e)
			return e
		}
		c.target = "instance:" + req.MapInstanceID + " case:" + req.CaseID
		if err := req.Check(); err != nil {
			writeError(w, statusOf(err), err)
			return err
		}
		resp, err := rangecase.Save(ctx, src, c.by, req)
		if err != nil {
			writeError(w, statusOf(err), err)
			return err
		}
		w.Header().Set("Content-Type", "application/json")
		return json.NewEncoder(w).Encode(resp)
	}
}
