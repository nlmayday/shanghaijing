package persisttest

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
)

// staleAfter is how old a t_ schema or t: prefix must be to count as the
// leftover of a crashed run (README §3).
const staleAfter = time.Hour

// TestMain runs the tests, then sweeps leftovers of earlier crashed runs on
// the development machine when the test stores are configured.
func TestMain(m *testing.M) {
	code := m.Run()
	if err := sweepLeftovers(); err != nil {
		fmt.Fprintln(os.Stderr, "persisttest: sweep:", err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}

func sweepLeftovers() error {
	db, rd := os.Getenv(persist.EnvTestDatabaseURL), os.Getenv(persist.EnvTestRedisURL)
	if db == "" || rd == "" {
		return nil
	}
	release, err := processSlots.acquire(fmt.Sprintf("sweep-%d", os.Getpid()), slotWait)
	if err != nil {
		return err
	}
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	pool, err := openPool(ctx, db, "")
	if err != nil {
		return err
	}
	defer pool.Close()
	rdb, err := persist.OpenRedis(ctx, rd)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()
	schemas, keys, err := Sweep(ctx, pool, rdb, staleAfter, time.Now(), nil)
	if len(schemas) > 0 || keys > 0 {
		fmt.Fprintf(os.Stderr, "persisttest: removed leftovers: schemas %v, %d keys\n", schemas, keys)
	}
	return err
}
