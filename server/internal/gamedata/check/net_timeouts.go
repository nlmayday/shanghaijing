package check

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

const (
	worldNetSet          = "WORLD-NET-V1"
	requestTimeoutKey    = "net.request_timeout_ms"
	disconnectTimeoutKey = "net.disconnect_timeout_ms"
)

// checkNetTimeouts is CFG-X-NET-TIMEOUTS (DEC-2026-116): a request the
// client sent must time out before the connection is judged lost, so
// net.request_timeout_ms is strictly below net.disconnect_timeout_ms. A
// missing key is the parameter-set Schema's finding, not this check's.
func checkNetTimeouts(c *Context) []Finding {
	ps, ok := c.Snap.ParamSet(worldNetSet)
	if !ok || ps.Status == "deprecated" || ps.Status == "disabled" {
		return nil
	}
	req, okReq := paramInt(ps, requestTimeoutKey)
	disc, okDisc := paramInt(ps, disconnectTimeoutKey)
	if !okReq || !okDisc || req < disc {
		return nil
	}
	return []Finding{{Check: ExtraNetTimeouts, File: "world/params/" + worldNetSet + ".yaml", Row: worldNetSet,
		Path: "/params/" + requestTimeoutKey, Blocking: true,
		Message: fmt.Sprintf("%s must be below %s (DEC-2026-116): %d >= %d", requestTimeoutKey, disconnectTimeoutKey, req, disc)}}
}

func paramInt(ps gamedata.ParamSet, key string) (int64, bool) {
	v, ok := ps.Params[key].Value.(int64)
	return v, ok
}
