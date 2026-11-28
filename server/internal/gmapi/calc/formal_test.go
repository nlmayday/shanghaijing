package calc

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

var (
	formalOnce sync.Once
	formalEnvs *SnapshotEnvs
)

// formalServer serves the formal data/config through gamedata/bind, the way
// shj-workbench does.
func formalServer(t testing.TB) *Server {
	t.Helper()
	clk := clock.NewFake(time.Date(2026, 11, 28, 4, 0, 0, 0, time.UTC))
	formalOnce.Do(func() {
		data := filepath.Join("..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			t.Fatal(err)
		}
		formalEnvs = LoadSnapshotEnvs(&gamedata.Loader{Schemas: reg, Clock: clk}, filepath.Join(data, "config"), bind.Bind, clk)
	})
	base, _ := formalEnvs.Base()
	if base.LoadErr != nil {
		t.Fatalf("formal config: %v", base.LoadErr)
	}
	return New(Config{Envs: formalEnvs, Clock: clk})
}
