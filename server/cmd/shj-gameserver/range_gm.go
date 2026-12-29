//go:build shjrange

package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/caserun"
	"github.com/nlmayday/shanghaijing/server/cmd/internal/contentreg"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// Range routes for the ops range page (P1-D16), on the player listener
// (loopback only; the ops dev server proxies /range/ to it):
//
//	POST /range/v1/session       → {character_id, map_instance_id, gm_session}
//	POST /range/v1/gm/<method>   → the GM debug route <method>, as the test
//	                                character's own GM session
//
// The forward adds the GM key and the session headers itself, so the page
// never holds the key; the GM listener keeps requiring it. Everything else
// (checks, ops.action.executed) is the GM debug server's.
const (
	rangeSessionPath = "/range/v1/session"
	rangeGMPath      = "/range/v1/gm/"
)

// rangeSession is the reply of rangeSessionPath.
type rangeSession struct {
	CharacterID   string `json:"character_id"`
	MapInstanceID string `json:"map_instance_id"`
	GMSession     string `json:"gm_session"`
}

// gmCaller is the test character's GM session (the one that owns its
// range, rangeCore.enterRange).
func (r *rangeProc) gmCaller() port.GMCaller {
	return port.GMCaller{SessionID: rangeGMPrefix + strconv.FormatInt(r.login.character, 10), Operator: rangeNodeID}
}

func (r *rangeProc) serveSession(w http.ResponseWriter, q *http.Request) {
	r.reload.Lock()
	wd := r.core.Load().a.world
	r.reload.Unlock()
	by := r.gmCaller()
	or, err := wd.OpenRange(q.Context(), by, &pb.OpenRangeRequest{}) // opens or touches the character's range
	if err != nil {
		r.log.Warn(q.Context(), "range.session.refused", slog.String("error", err.Error()))
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error(), "code": port.CodeOf(err).String()})
		return
	}
	writeJSON(w, http.StatusOK, rangeSession{CharacterID: strconv.FormatInt(r.login.character, 10),
		MapInstanceID: or.GetMapInstanceId(), GMSession: by.SessionID})
}

func (r *rangeProc) serveGM(w http.ResponseWriter, q *http.Request) {
	if q.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	method := strings.TrimPrefix(q.URL.Path, rangeGMPath)
	fwd := q.Clone(q.Context())
	fwd.URL.Path = gmapi.DebugRoutePrefix + method
	fwd.Header = http.Header{"Content-Type": {"application/json"}}
	by := r.gmCaller()
	fwd.Header.Set(gmapi.HeaderGMKey, r.s.gmKey)
	fwd.Header.Set(gmapi.HeaderSession, by.SessionID)
	fwd.Header.Set(gmapi.HeaderOperator, by.Operator)
	if id := q.Header.Get(gmapi.HeaderRequestID); id != "" {
		fwd.Header.Set(gmapi.HeaderRequestID, id)
	}
	r.core.Load().a.gm.ServeHTTP(w, fwd)
}

// rangeCases runs case files headlessly for RunRangeCase, through the
// same caserun as make check-cases, on the range's configuration.
type rangeCases struct{ configDir string }

func (c rangeCases) RunCase(_ context.Context, caseYAML []byte) (gmapi.CaseRunResult, error) {
	reg, err := contentreg.New()
	if err != nil {
		return gmapi.CaseRunResult{}, err
	}
	dir, err := os.MkdirTemp("", "shj-range-case-")
	if err != nil {
		return gmapi.CaseRunResult{}, fmt.Errorf("case dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	p := filepath.Join(dir, "page"+caserun.Suffix)
	if err := os.WriteFile(p, caseYAML, 0o600); err != nil {
		return gmapi.CaseRunResult{}, fmt.Errorf("case file: %w", err)
	}
	res := caserun.Run(p, caserun.Options{Registry: reg, ConfigDir: c.configDir})
	return gmapi.CaseRunResult{ID: res.ID, Err: res.Err, Warnings: res.Warnings,
		ElapsedMs: res.Elapsed.Round(time.Millisecond).Milliseconds()}, nil
}
