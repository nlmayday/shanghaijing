//go:build shjrange

package main

import (
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi/rangecase"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// rangeSaveCasePath saves the test character's range session as a case
// file (TR-25, P1-D17): the body is a SaveRangeCaseRequest (protojson;
// map_instance_id is ignored, the character's own range is used), the
// reply a SaveRangeCaseResponse. The ops page's button comes with P1-D16.
const rangeSaveCasePath = "/range/v1/save-case"

// maxSaveCaseBody bounds the request body (an engineering guard).
const maxSaveCaseBody = 4096

func (r *rangeProc) serveSaveCase(w http.ResponseWriter, q *http.Request) {
	ctx := q.Context()
	body, err := io.ReadAll(io.LimitReader(q.Body, maxSaveCaseBody))
	req := &pb.SaveRangeCaseRequest{}
	if err == nil {
		err = protojson.Unmarshal(body, req)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	r.reload.Lock()
	wd := r.core.Load().a.world
	r.reload.Unlock()
	by := port.GMCaller{SessionID: rangeGMPrefix + strconv.FormatInt(r.login.character, 10), Operator: rangeNodeID}
	or, err := wd.OpenRange(ctx, by, &pb.OpenRangeRequest{}) // the character's range (opened when it entered)
	var res *pb.SaveRangeCaseResponse
	if err == nil {
		req.MapInstanceId = or.GetMapInstanceId()
		res, err = rangecase.Save(ctx, wd, by, req)
	}
	if err != nil {
		r.log.Warn(ctx, "range.save_case.refused", slog.String("error", err.Error()))
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error(), "code": port.CodeOf(err).String()})
		return
	}
	b, err := protojson.Marshal(res)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}
