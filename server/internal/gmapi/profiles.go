package gmapi

import (
	"net/http"
	httppprof "net/http/pprof"
	rtpprof "runtime/pprof"
	"strings"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// ProfilePathPrefix serves the Go runtime's profiles on the GM port
// (ISS-170: where a loaded world loop spends its time): profile?seconds=N
// is a CPU profile, the rest are the runtime's named profiles (heap,
// goroutine, allocs, block, mutex, threadcreate). Dev and test only.
const ProfilePathPrefix = "/gm/v1/pprof/"

// cpuProfile is the CPU profile's name under ProfilePathPrefix.
const cpuProfile = "profile"

// serveProfile answers ProfilePathPrefix: assembled only with Profiles,
// GM key required, GET only, a known profile name.
func (s *DebugServer) serveProfile(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, ProfilePathPrefix)
	switch {
	case !s.cfg.Profiles:
		writeError(w, http.StatusNotFound, port.Errorf(pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED, "profiles not assembled"))
	case r.Method != http.MethodGet:
		writeError(w, http.StatusMethodNotAllowed, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "GET only"))
	case !s.keyOK(r.Header.Get(HeaderGMKey)):
		writeError(w, http.StatusUnauthorized, port.Errorf(pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "missing or wrong GM key"))
	case name == cpuProfile:
		httppprof.Profile(w, r)
	case rtpprof.Lookup(name) == nil:
		writeError(w, http.StatusNotFound, port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "unknown profile"))
	default:
		httppprof.Handler(name).ServeHTTP(w, r)
	}
}
