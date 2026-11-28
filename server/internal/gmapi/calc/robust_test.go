package calc

import (
	"bytes"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// fuzzSeeds are valid request bodies the mutator starts from.
func fuzzSeeds(t testing.TB) [][]byte {
	reqs := []proto.Message{
		standardDamage("PVE"),
		&pb.CalcHealShieldRequest{SceneType: "PVP", TargetMaxHp: 10000, Heal: &pb.HealInput{CoefficientFp: 20000, TargetMissingHp: 50}, Shield: &pb.ShieldInput{MaxHpRatioBps: 100}, Lifesteal: &pb.LifestealInput{ActualHpLoss: 10, LifestealBps: 100}, RecoveryEvents: []*pb.RecoveryEvent{{Kind: pb.RecoveryKind_RECOVERY_KIND_HEAL, AmountMaxHpBps: 100}}},
		&pb.CalcControlDurationRequest{DrGroup: "HARD", BaseDurationMs: 1200, TenacityBps: 2000, ApplyOffsetsMs: []int64{0, 1, 2}},
		&pb.GetJobRequest{JobId: "x"},
	}
	out := make([][]byte, len(reqs))
	for i, r := range reqs {
		b, err := protojson.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = b
	}
	return out
}

var fuzzMethods = []string{"CalcDamage", "CalcHealShield", "CalcControlDuration", "GetJob", "GetConfigStatus", "GetCatalog",
	"CalcAttributePanel", "CalcSkillCost", "GenerateEquipment", "CalcProductionCost", "CalcSoul", "SimulateLoot",
	"CalcMatchDuration", "QueryCombatMatrix", "CalcGrowthTime", "CalcGraduationCycle", "CalcRewardLedger", "CalcRisk",
	"RecomputeWithOverrides", "ListReviewItems"}

var fuzzTokens = []string{`{`, `}`, `[`, `]`, `"`, `:`, `,`, `null`, `true`, `-1`, `1e309`, `9223372036854775808`,
	`"ctx"`, `{"seed":"18446744073709551615"}`, `"attacker"`, `"attackMin"`, `"applyOffsetsMs"`, `[-9223372036854775808]`,
	`"sceneType"`, `"PVE"`, `"\u0000"`, `"recoveryEvents"`, `{"kind":"RECOVERY_KIND_HEAL","amountMaxHpBps":2147483647}`,
	`"baseDurationMs"`, `"9223372036854775807"`, `"tenacityBps"`, `-2147483648`, `"target"`, `{"k":"-5"}`, `"overrides"`}

func mutate(r *rand.Rand, seed []byte) []byte {
	b := append([]byte(nil), seed...)
	for n := r.IntN(4) + 1; n > 0; n-- {
		switch r.IntN(4) {
		case 0: // flip a byte
			if len(b) > 0 {
				b[r.IntN(len(b))] = byte(r.IntN(256))
			}
		case 1: // insert a token
			at := r.IntN(len(b) + 1)
			tok := fuzzTokens[r.IntN(len(fuzzTokens))]
			b = append(b[:at], append([]byte(tok), b[at:]...)...)
		case 2: // cut
			if len(b) > 1 {
				i := r.IntN(len(b))
				j := i + r.IntN(len(b)-i)
				b = append(b[:i], b[j:]...)
			}
		default: // random bytes
			junk := make([]byte, r.IntN(16))
			for i := range junk {
				junk[i] = byte(r.IntN(256))
			}
			b = append(b, junk...)
		}
	}
	return b
}

// 十万个随机请求体: every reply is 200 or an ErrorReply with a 4xx/5xx
// status, never a panic or an INTERNAL from bad input (P0-D15 测试先行第 4 条).
func TestFuzzHundredThousandBodies(t *testing.T) {
	n := 100000
	if testing.Short() {
		n = 5000
	}
	s := newTestServer(t)
	seeds := fuzzSeeds(t)
	r := rand.New(rand.NewPCG(20261128, 15))
	for i := 0; i < n; i++ {
		method := fuzzMethods[r.IntN(len(fuzzMethods))]
		body := mutate(r, seeds[r.IntN(len(seeds))])
		req := httptest.NewRequest(http.MethodPost, "/shj.v1.CalcService/"+method, bytes.NewReader(body))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code == http.StatusOK {
			continue
		}
		var er pb.ErrorReply
		if err := unmarshalReply(w.Body.Bytes(), &er); err != nil {
			t.Fatalf("%s %q: status %d body %q is not an ErrorReply", method, body, w.Code, w.Body.String())
		}
		if er.GetCode() == pb.ErrorCode_ERROR_CODE_INTERNAL || er.GetCode() == pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
			t.Fatalf("%s %q: %v", method, body, &er)
		}
	}
}

// FuzzHandler is the same property for `go test -fuzz`.
func FuzzHandler(f *testing.F) {
	for _, b := range fuzzSeeds(f) {
		f.Add("CalcDamage", b)
	}
	s := newTestServer(f)
	f.Fuzz(func(t *testing.T, method string, body []byte) {
		req := httptest.NewRequest(http.MethodPost, "/shj.v1.CalcService/x", bytes.NewReader(body))
		req.URL.Path = "/shj.v1.CalcService/" + method
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			var er pb.ErrorReply
			if err := unmarshalReply(w.Body.Bytes(), &er); err != nil || er.GetCode() == pb.ErrorCode_ERROR_CODE_INTERNAL {
				t.Fatalf("status %d body %q", w.Code, w.Body.String())
			}
		}
	})
}

// 五十个并发请求的结果与串行一致（-race）.
func TestFiftyConcurrentMatchSerial(t *testing.T) {
	s := newTestServer(t)
	type job struct {
		method string
		body   []byte
	}
	seeds := fuzzSeeds(t)
	jobs := make([]job, 50)
	for i := range jobs {
		k := i % 3
		jobs[i] = job{[]string{"CalcDamage", "CalcHealShield", "CalcControlDuration"}[k], seeds[k]}
	}
	serial := make([]string, len(jobs))
	for i, j := range jobs {
		serial[i] = stripRequestID(t, doRaw(s, j.method, j.body))
	}
	parallel := make([]string, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			parallel[i] = stripRequestID(t, doRaw(s, j.method, j.body))
		}()
	}
	wg.Wait()
	for i := range jobs {
		if serial[i] != parallel[i] {
			t.Fatalf("request %d differs:\nserial   %s\nparallel %s", i, serial[i], parallel[i])
		}
	}
}

func doRaw(h http.Handler, method string, body []byte) []byte {
	req := httptest.NewRequest(http.MethodPost, "/shj.v1.CalcService/"+method, bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w.Body.Bytes()
}

// stripRequestID drops meta.requestId, the only field that differs per call.
func stripRequestID(t testing.TB, body []byte) string {
	t.Helper()
	m := map[string]any{}
	if err := jsonUnmarshal(body, &m); err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	if meta, ok := m["meta"].(map[string]any); ok {
		delete(meta, "requestId")
	}
	out, err := jsonMarshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
