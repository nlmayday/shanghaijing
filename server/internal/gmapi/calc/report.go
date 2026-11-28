package calc

import (
	"net/http"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// reportPath is where finished combat matrix runs download as a full report
// (GET <routePrefix>report/<run_id>.json, protojson attachment).
const reportPath = routePrefix + "report/"

func reportURL(runID string) string { return reportPath + runID + ".json" }

// isReport reports whether the request asks for a report download.
func isReport(r *http.Request) bool {
	return r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, reportPath)
}

// serveReport writes the full report of a finished matrix run.
func (s *Server) serveReport(w http.ResponseWriter, r *http.Request) (int, pb.ErrorCode) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, reportPath), ".json")
	_, result, ok := s.jobs.get(id)
	full, done := result.(*pb.QueryCombatMatrixResponse)
	if !ok || !done {
		e := invalid("unknown, expired or unfinished run", "run_id")
		e.Status = http.StatusNotFound
		return writeError(w, e), e.Code
	}
	out, err := protojson.Marshal(full)
	if err != nil {
		e := internalErr("encode report: " + err.Error())
		return writeError(w, e), e.Code
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="combat-matrix-`+id+`.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
	return http.StatusOK, pb.ErrorCode_ERROR_CODE_UNSPECIFIED
}
