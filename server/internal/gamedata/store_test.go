package gamedata

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
)

func TestStoreSwapRollback(t *testing.T) {
	cfg, sch := fixture(t)
	l := loader(t, sch)
	var buf bytes.Buffer
	store := NewStore(log.New(&buf, nil))
	if store.Current() != nil {
		t.Fatal("new store has a snapshot")
	}
	first, err := l.Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	store.Swap(first)
	p := filepath.Join(cfg, "fx", "alpha.yaml")
	src, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(src), "power_fp: 12500", "power_fp: 13000", 1)), 0o644)
	second, err := l.Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	store.Swap(second)
	if store.Current().Hash() != second.Hash() {
		t.Fatal("swap did not install the new snapshot")
	}
	if err := store.Rollback(); err != nil {
		t.Fatal(err)
	}
	if store.Current().Hash() != first.Hash() {
		t.Fatal("rollback did not restore the previous hash")
	}
	if err := store.Rollback(); err == nil {
		t.Fatal("second rollback with no older snapshot succeeded")
	}
	logs := buf.String()
	for _, want := range []string{"config.release.changed", "config_hash", first.Hash()[:12]} {
		if !strings.Contains(logs, want) {
			t.Errorf("log lacks %q:\n%s", want, logs)
		}
	}
}

func TestReloadKeepsLastGoodSnapshot(t *testing.T) {
	cfg, sch := fixture(t)
	l := loader(t, sch)
	store := NewStore(log.Discard())
	good, err := store.Reload(l, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// A broken table: the reload fails and the good snapshot stays.
	p := filepath.Join(cfg, "fx", "alpha.yaml")
	os.WriteFile(p, []byte("table: alpha\nrows: not-a-list\n"), 0o644)
	if _, err := store.Reload(l, cfg); err == nil {
		t.Fatal("broken config reloaded")
	}
	if store.Current().Hash() != good.Hash() {
		t.Fatal("failed reload replaced the snapshot")
	}
	// An unreadable directory: same.
	if _, err := store.Reload(l, filepath.Join(cfg, "missing")); err == nil {
		t.Fatal("missing directory reloaded")
	}
	if store.Current() == nil || store.Current().Hash() != good.Hash() || len(store.Current().Rows("fx/alpha")) != 2 {
		t.Fatal("unreadable directory left an empty or different snapshot")
	}
}

func TestConcurrentReadsSeeOneSnapshot(t *testing.T) {
	cfg, sch := fixture(t)
	l := loader(t, sch)
	a, err := l.Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(cfg, "fx", "beta", "part1.yaml")
	src, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(src), "range_m: 1.5", "range_m: 2", 1)), 0o644)
	os2 := filepath.Join(cfg, "fx", "alpha.yaml")
	src2, _ := os.ReadFile(os2)
	os.WriteFile(os2, []byte(strings.Replace(string(src2), "power_fp: 12500", "power_fp: 14000", 1)), 0o644)
	b, err := l.Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	valid := map[[2]string]bool{
		{a.TableHash("fx/alpha"), a.TableHash("fx/beta")}: true,
		{b.TableHash("fx/alpha"), b.TableHash("fx/beta")}: true,
	}
	store := NewStore(log.Discard())
	store.Swap(a)
	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			if i%2 == 0 {
				store.Swap(b)
			} else {
				store.Swap(a)
			}
		}
		close(stop)
	}()
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				s := store.Current()
				pair := [2]string{s.TableHash("fx/alpha"), s.TableHash("fx/beta")}
				if !valid[pair] {
					t.Errorf("read a mixed snapshot: %v", pair)
					return
				}
			}
		}()
	}
	wg.Wait()
}
