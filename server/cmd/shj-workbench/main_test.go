package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var repoData = filepath.Join("..", "..", "..", "data")

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

// The quest content items for the reward ledger: SHJ_QUEST_OCCUPANCY or
// -quest-occupancy; in a repository checkout the B line expectation file is
// found next to data/ (as shj-sim ledger reads it); elsewhere none.
func TestQuestOccupancyOption(t *testing.T) {
	cfg := filepath.Join(repoData, "config")
	o, err := parseOptions([]string{"-addr", "127.0.0.1:0", "-config", cfg}, env(nil), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	occ, err := loadOccupancy(o)
	if err != nil || len(occ["lianqi"]) == 0 {
		t.Fatalf("repository default: %d lianqi items, %v", len(occ["lianqi"]), err)
	}
	o, _ = parseOptions([]string{"-addr", "127.0.0.1:0", "-config", t.TempDir()}, env(nil), io.Discard)
	if occ, err := loadOccupancy(o); err != nil || occ != nil {
		t.Fatalf("no checkout: %v, %v", occ, err)
	}
	o, _ = parseOptions([]string{"-addr", "127.0.0.1:0", "-config", cfg}, env(map[string]string{"SHJ_QUEST_OCCUPANCY": "/nope/quest.txt"}), io.Discard)
	if _, err := loadOccupancy(o); err == nil {
		t.Fatal("a named but missing file was accepted")
	}
}

// 没有配置监听地址时拒绝启动，不默认监听全部网卡 (P0-D15 测试先行第 7 条).
func TestRefusesWithoutAddress(t *testing.T) {
	var out bytes.Buffer
	err := run(context.Background(), nil, env(map[string]string{"SHJ_CONFIG_DIR": filepath.Join(repoData, "config")}), &out, nil)
	if err == nil || !strings.Contains(err.Error(), "SHJ_WORKBENCH_ADDR") {
		t.Fatalf("run without address: %v", err)
	}
}

func TestRefusesWithoutConfigDir(t *testing.T) {
	err := run(context.Background(), []string{"-addr", "127.0.0.1:0"}, env(nil), io.Discard, nil)
	if err == nil || !strings.Contains(err.Error(), "SHJ_CONFIG_DIR") {
		t.Fatalf("run without config dir: %v", err)
	}
}

func TestRejectsMalformedAddress(t *testing.T) {
	err := run(context.Background(), []string{"-addr", "nonsense", "-config", filepath.Join(repoData, "config")}, env(nil), io.Discard, nil)
	if err == nil {
		t.Fatal("malformed address accepted")
	}
}

// The service listens only on the configured address and serves the
// calculation routes until the context ends.
func TestServesOnConfiguredAddress(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	addrCh := make(chan net.Addr, 1)
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, nil, env(map[string]string{
			"SHJ_WORKBENCH_ADDR": "127.0.0.1:0",
			"SHJ_CONFIG_DIR":     filepath.Join(repoData, "config"),
		}), io.Discard, func(a net.Addr) { addrCh <- a })
	}()
	// Config loading runs before the listener, so under load start-up is slow:
	// wait on conditions (address, then a ready GetConfigStatus) within one
	// readyTimeout, not a fixed sleep (总指挥 2026-12-27).
	start := time.Now()
	var addr net.Addr
	select {
	case addr = <-addrCh:
	case err := <-done:
		t.Fatalf("run exited: %v", err)
	case <-time.After(readyTimeout):
		t.Fatalf("service did not listen within %v", readyTimeout)
	}
	if host, _, _ := net.SplitHostPort(addr.String()); host != "127.0.0.1" {
		t.Fatalf("listening on %s, want 127.0.0.1 only", addr)
	}
	var body []byte
	err := waitReady(readyTimeout-time.Since(start), 100*time.Millisecond, func() error {
		resp, err := http.Post("http://"+addr.String()+"/shj.v1.CalcService/GetConfigStatus", "application/json", strings.NewReader("{}"))
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if body, err = io.ReadAll(resp.Body); err != nil {
			return err
		}
		if resp.StatusCode != 200 {
			return fmt.Errorf("status %d body %s", resp.StatusCode, body)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"configHash"`) {
		t.Fatalf("GetConfigStatus body %s has no configHash", body)
	}
	// 试玩清单第 2 步 on the formal configuration: crit multiplier left empty
	// takes the configured base.
	dmg, err := http.Post("http://"+addr.String()+"/shj.v1.CalcService/CalcDamage", "application/json", strings.NewReader(
		`{"sceneType":"PVE","attacker":{"attackMin":"100","attackMax":"100"},"target":{"defense":"60","k":"100"},"skill":{"coefficientFp":15000,"flatDamage":"20"}}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(dmg.Body)
	dmg.Body.Close()
	if dmg.StatusCode != 200 || !strings.Contains(string(body), `"normalDamage":"106"`) || !strings.Contains(string(body), `"critDamage":"159"`) {
		t.Fatalf("CalcDamage on formal config: %d %s", dmg.StatusCode, body)
	}
	hz, err := http.Get("http://" + addr.String() + "/healthz")
	if err != nil || hz.StatusCode != 200 {
		t.Fatalf("healthz: %v %v", hz, err)
	}
	hz.Body.Close()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("shutdown: %v", err)
		}
	case <-time.After(readyTimeout):
		t.Fatalf("service did not stop within %v", readyTimeout)
	}
}
