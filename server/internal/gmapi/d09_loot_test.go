package gmapi

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// P2-D09 loot sampling: repeated draws over a seed range through the game
// server's plan, never stored.

var (
	snapOnce sync.Once
	snap     *gamedata.Snapshot
	snapErr  error
)

func formalSnapshot(t *testing.T) *gamedata.Snapshot {
	t.Helper()
	snapOnce.Do(func() {
		data := filepath.Join("..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			snapErr = err
			return
		}
		snap, snapErr = (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC))}).
			Load(filepath.Join(data, "config"))
	})
	if snapErr != nil {
		t.Fatal(snapErr)
	}
	return snap
}

func newSampler(t *testing.T) *LootSampler {
	t.Helper()
	s, err := NewLootSampler(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func withLoot(t *testing.T) func(*DebugConfig) {
	s := newSampler(t)
	return func(c *DebugConfig) { c.Loot = s }
}

// firstMonster is the first loot monster of a tier in the configuration.
func firstMonster(t *testing.T, s *LootSampler, tier string) string {
	t.Helper()
	for _, m := range s.rules.Loot.Monsters {
		if string(m.Tier) == tier {
			return m.ID
		}
	}
	t.Fatalf("no %s monster", tier)
	return ""
}

func sample(t *testing.T, f *fixture, body string) *pb.SampleLootResponse {
	t.Helper()
	rec := f.call(SampleLootMethod, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var resp pb.SampleLootResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return &resp
}

// The distribution is the game server's plan counted: planning the same
// death IDs through the planner directly gives the same rolls, hits,
// drops and stone; the same request gives the same answer.
func TestD09SampleLootMatchesPlanner(t *testing.T) {
	f := newFixture(t, withLoot(t))
	s := f.srv.cfg.Loot
	for _, tier := range []string{"NORMAL", "REGION_BOSS"} {
		m := firstMonster(t, s, tier)
		body := `{"monsterId":"` + m + `","seedFrom":"1000","count":400}`
		got := sample(t, f, body)
		c, err := s.resolve(&pb.SampleLootRequest{MonsterId: m})
		if err != nil {
			t.Fatal(err)
		}
		want := newSampleTally()
		for i := range uint64(400) {
			p, err := s.plan(c, lootplan.DeathEventID(1000+i))
			if err != nil {
				t.Fatal(err)
			}
			want.add(p)
		}
		if !proto.Equal(got, want.response(c, s.rules.ConfigHash)) || got.GetDeaths() != 400 || len(got.GetCells()) == 0 {
			t.Errorf("%s: sample %v\nwant %v", tier, got, want.response(c, s.rules.ConfigHash))
		}
		if again := sample(t, f, body); !proto.Equal(got, again) {
			t.Errorf("%s: same request, different distribution", tier)
		}
		other := sample(t, f, `{"monsterId":"`+m+`","seedFrom":"5000","count":400}`)
		if proto.Equal(got, other) && tier == "NORMAL" {
			t.Errorf("%s: another seed range gave the identical distribution", tier)
		}
	}
}

// Bounds and unknown monsters are refused before any plan.
func TestD09SampleLootRefusals(t *testing.T) {
	f := newFixture(t, withLoot(t))
	m := firstMonster(t, f.srv.cfg.Loot, "NORMAL")
	for name, c := range map[string]struct {
		body string
		code pb.ErrorCode
	}{
		"no monster":   {`{"seedFrom":"1","count":1}`, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
		"zero count":   {`{"monsterId":"` + m + `","seedFrom":"1","count":0}`, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE},
		"huge count":   {`{"monsterId":"` + m + `","seedFrom":"1","count":200001}`, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE},
		"zero seed":    {`{"monsterId":"` + m + `","seedFrom":"0","count":1}`, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE},
		"unknown":      {`{"monsterId":"nope","seedFrom":"1","count":1}`, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN},
	} {
		rec := f.call(SampleLootMethod, c.body)
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != c.code {
			t.Errorf("%s: status %d %s, want %s", name, rec.Code, rec.Body.String(), c.code)
		}
	}
}

// The sampler's planner is the game server's: the body of world/lootbind.go
// lootPlanner must stay the expression the sampler uses.
func TestD09SamplerPlannerMatchesGameServer(t *testing.T) {
	want := funcBody(t, filepath.Join("..", "world", "lootbind.go"), "lootPlanner")
	if got := funcBody(t, "lootsample.go", "samplerPlanner"); got != want {
		t.Fatalf("lootPlanner is\n%s\nthe sampler uses\n%s", want, got)
	}
}

func funcBody(t *testing.T, path, fn string) string {
	t.Helper()
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == fn {
			var b bytes.Buffer
			if err := format.Node(&b, fs, fd.Body); err != nil {
				t.Fatal(err)
			}
			return b.String()
		}
	}
	t.Fatalf("%s: no func %s", path, fn)
	return ""
}
