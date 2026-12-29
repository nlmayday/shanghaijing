//go:build shjrange

package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi/rangecase"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// rangeSaveCasePath saves the test character's range session as a case
// file (TR-25, P1-D17): the body is a rangecase.SaveRequest (JSON;
// mapInstanceId is ignored, the character's own range is used), the reply
// a rangecase.SaveResponse. The ops page's button comes with P1-D16.
const rangeSaveCasePath = "/range/v1/save-case"

// maxSaveCaseBody bounds the request body (an engineering guard).
const maxSaveCaseBody = 4096

func (r *rangeProc) serveSaveCase(w http.ResponseWriter, q *http.Request) {
	ctx := q.Context()
	var req rangecase.SaveRequest
	dec := json.NewDecoder(io.LimitReader(q.Body, maxSaveCaseBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	r.reload.Lock()
	wd := r.core.Load().a.world
	r.reload.Unlock()
	by := port.GMCaller{SessionID: rangeGMPrefix + strconv.FormatInt(r.login.character, 10), Operator: rangeNodeID}
	or, err := wd.OpenRange(ctx, by, &pb.OpenRangeRequest{}) // the character's range (opened when it entered)
	var res *rangecase.SaveResponse
	if err == nil {
		req.MapInstanceID = or.GetMapInstanceId()
		res, err = rangecase.Save(ctx, wd, by, req)
	}
	if err != nil {
		r.log.Warn(ctx, "range.save_case.refused", slog.String("error", err.Error()))
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error(), "code": port.CodeOf(err).String()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}
