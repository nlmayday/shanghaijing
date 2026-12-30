package gmapi

import (
	"bufio"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

const charTarget = `{"target":{"characterId":"7001"}`

// commandCases are one valid request per debug command and the WorldDebugger
// method it must reach.
var commandCases = []struct {
	method string
	body   string
	req    func() proto.Message
}{
	{"SpawnMonster", `{"mapInstanceId":"range#7","templateId":"qh_fox","count":3,"position":{"xMm":1000,"yMm":2000},"scatterRadiusMm":500}`,
		func() proto.Message { return &pb.SpawnMonsterRequest{} }},
	{"PlaceDummy", `{"mapInstanceId":"range#7","position":{"xMm":1,"yMm":2},"hpMax":"100000","defense":"300"}`,
		func() proto.Message { return &pb.PlaceDummyRequest{} }},
	{"SetAttributes", charTarget + `,"overrides":[{"statId":"ATK_MAX","value":"5000"},{"statId":"CRIT_CHANCE","value":"2500"}]}`,
		func() proto.Message { return &pb.SetAttributesRequest{} }},
	{"Teleport", charTarget + `,"position":{"xMm":5000,"yMm":6000}}`, func() proto.Message { return &pb.TeleportRequest{} }},
	{"ClearCooldowns", charTarget + `}`, func() proto.Message { return &pb.ClearCooldownsRequest{} }},
	{"SetInvincible", `{"target":{"entity":{"mapInstanceId":"range#7","entityId":"21"}},"enabled":true}`,
		func() proto.Message { return &pb.SetInvincibleRequest{} }},
	{"UnlockSkills", charTarget + `,"unlockAll":true}`, func() proto.Message { return &pb.UnlockSkillsRequest{} }},
	{"SwitchManual", charTarget + `,"manualId":"jx_m2"}`, func() proto.Message { return &pb.SwitchManualRequest{} }},
	{"OpenRange", `{}`, func() proto.Message { return &pb.OpenRangeRequest{} }},
	{"CloseRange", `{"mapInstanceId":"range#7"}`, func() proto.Message { return &pb.CloseRangeRequest{} }},
	{"SetSpawnTuning", `{"mapInstanceId":"w01#1","poolId":"qingqiu_train_dev","aliveLimit":30,"respawnScaleRatioFp":5000}`,
		func() proto.Message { return &pb.SetSpawnTuningRequest{} }},
	{"DespawnEntity", `{"mapInstanceId":"w01#1","entityId":"11"}`, func() proto.Message { return &pb.DespawnEntityRequest{} }},
}

// P1-S07: SetSpawnTuning needs an instance and a pool; a formal build
// refuses it like every debug command.
func TestSetSpawnTuningChecks(t *testing.T) {
	for name, body := range map[string]string{
		"no instance": `{"poolId":"p","aliveLimit":3}`,
		"no pool":     `{"mapInstanceId":"w01#1","aliveLimit":3}`,
	} {
		f := newFixture(t)
		if rec := f.call("SetSpawnTuning", body); rec.Code != http.StatusBadRequest || len(f.world.snapshot()) != 0 {
			t.Errorf("%s: status %d, %d world calls", name, rec.Code, len(f.world.snapshot()))
		}
	}
	f := newFixture(t, func(c *DebugConfig) { c.Disabled = true })
	rec := f.call("SetSpawnTuning", `{"mapInstanceId":"w01#1","poolId":"p","aliveLimit":3}`)
	if rec.Code != http.StatusForbidden || errorCode(t, rec) != pb.ErrorCode_ERROR_CODE_GM_DEBUG_DISABLED {
		t.Errorf("formal build: status %d %s", rec.Code, rec.Body.String())
	}
}

// TestP1D07EveryCommandGoesToWorld: each command becomes exactly one call
// of the world's debug interface (which queues it on the map loop) with
// the decoded request and the GM session as caller; gmapi has no other way
// to touch the world.
func TestP1D07EveryCommandGoesToWorld(t *testing.T) {
	for _, c := range commandCases {
		t.Run(c.method, func(t *testing.T) {
			f := newFixture(t)
			rec := f.call(c.method, c.body)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			calls := f.world.snapshot()
			if len(calls) != 1 || calls[0].method != c.method {
				t.Fatalf("world calls = %+v, want one %s", calls, c.method)
			}
			want := c.req()
			if err := protojson.Unmarshal([]byte(c.body), want); err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(calls[0].req, want) {
				t.Errorf("world got %v, want %v", calls[0].req, want)
			}
			if calls[0].by != (port.GMCaller{SessionID: testSession, Operator: testOperator}) {
				t.Errorf("caller %+v", calls[0].by)
			}
		})
	}
}

func TestP1D07TeleportBlockedRejected(t *testing.T) {
	f := newFixture(t)
	f.world.err = port.Errorf(pb.ErrorCode_ERROR_CODE_GM_DESTINATION_BLOCKED, "inside a wall")
	rec := f.call("Teleport", charTarget+`,"position":{"xMm":1,"yMm":1}}`)
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != pb.ErrorCode_ERROR_CODE_GM_DESTINATION_BLOCKED {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	evs := f.tel.events()
	if len(evs) != 1 || fieldStr(evs[0], "result") != "REJECTED" ||
		fieldStr(evs[0], "reason_code") != "ERROR_CODE_GM_DESTINATION_BLOCKED" {
		t.Errorf("ops events %+v", evs)
	}
	// Without a position nothing reaches the world.
	f2 := newFixture(t)
	if rec := f2.call("Teleport", charTarget+`}`); rec.Code != http.StatusBadRequest || len(f2.world.snapshot()) != 0 {
		t.Errorf("teleport without position: status %d, calls %d", rec.Code, len(f2.world.snapshot()))
	}
}

func TestP1D07SetAttributesChecks(t *testing.T) {
	cases := []struct {
		name string
		body string
		want pb.ErrorCode
	}{
		{"unknown stat", `,"overrides":[{"statId":"LUCK","value":"1"}]}`, pb.ErrorCode_ERROR_CODE_GM_STAT_UNKNOWN},
		{"lower case stat", `,"overrides":[{"statId":"atk_max","value":"1"}]}`, pb.ErrorCode_ERROR_CODE_GM_STAT_UNKNOWN},
		{"negative", `,"overrides":[{"statId":"DEF","value":"-1"}]}`, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE},
		{"too large", `,"overrides":[{"statId":"HP_MAX","value":"1000000000001"}]}`, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE},
		{"duplicate", `,"overrides":[{"statId":"DEF","value":"1"},{"statId":"DEF","value":"2"}]}`, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			rec := f.call("SetAttributes", charTarget+c.body)
			if rec.Code != http.StatusBadRequest || errorCode(t, rec) != c.want {
				t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
			}
			if n := len(f.world.snapshot()); n != 0 {
				t.Errorf("%d world calls for a refused request", n)
			}
		})
	}
	f := newFixture(t)
	if rec := f.call("SetAttributes", charTarget+`,"overrides":[{"statId":"HP_MAX","value":"1000000000000"}]}`); rec.Code != http.StatusOK {
		t.Errorf("upper bound refused: %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.call("SetAttributes", charTarget+`,"replaceAll":true}`); rec.Code != http.StatusOK {
		t.Errorf("replace_all with no overrides refused: %d", rec.Code)
	}
}

// TestP1D07DebugStateEndsWithSession: unlock and manual switch are tied to
// the GM session (the caller handed to the world); when the session goes
// idle the world is told to drop that session's debug state, so nothing
// outlives it (DEC-2026-106①). A session with an open log stream stays.
func TestP1D07DebugStateEndsWithSession(t *testing.T) {
	f := newFixture(t)
	if rec := f.call("UnlockSkills", charTarget+`,"skillIds":["jx_s5"]}`); rec.Code != http.StatusOK {
		t.Fatalf("unlock: %d", rec.Code)
	}
	if rec := f.call("SwitchManual", charTarget+`,"manualId":"jx_m2"}`); rec.Code != http.StatusOK {
		t.Fatalf("switch: %d", rec.Code)
	}
	f.clk.Advance(idle - time.Second)
	f.srv.Sweep()
	if len(f.world.ended) != 0 {
		t.Fatalf("session ended before idle: %+v", f.world.ended)
	}
	f.clk.Advance(time.Second)
	f.srv.Sweep()
	want := port.GMCaller{SessionID: testSession, Operator: testOperator}
	if len(f.world.ended) != 1 || f.world.ended[0] != want {
		t.Fatalf("ended = %+v, want %+v", f.world.ended, want)
	}
	f.srv.Sweep()
	if len(f.world.ended) != 1 {
		t.Errorf("session ended twice")
	}
	ops := f.tel.events()
	last := ops[len(ops)-1]
	if fieldStr(last, "operation") != "EndSession" {
		t.Errorf("last ops event %+v", last)
	}
	for _, ev := range ops {
		if !ev.TestMarked {
			t.Errorf("ops event without test mark: %+v", ev)
		}
	}
}

func TestP1D07AuthAndSessionHeaders(t *testing.T) {
	f := newFixture(t)
	body := commandCases[0].body
	noKey := authed()
	delete(noKey, HeaderGMKey)
	wrong := authed()
	wrong[HeaderGMKey] = testGMKey + "x"
	for name, h := range map[string]map[string]string{"no key": noKey, "wrong key": wrong} {
		rec := f.do("SpawnMonster", body, h)
		if rec.Code != http.StatusUnauthorized || errorCode(t, rec) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
			t.Errorf("%s: status %d %s", name, rec.Code, rec.Body.String())
		}
	}
	noSess := authed()
	delete(noSess, HeaderSession)
	if rec := f.do("SpawnMonster", body, noSess); rec.Code != http.StatusBadRequest {
		t.Errorf("no session: status %d", rec.Code)
	}
	other := authed()
	other[HeaderOperator] = "someone-else"
	if rec := f.call("OpenRange", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("open: %d", rec.Code)
	}
	if rec := f.do("CloseRange", `{"mapInstanceId":"range#7"}`, other); rec.Code != http.StatusForbidden {
		t.Errorf("session reused by another operator: status %d", rec.Code)
	}
	if n := len(f.world.snapshot()); n != 1 {
		t.Errorf("world calls %d, want only the OpenRange", n)
	}
	if rec := f.call("NoSuchMethod", `{}`); rec.Code != http.StatusNotFound {
		t.Errorf("unknown method: status %d", rec.Code)
	}
}

func TestP1D07DisabledBuild(t *testing.T) {
	f := newFixture(t, func(c *DebugConfig) { c.Disabled = true })
	rec := f.call("UnlockSkills", charTarget+`,"unlockAll":true}`)
	if rec.Code != http.StatusForbidden || errorCode(t, rec) != pb.ErrorCode_ERROR_CODE_GM_DEBUG_DISABLED {
		t.Errorf("status %d %s", rec.Code, rec.Body.String())
	}
}

func TestP1D07ListenOnlyPrivate(t *testing.T) {
	for addr, ok := range map[string]bool{
		"127.0.0.1:9100": true, "[::1]:9100": true, "192.168" + ".1.20:9100": true, "10.0" + ".0.5:9100": true,
		"172.16" + ".3.4:9100": true, "localhost:9100": true, "[fd00::1]:9100": true,
		"0.0.0.0:9100": false, "[::]:9100": false, ":9100": false, "8.8.8.8:9100": false,
		"172.32.0.1:9100": false, "[2001:db8::1]:9100": false, "example.com:9100": false, "nonsense": false,
	} {
		if err := CheckListenAddr(addr); (err == nil) != ok {
			t.Errorf("CheckListenAddr(%q) = %v, want ok=%v", addr, err, ok)
		}
	}
	if ln, err := Listen("8.8.8.8:0"); err == nil {
		_ = ln.Close()
		t.Error("Listen on a public address succeeded")
	}
	ln, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen loopback: %v", err)
	}
	_ = ln.Close()
}

func TestP1D07KeyFromEnv(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	if _, err := KeyFromEnv(get); err == nil {
		t.Error("missing key accepted")
	}
	env[EnvKey] = "short"
	if _, err := KeyFromEnv(get); err == nil {
		t.Error("short key accepted")
	}
	env[EnvKey] = testGMKey
	if k, err := KeyFromEnv(get); err != nil || k != testGMKey {
		t.Errorf("KeyFromEnv = %q, %v", k, err)
	}
	if _, err := NewDebugServer(DebugConfig{Token: "short"}); err == nil {
		t.Error("server built with a short key")
	}
	raw, err := os.ReadFile("../../../.env.example")
	if err != nil || !strings.Contains(string(raw), EnvKey+"=") {
		t.Errorf(".env.example lacks %s (%v)", EnvKey, err)
	}
}

// TestP1D07OpsEventPerCall: every call, accepted or refused, writes one
// ops.action.executed with operation, target and result.
func TestP1D07OpsEventPerCall(t *testing.T) {
	f := newFixture(t)
	for _, c := range commandCases {
		f.call(c.method, c.body)
	}
	f.call("SetAttributes", charTarget+`,"overrides":[{"statId":"LUCK","value":"1"}]}`)
	evs := f.tel.events()
	if len(evs) != len(commandCases)+1 {
		t.Fatalf("%d ops events for %d calls", len(evs), len(commandCases)+1)
	}
	for i, c := range commandCases {
		ev := evs[i]
		if ev.Name != "ops.action.executed" || fieldStr(ev, "operation") != c.method || fieldStr(ev, "result") != "SUCCESS" ||
			fieldStr(ev, "operator") != testOperator || fieldStr(ev, "request") == "" {
			t.Errorf("%s: event %+v", c.method, ev)
		}
	}
	if got := fieldStr(evs[2], "target"); got != "character:7001" {
		t.Errorf("SetAttributes target %q", got)
	}
	if got := fieldStr(evs[5], "target"); got != "entity:range#7/21" {
		t.Errorf("SetInvincible target %q", got)
	}
	if last := evs[len(evs)-1]; fieldStr(last, "result") != "REJECTED" || fieldStr(last, "reason_code") != "ERROR_CODE_GM_STAT_UNKNOWN" {
		t.Errorf("refused call event %+v", last)
	}
}

func logEntry(id, src uint64, atMs, dmg int64) *pb.CombatLogEntry {
	return &pb.CombatLogEntry{EventId: id, RootEventId: id, Tick: id, AtUnixMs: atMs, SourceEntityId: src, TargetEntityId: 21,
		SkillId: "jx_s1", AttackSample: 1200, CoefficientFp: 15000, Critical: id%2 == 0, CritMultiplierFp: 15000,
		DefenseMultiplierFp: 8000, Steps: []*pb.CombatLogStep{{Stage: "damage_bonus", FactorFp: 11000, ValueAfter: 1.5}},
		ShieldAbsorbed: 10, HpDamage: dmg, FormulaVersion: "f1", ConfigHash: "h", Seed: 9, TestMarked: true}
}

// TestP1D07CombatLogStream: the stream carries every detail field, one
// protojson line per batch, and passes the filters to the world.
func TestP1D07CombatLogStream(t *testing.T) {
	f := newFixture(t)
	f.world.log = [][]*pb.CombatLogEntry{{logEntry(1, 31, 1000, 100)}, {logEntry(2, 31, 1500, 200), logEntry(3, 32, 1600, 50)}}
	body := `{"mapInstanceId":"range#7","filters":[{"characterId":"7001"}]}`
	rec := f.call("SubscribeCombatLog", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var got []*pb.CombatLogEntry
	sc := bufio.NewScanner(strings.NewReader(rec.Body.String()))
	lines := 0
	for sc.Scan() {
		var r pb.SubscribeCombatLogResponse
		if err := protojson.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("line %q: %v", sc.Text(), err)
		}
		got = append(got, r.GetEntries()...)
		lines++
	}
	if lines != 2 || len(got) != 3 {
		t.Fatalf("lines %d entries %d", lines, len(got))
	}
	want0 := append(append([]*pb.CombatLogEntry(nil), f.world.log[0]...), f.world.log[1]...)
	for i, e := range got {
		if !proto.Equal(e, want0[i]) {
			t.Errorf("entry %d = %v, want %v", i, e, want0[i])
		}
	}
	calls := f.world.snapshot()
	var want pb.SubscribeCombatLogRequest
	_ = protojson.Unmarshal([]byte(body), &want)
	if len(calls) != 1 || !proto.Equal(calls[0].req, &want) {
		t.Errorf("world calls %+v", calls)
	}
}

// TestP1D07DamagePerSecond: the sum over a window equals the log entries
// of that source in the window added one by one; per-second buckets add up
// to the total.
func TestP1D07DamagePerSecond(t *testing.T) {
	f := newFixture(t)
	f.world.resolve["7001"] = 31
	f.world.log = [][]*pb.CombatLogEntry{{
		logEntry(1, 31, 999, 1000),  // before the window
		logEntry(2, 31, 1000, 120),  // in
		logEntry(3, 32, 1100, 9999), // other source
		logEntry(4, 31, 1999, 80),   // in, first second
		logEntry(5, 31, 2000, 300),  // in, second second
		logEntry(6, 31, 3499, 7),    // in, last partial bucket
		logEntry(7, 31, 3500, 5000), // end is exclusive
	}, {logEntry(5, 31, 2000, 300)}} // a duplicate delivery counts once
	if rec := f.call("SubscribeCombatLog", `{"mapInstanceId":"range#7"}`); rec.Code != http.StatusOK {
		t.Fatalf("subscribe %d", rec.Code)
	}
	rec := f.call("GetDamagePerSecond", `{"source":{"characterId":"7001"},"windowStartUnixMs":"1000","windowEndUnixMs":"3500"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("dps %d %s", rec.Code, rec.Body.String())
	}
	var r pb.GetDamagePerSecondResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	const total = 120 + 80 + 300 + 7
	if r.GetTotalHpDamage() != total || r.GetHitCount() != 4 || r.GetWindowMs() != 2500 {
		t.Errorf("response %v", &r)
	}
	if want := int64(total) * 1000 * 1_000_000 / 2500; r.GetDamagePerSecondMicro() != want {
		t.Errorf("dps micro %d, want %d", r.GetDamagePerSecondMicro(), want)
	}
	buckets := r.GetPerSecondHpDamage()
	var sum int64
	for _, b := range buckets {
		sum += b
	}
	if len(buckets) != 3 || buckets[0] != 200 || buckets[1] != 300 || buckets[2] != 7 || sum != total {
		t.Errorf("buckets %v", buckets)
	}
	entity := f.call("GetDamagePerSecond", `{"source":{"entity":{"mapInstanceId":"range#7","entityId":"32"}},"windowStartUnixMs":"1000","windowEndUnixMs":"3500"}`)
	var re pb.GetDamagePerSecondResponse
	_ = protojson.Unmarshal(entity.Body.Bytes(), &re)
	if re.GetTotalHpDamage() != 9999 {
		t.Errorf("entity source total %d", re.GetTotalHpDamage())
	}
	if rec := f.call("GetDamagePerSecond", `{"source":{"characterId":"7001"},"windowStartUnixMs":"3500","windowEndUnixMs":"3500"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("empty window: status %d", rec.Code)
	}
}

func fieldStr(ev telemetry.Event, k string) string {
	for _, f := range ev.Fields {
		if f.Key == k {
			return f.Str
		}
	}
	return ""
}
