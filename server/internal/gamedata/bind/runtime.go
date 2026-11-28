package bind

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Parameter sets and tables of the P1 runtime (P1-S02 Schema; ISS-039,
// DEC-2026-106②). The structs are the load shape the world loop, gateway and
// account service read; the Bind* entries are empty until P1-D01 enters the
// data and fills them in.
const (
	WorldRuntimeSet = "WORLD-RUNTIME-V1"
	WorldNetSet     = "WORLD-NET-V1"
	AuthRateSet     = "ACCOUNT-AUTH-RATE-V1"
	AntiCheatTable  = "govern/anti_cheat_rules"
	taskP1D01       = "P1-D01"
)

// WorldRuntime is WORLD-RUNTIME-V1 (05_technology/01§4.1).
type WorldRuntime struct {
	TickHz           int64
	SnapshotInterval num.Millis
	AOIEnterRadius   num.Millimetres
	AOILeaveRadius   num.Millimetres
}

// WorldNet is WORLD-NET-V1 (05_technology/01§4.1, net.*).
type WorldNet struct {
	HeartbeatInterval  num.Millis
	DisconnectTimeout  num.Millis
	MaxFrameBytes      int64
	ReconnectBaseDelay num.Millis
	ReconnectMaxDelay  num.Millis
	ReconnectMaxTries  int64
	ReconnectJitter    num.RatioFP
	ReconnectHandshake num.Millis
	MaxMessagesPerSec  int64
}

// RateDimension is one token-bucket dimension of ACCOUNT-AUTH-RATE-V1.
type RateDimension struct {
	Window num.Millis
	Count  int64
	Burst  int64
}

// AuthRate is ACCOUNT-AUTH-RATE-V1 (DEC-2026-106②): rate limiting only, no
// penalty in any dimension.
type AuthRate struct {
	AccountFailWindow num.Millis
	AccountFailCount  int64
	AccountLockout    num.Millis
	Device            RateDimension
	IP                RateDimension
	IPRegisterWindow  num.Millis
	IPRegisterCount   int64
}

// SpeedWindow is one anti_cheat_rules.speed_windows entry.
type SpeedWindow struct {
	Window      num.Millis
	RejectCount int64
	Action      string
}

// RateBucket is one anti_cheat_rules.rate_buckets entry.
type RateBucket struct {
	CommandClass string
	RatePerSec   int64
	Burst        int64
	Action       string
}

// AntiCheat is govern/anti_cheat_rules (06_data/04§10; 05_technology/01§8.1–§8.2).
type AntiCheat struct {
	MoveSpeedSourceRef  string
	MoveTolerance       num.RatioFP
	MoveBucketWindow    num.Millis
	MoveBucketSlack     num.Millimetres
	LagThreshold        num.Millis
	SpeedWindows        []SpeedWindow
	PathGrid            num.Millimetres
	CrossLayerLinksOnly bool
	DashSlack           num.Millimetres
	ClientCorrection    num.Millimetres
	RateBuckets         []RateBucket
	RateViolation       SpeedWindow
	SignalModelVersion  int64
}

func notBound(what string) error {
	return fmt.Errorf("%s: %w (entered and bound by %s)", what, ErrNotBound, taskP1D01)
}

// BindWorldRuntime binds WORLD-RUNTIME-V1. Empty until P1-D01.
func BindWorldRuntime(src Source) (WorldRuntime, error) {
	return WorldRuntime{}, notBound(WorldRuntimeSet)
}

// BindWorldNet binds WORLD-NET-V1. Empty until P1-D01.
func BindWorldNet(src Source) (WorldNet, error) {
	return WorldNet{}, notBound(WorldNetSet)
}

// BindAuthRate binds ACCOUNT-AUTH-RATE-V1. Empty until P1-D01.
func BindAuthRate(src Source) (AuthRate, error) {
	return AuthRate{}, notBound(AuthRateSet)
}

// BindAntiCheat binds govern/anti_cheat_rules. Empty until P1-D01.
func BindAntiCheat(src Source) (AntiCheat, error) {
	return AntiCheat{}, notBound(AntiCheatTable)
}
