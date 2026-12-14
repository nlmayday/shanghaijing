package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

type captureEmitter struct {
	mu  sync.Mutex
	evs []telemetry.Event
}

func (c *captureEmitter) Emit(ev telemetry.Event) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.evs = append(c.evs, ev)
	return nil
}

func fieldKeys(ev telemetry.Event) map[string]telemetry.Field {
	out := map[string]telemetry.Field{}
	for _, f := range ev.Fields {
		out[f.Key] = f
	}
	return out
}

// The account package's loosely typed events reach the telemetry sink
// (P1-D10 adapter, D11): account_id and character_id become the event's
// subject, the rest typed fields, the time from the clock, and the result
// passes the registry.
func TestP1D11AccountEventsAdapted(t *testing.T) {
	at := time.UnixMilli(1_790_000_000_000)
	sink := &captureEmitter{}
	a := accountEvents{out: sink, clk: clock.NewFake(at), log: discardLog()}
	a.Emit(context.Background(), account.Event{Name: account.EventSessionAuthenticated, DedupKey: "r1",
		Fields: map[string]any{"auth_method": "PASSWORD", "new_account": true, "risk_result": "ALLOW", "account_id": "42"}})
	a.Emit(context.Background(), account.Event{Name: account.EventCharacterCreated, DedupKey: "42:r2",
		Fields: map[string]any{"class_id": "qmj", "name_result": "PASS", "initial_bundle_id": nil, "character_id": "701"}})
	a.Emit(context.Background(), account.Event{Name: account.EventSessionAuthenticated,
		Fields: map[string]any{"account_id": "not-a-number"}})
	a.Emit(context.Background(), account.Event{Name: account.EventSessionAuthenticated,
		Fields: map[string]any{"account_id": "1", "weird": []int{1}}})
	if len(sink.evs) != 2 {
		t.Fatalf("events %+v", sink.evs)
	}
	auth, created := sink.evs[0], sink.evs[1]
	if auth.Account != 42 || auth.OccurredUnixMs != at.UnixMilli() || auth.Name != account.EventSessionAuthenticated {
		t.Errorf("authenticated %+v", auth)
	}
	if _, ok := fieldKeys(auth)["account_id"]; ok {
		t.Error("account_id left as a field")
	}
	if f := fieldKeys(auth)["new_account"]; f.Kind != telemetry.KindBool || !f.Bool {
		t.Errorf("new_account %+v", f)
	}
	if created.Character != 701 || created.Account != 0 {
		t.Errorf("created %+v", created)
	}
	if _, ok := fieldKeys(created)["character_id"]; ok {
		t.Error("character_id left as a field")
	}
	reg, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range sink.evs {
		if err := reg.Validate(&ev); err != nil {
			t.Errorf("%s rejected by the registry: %v", ev.Name, err)
		}
	}
}

// ISS-285：账号事件的测试来源原样进入 telemetry.Event.TestMarked。
func TestAccountEventTestMarkAdapted(t *testing.T) {
	sink := &captureEmitter{}
	a := accountEvents{out: sink, clk: clock.NewFake(time.UnixMilli(1_790_000_000_000)), log: discardLog()}
	for _, test := range []bool{true, false} {
		a.Emit(context.Background(), account.Event{Name: account.EventSessionAuthenticated, TestMarked: test,
			Fields: map[string]any{"auth_method": "PASSWORD", "new_account": false, "risk_result": "ALLOW", "account_id": "42"}})
	}
	if len(sink.evs) != 2 || !sink.evs[0].TestMarked || sink.evs[1].TestMarked {
		t.Fatalf("events %+v", sink.evs)
	}
}

type fakeAuth struct {
	p   account.Principal
	err error
}

func (f fakeAuth) Authenticate(context.Context, string) (account.Principal, error) { return f.p, f.err }

// Client uploads are verified with the account service; the session ID is
// a stable non-secret identifier, never the token or its hash.
func TestP1D11ClientSessionVerifier(t *testing.T) {
	v := sessionVerifier{auth: fakeAuth{p: account.Principal{AccountID: 7, SessionVersion: 3, TokenHash: "secrethash"}}}
	cs, err := v.VerifyClientSession(context.Background(), "token")
	if err != nil || cs.AccountID != 7 || cs.SessionID == "" || strings.Contains(cs.SessionID, "secret") ||
		strings.Contains(cs.SessionID, "token") {
		t.Fatalf("session %+v %v", cs, err)
	}
	other, _ := sessionVerifier{auth: fakeAuth{p: account.Principal{AccountID: 7, SessionVersion: 4}}}.VerifyClientSession(context.Background(), "t")
	if other.SessionID == cs.SessionID {
		t.Error("a new session version keeps the session ID")
	}
	bad := sessionVerifier{auth: fakeAuth{err: errors.New("invalid")}}
	if _, err := bad.VerifyClientSession(context.Background(), "x"); err == nil {
		t.Error("invalid session accepted")
	}
}

// The upload limits cover what the client sends (P1-C13 telemetry-config:
// maxBatch 50, maxBodyBytes 16384).
func TestP1D11IngestLimitsCoverClient(t *testing.T) {
	if ingestLimits.MaxBatch < 50 || ingestLimits.MaxBodyBytes < 16384 {
		t.Errorf("ingest limits %+v below the client's 50 events / 16384 bytes", ingestLimits)
	}
}
