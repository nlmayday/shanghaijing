package tutorial

import (
	"context"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/persist/landmarkdb"
)

// LandmarksTable is the waystone table (world/landmarks).
const LandmarksTable = "world/landmarks"

// Waystone is a waystone a flow's ENTER_RADIUS step walks the character
// into (the forced flow's step 1 targets the 青丘驿 waystone, P2-D05).
type Waystone struct{ Landmark, Map string }

// bindWaystones fills each flow's Waystones: the world/landmarks rows with
// is_waystone whose map and marker an ENTER_RADIUS step of the flow names.
func (r *Rules) bindWaystones(src Source) {
	type key struct{ m, marker string }
	ids := map[key]string{}
	for _, row := range src.ActiveRows(LandmarksTable) {
		if row["is_waystone"] == true {
			ids[key{str(row["map_id"]), str(row["marker_id"])}] = str(row["landmark_id"])
		}
	}
	for id, f := range r.flows {
		f.Waystones = nil
		for _, s := range f.Steps {
			if s.Completion != EnterRadius {
				continue
			}
			for _, mk := range s.Markers {
				if lm, ok := ids[key{s.MapID, mk}]; ok {
					f.Waystones = append(f.Waystones, Waystone{Landmark: lm, Map: s.MapID})
				}
			}
		}
		r.flows[id] = f
	}
}

// SkipWaystoneRequestID is the request ID of the waystone activation a
// skip writes for the character (one per waystone, so a repeat writes
// nothing).
func SkipWaystoneRequestID(character int64, landmark string) string {
	return "tutorial-skip-waystone:" + strconv.FormatInt(character, 10) + ":" + landmark
}

// grantWaystones activates the flow's waystones inside the skip's
// transaction: skipping passes over the steps that would have walked the
// character into them (总指挥 2026-12-30). An earlier activation stays.
func grantWaystones(ctx context.Context, w *tx.Work, f Flow) error {
	for _, ws := range f.Waystones {
		if err := landmarkdb.GrantWaystone(ctx, w.Tx, landmarkdb.Grant{Character: w.Cmd.Actor, Landmark: ws.Landmark,
			Map: ws.Map, RequestID: SkipWaystoneRequestID(w.Cmd.Actor, ws.Landmark), RootID: w.Cmd.RequestID,
			At: w.Now}); err != nil {
			return err
		}
	}
	return nil
}
