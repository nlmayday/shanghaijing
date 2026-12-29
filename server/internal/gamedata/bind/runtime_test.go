package bind

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// stubSource has no tables and no parameter sets.
type stubSource struct{}

func (stubSource) Hash() string                              { return "stub" }
func (stubSource) Tables() []string                          { return nil }
func (stubSource) ActiveRows(string) []map[string]any        { return nil }
func (stubSource) ParamSet(string) (gamedata.ParamSet, bool) { return gamedata.ParamSet{}, false }

// P1-D01: the runtime bindings read the formal configuration.
func TestRuntimeBindingsFromFormalConfig(t *testing.T) {
	snap := formalSnapshot(t)

	rt, err := BindWorldRuntime(snap)
	if err != nil {
		t.Fatal(err)
	}
	if want := (WorldRuntime{TickHz: 20, SnapshotInterval: 60000, AOIEnterRadius: 40000, AOILeaveRadius: 44000, ZoneQueueCap: 1024,
		SpawnClearance: 1000, SpawnSafeZoneMargin: 18000 /* ISS-304 */, SpawnMaxAttempts: 32, DownlinkTickBudgetBytes: 2048,
		AggroDecayPerSec: 200, AggroHysteresis: 1000, ThreatHeal: 5000, ThreatTaken: 2500 /* 10 §4, P2-A06 */, LeashReturn: 3000, StuckDetect: 3000, RepathInterval: 500, AIDecisionBudget: 64, MobSpreadSlots: 8, MobSpreadRing: 8000,
		BodyRadius: 500, BodyRadiusMonster: 500, // body radii: DEC-2026-141③ placeholders
		// P1-S07 feel and dev tuning placeholders (ISS-171).
		CastInputBuffer: 150, DevDownlinkTickBudgetBytes: 4096, GMSpawnMaxCount: 50, GMSpawnAliveMax: 60,
		GMRespawnScaleMin: 500, GMRespawnScaleMax: 100000,
		// DEC-2026-169 out-of-combat HP recovery placeholders.
		HPRegenDelay: 5000, HPRegenInterval: 1000, HPRegenField: 200, HPRegenSafeZone: 500,
		// ISS-360 low realm bonus (总指挥 2026-12-27): nodes 1–4 add 2.5% a second.
		HPRegenLowRealmBonus: 250, HPRegenLowRealmMaxNode: 4,
		// Arrival-claim resend placeholders (network engineering, not gameplay).
		ClaimResyncDrops: 5, ClaimResyncAfter: 1000}); rt != want {
		t.Errorf("world runtime %+v, want %+v", rt, want)
	}

	nt, err := BindWorldNet(snap)
	if err != nil {
		t.Fatal(err)
	}
	wantNet := WorldNet{
		HeartbeatInterval: 5000, DisconnectTimeout: 15000, MaxFrameBytes: 16384,
		ReconnectBaseDelay: 1000, ReconnectMaxDelay: 15000, ReconnectMaxTries: 6,
		ReconnectJitter: num.RatioFP(5000), ReconnectHandshake: 10000, MaxMessagesPerSec: 60,
		RequestTimeout: 10000, // DEC-2026-116
	}
	if nt != wantNet {
		t.Errorf("net %+v, want %+v", nt, wantNet)
	}

	ar, err := BindAuthRate(snap)
	if err != nil {
		t.Fatal(err)
	}
	wantAuth := AuthRate{
		AccountFailWindow: 900000, AccountFailCount: 5, AccountLockout: 900000,
		Device:           RateDimension{Window: 60000, Count: 10, Burst: 10},
		IP:               RateDimension{Window: 60000, Count: 30, Burst: 30},
		IPRegisterWindow: 3600000, IPRegisterCount: 10,
	}
	if ar != wantAuth {
		t.Errorf("auth rate %+v, want %+v", ar, wantAuth)
	}

	ac, err := BindAntiCheat(snap)
	if err != nil {
		t.Fatal(err)
	}
	if ac.MoveTolerance != 11000 || ac.MoveBucketWindow != 1000 || ac.MoveBucketSlack != 500 || ac.LagThreshold != 1000 {
		t.Errorf("movement bucket %+v", ac)
	}
	if len(ac.SpeedWindows) != 2 || ac.SpeedWindows[0] != (SpeedWindow{Window: 10000, RejectCount: 3, Action: "SIGNAL"}) ||
		ac.SpeedWindows[1] != (SpeedWindow{Window: 60000, RejectCount: 10, Action: "DISCONNECT"}) {
		t.Errorf("speed windows %+v", ac.SpeedWindows)
	}
	if ac.PathMaxPoints != 32 {
		t.Errorf("path_max_points %d, want 32 (DEC-2026-129 placeholder)", ac.PathMaxPoints)
	}
	if ac.PathGrid != 500 || !ac.CrossLayerLinksOnly || ac.DashSlack != 500 || ac.ClientCorrection != 1000 {
		t.Errorf("path %+v", ac)
	}
	if ac.PathSlideTolerance != 5 || ac.PathSlideMaxSteps != 4 || ac.PathSlideDetour != 50 {
		t.Errorf("path slide tolerance %d steps %d detour %d", ac.PathSlideTolerance, ac.PathSlideMaxSteps, ac.PathSlideDetour)
	}
	if len(ac.RateBuckets) != 6 || ac.RateBuckets[0] != (RateBucket{CommandClass: "MOVE", RatePerSec: 20, Burst: 30, Action: "DROP"}) {
		t.Errorf("rate buckets %+v", ac.RateBuckets)
	}
	if ac.RateViolation.Window != 60000 || ac.RateViolation.RejectCount != 100 || ac.RateViolation.Action == "" {
		t.Errorf("rate violation %+v", ac.RateViolation)
	}
	if ac.SignalModelVersion < 1 || ac.MoveSpeedSourceRef == "" {
		t.Errorf("identity %+v", ac)
	}
}

func TestRuntimeBindingsRejectMissingData(t *testing.T) {
	if _, err := BindWorldRuntime(stubSource{}); err == nil {
		t.Error("world runtime bound without data")
	}
	if _, err := BindWorldNet(stubSource{}); err == nil {
		t.Error("net bound without data")
	}
	if _, err := BindAuthRate(stubSource{}); err == nil {
		t.Error("auth rate bound without data")
	}
	if _, err := BindAntiCheat(stubSource{}); err == nil {
		t.Error("anti cheat bound without data")
	}
}

// ISS-360: the low realm bonus is a rate (0..10000 bps) and its node cap is
// not negative (0 turns the bonus off).
func TestCheckHPRegenLowRealm(t *testing.T) {
	ok := WorldRuntime{HPRegenDelay: 5000, HPRegenInterval: 1000, HPRegenField: 200, HPRegenSafeZone: 500,
		HPRegenLowRealmBonus: 300, HPRegenLowRealmMaxNode: 4}
	if err := checkHPRegen(ok); err != nil {
		t.Fatalf("valid low realm bonus rejected: %v", err)
	}
	for name, mut := range map[string]func(*WorldRuntime){
		"negative bonus":    func(w *WorldRuntime) { w.HPRegenLowRealmBonus = -1 },
		"bonus over 100%":   func(w *WorldRuntime) { w.HPRegenLowRealmBonus = num.BPSScale + 1 },
		"negative max node": func(w *WorldRuntime) { w.HPRegenLowRealmMaxNode = -1 },
	} {
		w := ok
		mut(&w)
		if err := checkHPRegen(w); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
