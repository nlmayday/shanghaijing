package gmapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// call is one WorldDebugger call the fake world received.
type call struct {
	method string
	by     port.GMCaller
	req    proto.Message
}

// fakeWorld is the test double of world.Service: it records every debug
// command instead of queueing it on a map loop.
type fakeWorld struct {
	mu      sync.Mutex
	calls   []call
	err     error
	ended   []port.GMCaller
	log     [][]*pb.CombatLogEntry
	resolve map[string]uint64 // character ID -> entity ID
}

func (f *fakeWorld) record(method string, by port.GMCaller, req proto.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call{method, by, req})
	return f.err
}

func (f *fakeWorld) snapshot() []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]call(nil), f.calls...)
}

func (f *fakeWorld) SpawnMonster(_ context.Context, by port.GMCaller, r *pb.SpawnMonsterRequest) (*pb.SpawnMonsterResponse, error) {
	if err := f.record("SpawnMonster", by, r); err != nil {
		return nil, err
	}
	return &pb.SpawnMonsterResponse{EntityIds: []uint64{11, 12}}, nil
}

func (f *fakeWorld) DespawnEntity(_ context.Context, by port.GMCaller, r *pb.DespawnEntityRequest) (*pb.DespawnEntityResponse, error) {
	if err := f.record("DespawnEntity", by, r); err != nil {
		return nil, err
	}
	return &pb.DespawnEntityResponse{EntityId: r.GetEntityId(), TemplateId: "m101"}, nil
}

func (f *fakeWorld) PlaceDummy(_ context.Context, by port.GMCaller, r *pb.PlaceDummyRequest) (*pb.PlaceDummyResponse, error) {
	if err := f.record("PlaceDummy", by, r); err != nil {
		return nil, err
	}
	return &pb.PlaceDummyResponse{EntityId: 21}, nil
}

func (f *fakeWorld) SetAttributes(_ context.Context, by port.GMCaller, r *pb.SetAttributesRequest) (*pb.SetAttributesResponse, error) {
	if err := f.record("SetAttributes", by, r); err != nil {
		return nil, err
	}
	return &pb.SetAttributesResponse{Stats: r.GetOverrides(), PanelVersion: 3}, nil
}

func (f *fakeWorld) Teleport(_ context.Context, by port.GMCaller, r *pb.TeleportRequest) (*pb.TeleportResponse, error) {
	if err := f.record("Teleport", by, r); err != nil {
		return nil, err
	}
	return &pb.TeleportResponse{MapInstanceId: "w01#1", Position: r.GetPosition()}, nil
}

func (f *fakeWorld) ClearCooldowns(_ context.Context, by port.GMCaller, r *pb.ClearCooldownsRequest) (*pb.ClearCooldownsResponse, error) {
	if err := f.record("ClearCooldowns", by, r); err != nil {
		return nil, err
	}
	return &pb.ClearCooldownsResponse{}, nil
}

func (f *fakeWorld) SetInvincible(_ context.Context, by port.GMCaller, r *pb.SetInvincibleRequest) (*pb.SetInvincibleResponse, error) {
	if err := f.record("SetInvincible", by, r); err != nil {
		return nil, err
	}
	return &pb.SetInvincibleResponse{Enabled: r.GetEnabled()}, nil
}

func (f *fakeWorld) UnlockSkills(_ context.Context, by port.GMCaller, r *pb.UnlockSkillsRequest) (*pb.UnlockSkillsResponse, error) {
	if err := f.record("UnlockSkills", by, r); err != nil {
		return nil, err
	}
	return &pb.UnlockSkillsResponse{UnlockedSkillIds: []string{"jx_s1", "jx_s2"}}, nil
}

func (f *fakeWorld) SwitchManual(_ context.Context, by port.GMCaller, r *pb.SwitchManualRequest) (*pb.SwitchManualResponse, error) {
	if err := f.record("SwitchManual", by, r); err != nil {
		return nil, err
	}
	return &pb.SwitchManualResponse{ManualId: r.GetManualId()}, nil
}

func (f *fakeWorld) OpenRange(_ context.Context, by port.GMCaller, r *pb.OpenRangeRequest) (*pb.OpenRangeResponse, error) {
	if err := f.record("OpenRange", by, r); err != nil {
		return nil, err
	}
	return &pb.OpenRangeResponse{MapInstanceId: "range#7", IdleExpireUnixMs: 99}, nil
}

func (f *fakeWorld) CloseRange(_ context.Context, by port.GMCaller, r *pb.CloseRangeRequest) (*pb.CloseRangeResponse, error) {
	if err := f.record("CloseRange", by, r); err != nil {
		return nil, err
	}
	return &pb.CloseRangeResponse{}, nil
}

func (f *fakeWorld) SetSpawnTuning(_ context.Context, by port.GMCaller, r *pb.SetSpawnTuningRequest) (*pb.SetSpawnTuningResponse, error) {
	if err := f.record("SetSpawnTuning", by, r); err != nil {
		return nil, err
	}
	return &pb.SetSpawnTuningResponse{PoolId: r.GetPoolId(), AliveLimit: r.GetAliveLimit(), RespawnScaleRatioFp: r.GetRespawnScaleRatioFp()}, nil
}

func (f *fakeWorld) SubscribeCombatLog(_ context.Context, by port.GMCaller, r *pb.SubscribeCombatLogRequest, sink func(*pb.SubscribeCombatLogResponse) error) error {
	if err := f.record("SubscribeCombatLog", by, r); err != nil {
		return err
	}
	for _, batch := range f.log {
		if err := sink(&pb.SubscribeCombatLogResponse{Entries: batch}); err != nil {
			return err
		}
	}
	return nil
}

// EndGMSession implements SessionEnder.
func (f *fakeWorld) EndGMSession(_ context.Context, by port.GMCaller) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ended = append(f.ended, by)
	return nil
}

// ResolveTarget implements TargetResolver.
func (f *fakeWorld) ResolveTarget(_ context.Context, _ port.GMCaller, t *pb.GmTarget) (string, uint64, error) {
	if e := t.GetEntity(); e != nil {
		return e.GetMapInstanceId(), e.GetEntityId(), nil
	}
	if id, ok := f.resolve[t.GetCharacterId()]; ok {
		return "range#7", id, nil
	}
	return "", 0, port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_TARGET_NOT_FOUND, "no character")
}

var _ WorldDebugger = (*fakeWorld)(nil)

// capture collects emitted telemetry and checks each event against the
// registry, as the real sink would.
type capture struct {
	t   *testing.T
	reg *telemetry.Registry
	mu  sync.Mutex
	evs []telemetry.Event
}

func (c *capture) Emit(ev telemetry.Event) error {
	if err := c.reg.Validate(&ev); err != nil {
		c.t.Errorf("event refused by the registry: %v", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.evs = append(c.evs, ev)
	return nil
}

func (c *capture) events() []telemetry.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]telemetry.Event(nil), c.evs...)
}

const (
	testSession  = "gm-sess-1"
	testOperator = "planner-a"
	idle         = 10 * time.Minute
)

var testGMKey = "gm-" + strings.Repeat("k", 24)

type fixture struct {
	srv   *DebugServer
	world *fakeWorld
	tel   *capture
	clk   *clock.Fake
}

func newFixture(t *testing.T, mut ...func(*DebugConfig)) *fixture {
	t.Helper()
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{world: &fakeWorld{resolve: map[string]uint64{}}, tel: &capture{t: t, reg: reg},
		clk: clock.NewFake(time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC))}
	cfg := DebugConfig{Token: testGMKey, World: f.world, Telemetry: f.tel, Clock: f.clk, Log: log.Discard(),
		SessionIdle: idle, LogRetention: 1000}
	for _, m := range mut {
		m(&cfg)
	}
	f.srv, err = NewDebugServer(cfg)
	if err != nil {
		t.Fatalf("NewDebugServer: %v", err)
	}
	return f
}

// do posts a protojson body to a method with the given headers.
func (f *fixture) do(method, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, DebugRoutePrefix+method, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, req)
	return rec
}

func authed() map[string]string {
	return map[string]string{HeaderGMKey: testGMKey, HeaderSession: testSession, HeaderOperator: testOperator}
}

func (f *fixture) call(method, body string) *httptest.ResponseRecorder {
	return f.do(method, body, authed())
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) pb.ErrorCode {
	t.Helper()
	var er pb.ErrorReply
	if err := protojson.Unmarshal(rec.Body.Bytes(), &er); err != nil {
		t.Fatalf("error reply %q: %v", rec.Body.String(), err)
	}
	return er.GetCode()
}
