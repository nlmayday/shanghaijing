package bind

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Parameter sets and tables of the P1 runtime (P1-S02 Schema; ISS-039,
// DEC-2026-106②). The structs are the load shape the world loop, gateway and
// account service read; the Bind* entries read the data P1-D01 entered.
const (
	WorldRuntimeSet = "WORLD-RUNTIME-V1"
	WorldNetSet     = "WORLD-NET-V1"
	AuthRateSet     = "ACCOUNT-AUTH-RATE-V1"
	AntiCheatTable  = "govern/anti_cheat_rules"
)

// WorldRuntime is WORLD-RUNTIME-V1 (05_technology/01§4.1).
type WorldRuntime struct {
	TickHz           int64
	SnapshotInterval num.Millis
	AOIEnterRadius   num.Millimetres
	AOILeaveRadius   num.Millimetres
	// ZoneQueueCap is world_runtime.zone_queue_cap, the command queue
	// capacity of one map loop (placeholder, DEC-2026-129).
	ZoneQueueCap int64
	// SpawnClearance, SpawnSafeZoneMargin and SpawnMaxAttempts are
	// world_runtime.spawn_clearance_m, spawn_safe_zone_margin_m and
	// spawn_max_attempts: the spawn-point placement constants of P1-A13
	// (placeholders, design gives no value; DEC-2026-135).
	SpawnClearance      num.Millimetres
	SpawnSafeZoneMargin num.Millimetres
	SpawnMaxAttempts    int64
	// DownlinkTickBudgetBytes is world_runtime.downlink_tick_budget_bytes:
	// per-connection downlink byte limit of one tick (placeholder, P1-A07).
	DownlinkTickBudgetBytes int64
	// Monster AI (DEC-2026-136①). AggroDecayPerSec (world_runtime.aggro_decay_per_s_bps,
	// 2% a second), AggroHysteresis (aggro_hysteresis_bps, 10%) and LeashReturn
	// (leash_return_ms, 3 s) are design values of 02_requirements/10§4;
	// StuckDetect (stuck_detect_ms), RepathInterval (repath_interval_ms) and
	// AIDecisionBudget (ai_decision_budget_per_tick) are placeholders.
	AggroDecayPerSec num.BPS
	AggroHysteresis  num.BPS
	// ThreatHeal (world_runtime.threat_heal_bps, 0.5) and ThreatTaken
	// (threat_damage_taken_bps, 0.25) weigh effective healing and effective
	// damage taken in threat (02_requirements/10§4, P2-A06).
	ThreatHeal       num.BPS
	ThreatTaken      num.BPS
	LeashReturn      num.Millis
	StuckDetect      num.Millis
	RepathInterval   num.Millis
	AIDecisionBudget int64
	// MobSpreadSlots (world_runtime.mob_spread_slots) and MobSpreadRing
	// (mob_spread_ring_bps): the slots on the ring chasing monsters take
	// round their target, and the ring radius as a share of the skill's cast
	// range (placeholders, ISS-173). The least spacing is two
	// BodyRadiusMonster.
	MobSpreadSlots int64
	MobSpreadRing  num.BPS
	// BodyRadius (world_runtime.body_radius_m, players) and
	// BodyRadiusMonster (body_radius_monster_m, monsters and dummies) are
	// the entity body radii displacement landings keep from a target
	// (DEC-2026-141③; placeholders, ISS-169).
	BodyRadius        num.Millimetres
	BodyRadiusMonster num.Millimetres
	// Feel and dev tuning (P1-S07, DEC-2026-147/148), all placeholders:
	// CastInputBuffer (world_runtime.cast_input_buffer_ms) holds a skill
	// submission that early before the caster is ready;
	// DevDownlinkTickBudgetBytes (dev_downlink_tick_budget_bytes) replaces
	// DownlinkTickBudgetBytes in dev and test; GMSpawnMaxCount
	// (gm_spawn_max_count) bounds one GM SpawnMonster; GMSpawnAliveMax and
	// GMRespawnScaleMin/Max (gm_spawn_tuning_alive_max,
	// gm_spawn_tuning_respawn_scale_min_ratio_fp, _max_ratio_fp) bound
	// SetSpawnTuning.
	CastInputBuffer            num.Millis
	DevDownlinkTickBudgetBytes int64
	GMSpawnMaxCount            int64
	GMSpawnAliveMax            int64
	GMRespawnScaleMin          num.RatioFP
	GMRespawnScaleMax          num.RatioFP
	// Out-of-combat HP recovery (DEC-2026-169), all placeholders:
	// HPRegenDelay (world_runtime.hp_regen_delay_ms) after the latest combat
	// event, HPRegenField (hp_regen_per_s_bps) and HPRegenSafeZone
	// (hp_regen_safe_zone_per_s_bps) of HP_MAX a second, paid every
	// HPRegenInterval (hp_regen_interval_ms).
	HPRegenDelay    num.Millis
	HPRegenInterval num.Millis
	HPRegenField    num.BPS
	HPRegenSafeZone num.BPS
	// Low realm bonus (ISS-360, 总指挥 2026-12-27): realm nodes 1 to
	// HPRegenLowRealmMaxNode (hp_regen_low_realm_max_node; 0 turns it off)
	// add HPRegenLowRealmBonus (hp_regen_low_realm_bonus_per_s_bps) to
	// HPRegenField.
	HPRegenLowRealmBonus   num.BPS
	HPRegenLowRealmMaxNode int64
	// Arrival-claim resend (network engineering placeholders): while a
	// player's arrival claim is pending, its authoritative position is
	// resent after ClaimResyncDrops dropped intents
	// (world_runtime.claim_resync_drops) or ClaimResyncAfter
	// (claim_resync_ms), whichever comes first.
	ClaimResyncDrops int64
	ClaimResyncAfter num.Millis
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
	// RequestTimeout is net.request_timeout_ms (DEC-2026-116): how long a sent
	// request waits for its answer before the client marks it unknown; below
	// DisconnectTimeout.
	RequestTimeout num.Millis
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
	// PathSlideTolerance, PathSlideMaxSteps and PathSlideDetour are
	// path_check.slide_* (the wall-slide path check, 总指挥 2026-12-18).
	PathSlideTolerance num.Millimetres
	PathSlideMaxSteps  int64
	PathSlideDetour    num.Millimetres
	// PathMaxPoints bounds a MovePath's waypoints (placeholder,
	// DEC-2026-129).
	PathMaxPoints      int64
	DashSlack          num.Millimetres
	ClientCorrection   num.Millimetres
	RateBuckets        []RateBucket
	RateViolation      SpeedWindow
	SignalModelVersion int64
}

// paramReader reads the keys of one parameter set, keeping the first error.
type paramReader struct {
	res Resolver
	set string
	err error
}

func (p *paramReader) ref(key string) string { return "param:" + p.set + "/" + key }

func (p *paramReader) fail(err error) {
	if p.err == nil {
		p.err = err
	}
}

func (p *paramReader) int(key string) int64 {
	v, err := p.res.Int(p.ref(key))
	if err != nil {
		p.fail(err)
	}
	return v
}

func (p *paramReader) millis(key string) num.Millis {
	v, err := p.res.Millis(p.ref(key))
	if err != nil {
		p.fail(err)
	}
	return num.Millis(v)
}

func (p *paramReader) metres(key string) num.Millimetres {
	v, err := p.res.Value(p.ref(key))
	if err != nil {
		p.fail(err)
		return 0
	}
	mm, err := metresToMillimetres(v)
	if err != nil {
		p.fail(fmt.Errorf("%s: %w", p.ref(key), err))
	}
	return num.Millimetres(mm)
}

func (p *paramReader) done() error {
	if p.err != nil {
		return fmt.Errorf("bind %s: %w", p.set, p.err)
	}
	return nil
}

func newParamReader(src Source, set string) *paramReader {
	return &paramReader{res: Resolver{Src: src}, set: set}
}

// BindWorldRuntime binds WORLD-RUNTIME-V1.
func BindWorldRuntime(src Source) (WorldRuntime, error) {
	p := newParamReader(src, WorldRuntimeSet)
	out := WorldRuntime{
		TickHz:           p.int("world_runtime.tick_hz"),
		SnapshotInterval: p.millis("world_runtime.snapshot_interval_ms"),
		AOIEnterRadius:   p.metres("world_runtime.aoi_enter_radius_m"),
		AOILeaveRadius:   p.metres("world_runtime.aoi_leave_radius_m"),
		ZoneQueueCap:     p.int("world_runtime.zone_queue_cap"),

		SpawnClearance:          p.metres("world_runtime.spawn_clearance_m"),
		SpawnSafeZoneMargin:     p.metres("world_runtime.spawn_safe_zone_margin_m"),
		SpawnMaxAttempts:        p.int("world_runtime.spawn_max_attempts"),
		DownlinkTickBudgetBytes: p.int("world_runtime.downlink_tick_budget_bytes"),

		AggroDecayPerSec: num.BPS(p.int("world_runtime.aggro_decay_per_s_bps")),
		AggroHysteresis:  num.BPS(p.int("world_runtime.aggro_hysteresis_bps")),
		ThreatHeal:       num.BPS(p.int("world_runtime.threat_heal_bps")),
		ThreatTaken:      num.BPS(p.int("world_runtime.threat_damage_taken_bps")),
		LeashReturn:      p.millis("world_runtime.leash_return_ms"),
		StuckDetect:      p.millis("world_runtime.stuck_detect_ms"),
		RepathInterval:   p.millis("world_runtime.repath_interval_ms"),
		AIDecisionBudget: p.int("world_runtime.ai_decision_budget_per_tick"),
		MobSpreadSlots:   p.int("world_runtime.mob_spread_slots"),
		MobSpreadRing:    num.BPS(p.int("world_runtime.mob_spread_ring_bps")),

		BodyRadius:        p.metres("world_runtime.body_radius_m"),
		BodyRadiusMonster: p.metres("world_runtime.body_radius_monster_m"),
	}
	bindFeel(p, &out)
	bindHPRegen(p, &out)
	out.ClaimResyncDrops = p.int("world_runtime.claim_resync_drops")
	out.ClaimResyncAfter = p.millis("world_runtime.claim_resync_ms")
	if err := p.done(); err != nil {
		return WorldRuntime{}, err
	}
	if err := checkFeel(out); err != nil {
		return WorldRuntime{}, err
	}
	if err := checkHPRegen(out); err != nil {
		return WorldRuntime{}, err
	}
	if out.ClaimResyncDrops < 1 || out.ClaimResyncAfter < 1 {
		return WorldRuntime{}, fmt.Errorf("bind %s: claim resend after %d drops or %d ms, both at least 1", WorldRuntimeSet, out.ClaimResyncDrops, out.ClaimResyncAfter)
	}
	if out.TickHz < 1 || out.ZoneQueueCap < 1 || out.AOILeaveRadius < out.AOIEnterRadius {
		return WorldRuntime{}, fmt.Errorf("bind %s: tick_hz %d, AOI radii %d..%d mm", WorldRuntimeSet, out.TickHz, out.AOIEnterRadius, out.AOILeaveRadius)
	}
	if out.LeashReturn < 1 || out.StuckDetect < 1 || out.RepathInterval < 1 || out.AIDecisionBudget < 1 ||
		out.AggroDecayPerSec > 10000 || out.AggroHysteresis > 10000 || !out.ThreatHeal.IsProbability() || !out.ThreatTaken.IsProbability() {
		return WorldRuntime{}, fmt.Errorf("bind %s: monster AI parameters out of range: %+v", WorldRuntimeSet, out)
	}
	if out.MobSpreadSlots < 1 || out.MobSpreadSlots > 64 || out.MobSpreadRing < 1 || out.MobSpreadRing > 10000 {
		return WorldRuntime{}, fmt.Errorf("bind %s: mob spread slots %d (1..64), ring %d bps (1..10000)", WorldRuntimeSet, out.MobSpreadSlots, out.MobSpreadRing)
	}
	if out.BodyRadius <= 0 || out.BodyRadiusMonster <= 0 {
		return WorldRuntime{}, fmt.Errorf("bind %s: body radii %d / %d mm must be positive", WorldRuntimeSet, out.BodyRadius, out.BodyRadiusMonster)
	}
	if out.SpawnMaxAttempts < 1 || out.DownlinkTickBudgetBytes < 1 || out.SpawnClearance < 0 || out.SpawnSafeZoneMargin < 0 {
		return WorldRuntime{}, fmt.Errorf("bind %s: spawn attempts %d, clearance %d mm, safe zone margin %d mm, downlink budget %d bytes",
			WorldRuntimeSet, out.SpawnMaxAttempts, out.SpawnClearance, out.SpawnSafeZoneMargin, out.DownlinkTickBudgetBytes)
	}
	return out, nil
}

// bindFeel reads the feel and dev tuning keys of WORLD-RUNTIME-V1 (P1-S07).
func bindFeel(p *paramReader, out *WorldRuntime) {
	out.CastInputBuffer = p.millis("world_runtime.cast_input_buffer_ms")
	out.DevDownlinkTickBudgetBytes = p.int("world_runtime.dev_downlink_tick_budget_bytes")
	out.GMSpawnMaxCount = p.int("world_runtime.gm_spawn_max_count")
	out.GMSpawnAliveMax = p.int("world_runtime.gm_spawn_tuning_alive_max")
	out.GMRespawnScaleMin = num.RatioFP(p.int("world_runtime.gm_spawn_tuning_respawn_scale_min_ratio_fp"))
	out.GMRespawnScaleMax = num.RatioFP(p.int("world_runtime.gm_spawn_tuning_respawn_scale_max_ratio_fp"))
}

func checkFeel(out WorldRuntime) error {
	if out.CastInputBuffer < 0 || out.DevDownlinkTickBudgetBytes < 1 || out.GMSpawnMaxCount < 1 || out.GMSpawnAliveMax < 1 ||
		out.GMRespawnScaleMin < 1 || out.GMRespawnScaleMax < out.GMRespawnScaleMin {
		return fmt.Errorf("bind %s: feel and dev tuning out of range: buffer %d ms, dev budget %d bytes, GM spawn %d, alive %d, respawn scale %d..%d",
			WorldRuntimeSet, out.CastInputBuffer, out.DevDownlinkTickBudgetBytes, out.GMSpawnMaxCount, out.GMSpawnAliveMax,
			out.GMRespawnScaleMin, out.GMRespawnScaleMax)
	}
	return nil
}

// bindHPRegen reads the out-of-combat HP recovery keys of WORLD-RUNTIME-V1
// (DEC-2026-169).
func bindHPRegen(p *paramReader, out *WorldRuntime) {
	out.HPRegenDelay = p.millis("world_runtime.hp_regen_delay_ms")
	out.HPRegenInterval = p.millis("world_runtime.hp_regen_interval_ms")
	out.HPRegenField = num.BPS(p.int("world_runtime.hp_regen_per_s_bps"))
	out.HPRegenSafeZone = num.BPS(p.int("world_runtime.hp_regen_safe_zone_per_s_bps"))
	out.HPRegenLowRealmBonus = num.BPS(p.int("world_runtime.hp_regen_low_realm_bonus_per_s_bps"))
	out.HPRegenLowRealmMaxNode = p.int("world_runtime.hp_regen_low_realm_max_node")
}

func checkHPRegen(out WorldRuntime) error {
	if out.HPRegenDelay < 0 || out.HPRegenInterval < 1 || !bpsRate(out.HPRegenField) || !bpsRate(out.HPRegenSafeZone) {
		return fmt.Errorf("bind %s: HP regeneration out of range: delay %d ms, interval %d ms, field %d bps, safe zone %d bps (0..%d)",
			WorldRuntimeSet, out.HPRegenDelay, out.HPRegenInterval, out.HPRegenField, out.HPRegenSafeZone, num.BPSScale)
	}
	if !bpsRate(out.HPRegenLowRealmBonus) || out.HPRegenLowRealmMaxNode < 0 {
		return fmt.Errorf("bind %s: low realm HP regeneration out of range: bonus %d bps (0..%d), max node %d (at least 0)",
			WorldRuntimeSet, out.HPRegenLowRealmBonus, num.BPSScale, out.HPRegenLowRealmMaxNode)
	}
	return nil
}

func bpsRate(v num.BPS) bool { return v >= 0 && v <= num.BPSScale }

// BindWorldNet binds WORLD-NET-V1.
func BindWorldNet(src Source) (WorldNet, error) {
	p := newParamReader(src, WorldNetSet)
	out := WorldNet{
		HeartbeatInterval:  p.millis("net.heartbeat_interval_ms"),
		DisconnectTimeout:  p.millis("net.disconnect_timeout_ms"),
		MaxFrameBytes:      p.int("net.ws_max_frame_bytes"),
		ReconnectBaseDelay: p.millis("net.reconnect_base_delay_ms"),
		ReconnectMaxDelay:  p.millis("net.reconnect_max_delay_ms"),
		ReconnectMaxTries:  p.int("net.reconnect_max_attempts"),
		ReconnectJitter:    num.RatioFP(p.int("net.reconnect_jitter_bps")),
		ReconnectHandshake: p.millis("net.reconnect_handshake_timeout_ms"),
		MaxMessagesPerSec:  p.int("net.ws_max_msgs_per_s"),
		RequestTimeout:     p.millis("net.request_timeout_ms"),
	}
	if err := p.done(); err != nil {
		return WorldNet{}, err
	}
	if out.RequestTimeout < 1 || out.RequestTimeout >= out.DisconnectTimeout {
		return WorldNet{}, fmt.Errorf("bind %s: net.request_timeout_ms %d must be in [1, net.disconnect_timeout_ms %d) (DEC-2026-116)",
			WorldNetSet, out.RequestTimeout, out.DisconnectTimeout)
	}
	return out, nil
}

// BindAuthRate binds ACCOUNT-AUTH-RATE-V1.
func BindAuthRate(src Source) (AuthRate, error) {
	p := newParamReader(src, AuthRateSet)
	out := AuthRate{
		AccountFailWindow: p.millis("account.fail_window_ms"),
		AccountFailCount:  p.int("account.fail_count"),
		AccountLockout:    p.millis("account.lockout_ms"),
		Device: RateDimension{Window: p.millis("device.rate_window_ms"), Count: p.int("device.rate_count"),
			Burst: p.int("device.burst_count")},
		IP: RateDimension{Window: p.millis("ip.rate_window_ms"), Count: p.int("ip.rate_count"),
			Burst: p.int("ip.burst_count")},
		IPRegisterWindow: p.millis("ip.register_window_ms"),
		IPRegisterCount:  p.int("ip.register_count"),
	}
	if err := p.done(); err != nil {
		return AuthRate{}, err
	}
	return out, nil
}

// BindAntiCheat binds govern/anti_cheat_rules.
func BindAntiCheat(src Source) (AntiCheat, error) {
	row, err := oneRow(src, AntiCheatTable)
	if err != nil {
		return AntiCheat{}, err
	}
	rd := &rowReader{res: Resolver{Src: src}, row: row}
	pc := asMap(row["path_check"])
	out := AntiCheat{
		MoveSpeedSourceRef:  rd.str("move_speed_source_ref"),
		MoveTolerance:       num.RatioFP(intOf(row, "move_tolerance_ratio_fp")),
		MoveBucketWindow:    num.Millis(intOf(row, "move_bucket_window_ms")),
		MoveBucketSlack:     rowMetres(rd, row["move_bucket_slack_m"], "move_bucket_slack_m"),
		LagThreshold:        num.Millis(intOf(row, "lag_threshold_ms")),
		PathGrid:            rowMetres(rd, pc["grid_m"], "path_check.grid_m"),
		CrossLayerLinksOnly: pc["cross_layer_via_links_only"] == true,
		PathSlideTolerance:  rowMetres(rd, pc["slide_tolerance_m"], "path_check.slide_tolerance_m"),
		PathSlideMaxSteps:   intOf(pc, "slide_max_steps"),
		PathSlideDetour:     rowMetres(rd, pc["slide_detour_m"], "path_check.slide_detour_m"),
		PathMaxPoints:       intOf(row, "path_max_points"),
		DashSlack:           rowMetres(rd, row["dash_slack_m"], "dash_slack_m"),
		ClientCorrection:    rowMetres(rd, row["client_correction_m"], "client_correction_m"),
		SignalModelVersion:  intOf(row, "signal_model_version"),
	}
	for _, w := range rd.list("speed_windows") {
		wm := asMap(w)
		out.SpeedWindows = append(out.SpeedWindows, SpeedWindow{
			Window: num.Millis(intOf(wm, "window_ms")), RejectCount: intOf(wm, "reject_count"), Action: asString(wm["action"])})
	}
	for _, b := range rd.list("rate_buckets") {
		bm := asMap(b)
		out.RateBuckets = append(out.RateBuckets, RateBucket{CommandClass: asString(bm["command_class"]),
			RatePerSec: intOf(bm, "rate_per_s"), Burst: intOf(bm, "burst"), Action: asString(bm["action"])})
	}
	if rv := asMap(rd.at("rate_violation_window")); rv != nil {
		out.RateViolation = SpeedWindow{Window: num.Millis(intOf(rv, "window_ms")), RejectCount: intOf(rv, "count"),
			Action: asString(rv["action"])}
	}
	if rd.err != nil {
		return AntiCheat{}, fmt.Errorf("bind %s: %w", AntiCheatTable, rd.err)
	}
	if len(out.SpeedWindows) == 0 || len(out.RateBuckets) == 0 || out.PathMaxPoints < 1 {
		return AntiCheat{}, errors.New("bind " + AntiCheatTable + ": speed_windows and rate_buckets must not be empty, path_max_points at least 1")
	}
	return out, nil
}

func rowMetres(rd *rowReader, v any, name string) num.Millimetres {
	mm, err := metresToMillimetres(v)
	if err != nil {
		rd.fail(fmt.Errorf("%s: %w", name, err))
	}
	return num.Millimetres(mm)
}
