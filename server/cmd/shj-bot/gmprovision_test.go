package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

const testGMKeyValue = "gm-key-for-tests-0123456789"

// fakeGM is a GM port that records the batches it was asked to create.
type fakeGM struct {
	mu      sync.Mutex
	batches [][]*pb.BotAccountSpec
	headers []http.Header
	srv     *httptest.Server
}

func newFakeGM(t *testing.T) *fakeGM {
	f := &fakeGM{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req pb.ProvisionBotAccountsRequest
		if err := protojson.Unmarshal(body, &req); err != nil || r.URL.Path != "/shj.v1.GmDebugService/ProvisionBotAccounts" {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.batches = append(f.batches, req.GetAccounts())
		f.headers = append(f.headers, r.Header.Clone())
		f.mu.Unlock()
		var resp pb.ProvisionBotAccountsResponse
		for _, a := range req.GetAccounts() {
			resp.Results = append(resp.Results, &pb.BotAccountResult{AccountName: a.GetAccountName(), Created: true})
		}
		b, _ := protojson.Marshal(&resp)
		_, _ = w.Write(b)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func testProvisioner(t *testing.T) *provisioner {
	p, err := loadPool(filepath.Join(t.TempDir(), "accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &provisioner{p: p, label: "t1", out: io.Discard}
}

// The GM route creates the whole pool in batches with the key and session
// headers, saves every password before the call, and finishes each account
// (login and character) through finish.
func TestFillViaGMCreatesPoolInBatches(t *testing.T) {
	gm := newFakeGM(t)
	g, err := newGMClient(gm.srv.URL, testGMKeyValue)
	if err != nil {
		t.Fatal(err)
	}
	pr := testProvisioner(t)
	finished := 0
	err = pr.fillViaGM(context.Background(), g, 120, func(_ context.Context, a poolAccount) (poolAccount, error) {
		finished++
		a.CharacterID = "c-" + a.Name
		return a, nil
	})
	if err != nil {
		t.Fatalf("fillViaGM: %v", err)
	}
	if len(gm.batches) != 3 || len(gm.batches[0]) != gmBatch || len(gm.batches[2]) != 20 {
		t.Fatalf("batches %d", len(gm.batches))
	}
	if gm.headers[0].Get("X-Shj-Gm-Key") != testGMKeyValue || gm.headers[0].Get("X-Shj-Gm-Session") == "" || gm.headers[0].Get("X-Shj-Gm-Operator") == "" {
		t.Errorf("headers %v", gm.headers[0])
	}
	first := gm.batches[0][0]
	if !strings.HasPrefix(first.GetAccountName(), "bot_") || first.GetPassword() == "" {
		t.Errorf("first spec %v", first)
	}
	if finished != 120 || len(pr.p.take(200, nil)) != 120 {
		t.Errorf("finished %d, ready %d", finished, len(pr.p.take(200, nil)))
	}
	// Passwords sent are the ones kept in the pool.
	for _, a := range pr.p.Accounts {
		if a.Name == first.GetAccountName() && a.Password != first.GetPassword() {
			t.Error("pool password differs from the one sent")
		}
	}
}

// Accounts already ready in the pool are not created again.
func TestFillViaGMOnlyCreatesTheMissing(t *testing.T) {
	gm := newFakeGM(t)
	g, _ := newGMClient(gm.srv.URL, testGMKeyValue)
	pr := testProvisioner(t)
	pr.p.add(poolAccount{Name: "bot_old_0", Password: "x", CharacterID: "1"})
	pr.p.add(poolAccount{Name: "bot_old_1", Password: "x", CharacterID: "2"})
	err := pr.fillViaGM(context.Background(), g, 5, func(_ context.Context, a poolAccount) (poolAccount, error) {
		a.CharacterID = "c"
		return a, nil
	})
	if err != nil || len(gm.batches) != 1 || len(gm.batches[0]) != 3 {
		t.Errorf("err %v batches %v", err, gm.batches)
	}
}

// A refusal from the GM port (wrong key) stops the run with the error code.
func TestGMClientSurfacesRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"ERROR_CODE_PERMISSION_DENIED"}`))
	}))
	defer srv.Close()
	g, _ := newGMClient(srv.URL, testGMKeyValue)
	pr := testProvisioner(t)
	err := pr.fillViaGM(context.Background(), g, 3, func(_ context.Context, a poolAccount) (poolAccount, error) { return a, nil })
	if errCode(err) != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED {
		t.Errorf("err %v", err)
	}
}

// The key must come from the environment; an empty key or URL is refused.
func TestNewGMClientNeedsKeyAndURL(t *testing.T) {
	if _, err := newGMClient("http://x", ""); err == nil {
		t.Error("empty key accepted")
	}
	if _, err := newGMClient("", testGMKeyValue); err == nil {
		t.Error("empty url accepted")
	}
}
