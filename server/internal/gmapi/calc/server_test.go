package calc

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
)

func standardDamage(scene string) *pb.CalcDamageRequest {
	return &pb.CalcDamageRequest{
		Ctx:       &pb.CalcContext{Seed: 7},
		SceneType: scene,
		Attacker:  &pb.DamageAttacker{AttackMin: 100, AttackMax: 100, CritMultBps: 15000},
		Target:    &pb.DamageTarget{Defense: 60, K: i64(100)},
		Skill:     &pb.DamageSkill{CoefficientFp: 15000, FlatDamage: 20},
	}
}

// Every response carries CalcMeta: config hash, formula version, seed, RNG
// version and request ID (P0-D15 测试先行第 2 条).
func TestResponseCarriesMeta(t *testing.T) {
	s := newTestServer(t)
	var resp pb.CalcDamageResponse
	mustOK(t)(doCall(t, s, "CalcDamage", standardDamage("PVE"), &resp))
	m := resp.GetMeta()
	if m.GetConfigHash() != fixtureHash || m.GetConfigVersion() != "dev-"+fixtureHash[:12] {
		t.Fatalf("meta config identity %+v", m)
	}
	if m.GetSeed() != 7 || m.GetRngVersion() == "" || !strings.Contains(m.GetRngVersion(), rng.Algorithm) {
		t.Fatalf("meta seed/rng %+v", m)
	}
	if m.GetFormulaVersion() == "" || len(m.GetComponents()) == 0 || m.GetComponents()[0].GetName() != "combat" {
		t.Fatalf("meta formula %+v", m)
	}
	if m.GetRequestId() == "" {
		t.Fatal("meta without request id")
	}
	var st pb.GetConfigStatusResponse
	mustOK(t)(doCall(t, s, "GetConfigStatus", &pb.GetConfigStatusRequest{}, &st))
	if st.GetMeta().GetConfigHash() != fixtureHash {
		t.Fatalf("status meta %+v", st.GetMeta())
	}
}

// Seed 0 means the server picks one and reports it.
func TestSeedZeroIsChosenAndReported(t *testing.T) {
	s := newTestServer(t)
	req := standardDamage("PVE")
	req.Ctx.Seed = 0
	var resp pb.CalcDamageResponse
	mustOK(t)(doCall(t, s, "CalcDamage", req, &resp))
	if resp.GetMeta().GetSeed() == 0 {
		t.Fatal("server did not choose a seed")
	}
}

func TestRequestIDFromHeaderIsKept(t *testing.T) {
	s := newTestServer(t)
	r := httptest.NewRequest(http.MethodPost, "/shj.v1.CalcService/GetConfigStatus", strings.NewReader("{}"))
	r.Header.Set("X-Request-Id", "abc-123")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"requestId":"abc-123"`) || w.Header().Get("X-Request-Id") != "abc-123" {
		t.Fatalf("status %d body %s header %q", w.Code, w.Body.String(), w.Header().Get("X-Request-Id"))
	}
}

func TestExpectConfigHashMismatch(t *testing.T) {
	s := newTestServer(t)
	req := standardDamage("PVE")
	req.Ctx.ExpectConfigHash = strings.Repeat("f", 64)
	code, er := doCall(t, s, "CalcDamage", req, &pb.CalcDamageResponse{})
	if code != http.StatusBadRequest || er.GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("status %d %v", code, er)
	}
}

func TestRouting(t *testing.T) {
	s := newTestServer(t)
	cases := []struct {
		method, path, body string
		status             int
		code               pb.ErrorCode
	}{
		{http.MethodGet, "/shj.v1.CalcService/CalcDamage", "", http.StatusMethodNotAllowed, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
		{http.MethodPost, "/shj.v1.CalcService/NoSuchMethod", "{}", http.StatusNotFound, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED},
		{http.MethodPost, "/other/CalcDamage", "{}", http.StatusNotFound, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED},
		{http.MethodPost, "/shj.v1.CalcService/CalcDamage", "{not json", http.StatusBadRequest, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
		{http.MethodPost, "/shj.v1.CalcService/CalcDamage", `{"unknownField":1}`, http.StatusBadRequest, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
		{http.MethodPost, "/shj.v1.CalcService/CalcDamage", strings.Repeat(" ", maxBodyBytes+1), http.StatusRequestEntityTooLarge, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
	}
	for _, c := range cases {
		r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		var er pb.ErrorReply
		if w.Code != c.status {
			t.Errorf("%s %s: status %d, want %d (%s)", c.method, c.path, w.Code, c.status, w.Body.String())
			continue
		}
		if err := unmarshalReply(w.Body.Bytes(), &er); err != nil || er.GetCode() != c.code {
			t.Errorf("%s %s: reply %s (%v), want %s", c.method, c.path, w.Body.String(), err, c.code)
		}
	}
}

// Interfaces that wait for shj-sim answer NOT_IMPLEMENTED and name the task.
func TestSimulationInterfacesWaitForTheirTasks(t *testing.T) {
	s := newTestServer(t)
	for method, task := range map[string]string{
		"CalcMatchDuration":      "P0-D11",
		"QueryCombatMatrix":      "P0-D11",
		"CalcGrowthTime":         "P0-D12",
		"CalcGraduationCycle":    "P0-D14",
		"RecomputeWithOverrides": "P0-D14",
		"ListReviewItems":        "P0-D12",
	} {
		code, er := post(t, s, method, []byte(`{}`), nil)
		if code != http.StatusNotImplemented || er.GetCode() != pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED || !strings.Contains(er.GetDetail(), task) {
			t.Errorf("%s: status %d reply %v, want 501 naming %s", method, code, er, task)
		}
	}
}

// An unbound formula package answers NOT_IMPLEMENTED naming the missing table.
func TestUnboundPackageNamesTheTable(t *testing.T) {
	s := newTestServer(t)
	code, er := post(t, s, "CalcRewardLedger", []byte(`{"realmId":"lianqi"}`), nil)
	if code != http.StatusNotImplemented || !strings.Contains(er.GetDetail(), "fixture/none") {
		t.Fatalf("status %d reply %v", code, er)
	}
}

// The access log records request ID, config hash, method and status.
func TestAccessLog(t *testing.T) {
	var buf bytes.Buffer
	s := New(Config{
		Envs:   fixtureEnvs{fixtureEnv(t)},
		Clock:  clock.NewFake(time.Date(2026, 11, 28, 4, 0, 0, 0, time.UTC)),
		Logger: log.New(&buf, slog.LevelInfo),
	})
	mustOK(t)(doCall(t, s, "CalcDamage", standardDamage("PVE"), &pb.CalcDamageResponse{}))
	post(t, s, "CalcDamage", []byte("{bad"), nil)
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 access log lines, got %d: %s", len(lines), buf.String())
	}
	for i, want := range []int{200, 400} {
		var rec map[string]any
		if err := json.Unmarshal([]byte(lines[i]), &rec); err != nil {
			t.Fatalf("line %d not JSON: %v", i, err)
		}
		if rec["request_id"] == "" || rec["request_id"] == nil || rec["config_hash"] != fixtureHash || rec["rpc"] != "CalcDamage" || rec["status"] != float64(want) {
			t.Fatalf("line %d = %v", i, rec)
		}
	}
}
