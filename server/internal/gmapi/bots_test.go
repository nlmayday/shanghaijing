package gmapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// fakeBots records provisioning calls; existing names answer created=false.
type fakeBots struct {
	mu       sync.Mutex
	names    []string
	existing map[string]bool
	failOn   string
	failErr  error
}

func (f *fakeBots) ProvisionBot(_ context.Context, _ port.GMCaller, name, _ string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name == f.failOn {
		return false, f.failErr
	}
	f.names = append(f.names, name)
	return !f.existing[name], nil
}

func withBots(b BotProvisioner) func(*DebugConfig) { return func(c *DebugConfig) { c.Bots = b } }

func botBody(n int) string {
	var parts []string
	for i := 0; i < n; i++ {
		parts = append(parts, fmt.Sprintf(`{"accountName":"bot_t_%03d","password":"Zq7-hunter-Pw"}`, i))
	}
	return `{"accounts":[` + strings.Join(parts, ",") + `]}`
}

// DEC-2026-142①: one call creates the batch, answers in request order and
// writes a test-marked ops.action.executed.
func TestProvisionBotAccountsCreatesBatch(t *testing.T) {
	bots := &fakeBots{existing: map[string]bool{"bot_t_001": true}}
	f := newFixture(t, withBots(bots))
	rec := f.call("ProvisionBotAccounts", botBody(3))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var resp pb.ProvisionBotAccountsResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.GetResults()) != 3 || resp.GetResults()[0].GetAccountName() != "bot_t_000" || !resp.GetResults()[0].GetCreated() ||
		resp.GetResults()[1].GetCreated() || !resp.GetResults()[2].GetCreated() {
		t.Errorf("results %v", resp.GetResults())
	}
	var ops int
	for _, e := range f.tel.events() {
		if e.Name == "ops.action.executed" {
			ops++
			if !e.TestMarked {
				t.Error("ops event not test-marked")
			}
		}
	}
	if ops != 1 {
		t.Errorf("%d ops events", ops)
	}
}

// The batch is bounded and must not be empty.
func TestProvisionBotAccountsBounds(t *testing.T) {
	for name, n := range map[string]int{"empty": 0, "too many": maxBotBatch + 1} {
		bots := &fakeBots{}
		f := newFixture(t, withBots(bots))
		rec := f.call("ProvisionBotAccounts", botBody(n))
		if rec.Code != http.StatusBadRequest || len(bots.names) != 0 {
			t.Errorf("%s: status %d, %d provisioned", name, rec.Code, len(bots.names))
		}
	}
}

// The first failing account ends the call with its error; earlier ones stay.
func TestProvisionBotAccountsStopsAtFirstFailure(t *testing.T) {
	bots := &fakeBots{failOn: "bot_t_001", failErr: port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "bad")}
	f := newFixture(t, withBots(bots))
	rec := f.call("ProvisionBotAccounts", botBody(3))
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Errorf("status %d %s", rec.Code, rec.Body.String())
	}
	if len(bots.names) != 1 {
		t.Errorf("provisioned %v", bots.names)
	}
}

// GM key and session headers are required like any GM command.
func TestProvisionBotAccountsNeedsGMKey(t *testing.T) {
	bots := &fakeBots{}
	f := newFixture(t, withBots(bots))
	rec := f.do("ProvisionBotAccounts", botBody(1), map[string]string{HeaderSession: testSession, HeaderOperator: testOperator})
	if rec.Code != http.StatusUnauthorized || len(bots.names) != 0 {
		t.Errorf("status %d, %d provisioned", rec.Code, len(bots.names))
	}
}

// Without a provisioner (formal assemblies) the method does not exist.
func TestProvisionBotAccountsAbsentWithoutProvisioner(t *testing.T) {
	f := newFixture(t)
	if rec := f.call("ProvisionBotAccounts", botBody(1)); rec.Code != http.StatusNotFound {
		t.Errorf("status %d", rec.Code)
	}
}

// Formal builds disable GM debug; assembling a provisioner with that
// setting refuses to start (DEC-2026-142①).
func TestProvisionBotsRefusedWhenGMDisabled(t *testing.T) {
	_, err := NewDebugServer(DebugConfig{Token: testGMKey, World: &fakeWorld{}, Telemetry: &capture{t: t}, Clock: clock.NewFake(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)),
		Log: log.Discard(), SessionIdle: idle, LogRetention: 10, Disabled: true, Bots: &fakeBots{}})
	if err == nil {
		t.Fatal("NewDebugServer accepted a bot provisioner with GM debug disabled")
	}
}
