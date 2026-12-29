//go:build shjrange

package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/caserun"
	"github.com/nlmayday/shanghaijing/server/cmd/internal/contentreg"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// saveCase posts a save request to the range and decodes the reply.
func saveCase(t *testing.T, game, body string) (int, *pb.SaveRangeCaseResponse, string) {
	t.Helper()
	res, err := http.Post("http://"+game+rangeSaveCasePath, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	out := &pb.SaveRangeCaseResponse{}
	if res.StatusCode == http.StatusOK {
		if err := protojson.Unmarshal(b, out); err != nil {
			t.Fatalf("reply %s: %v", b, err)
		}
	}
	return res.StatusCode, out, string(b)
}

// P1-D17: casts on the range's dummy are saved as a case file that passes
// the schema and runs headless through combattest with every observed hit
// equal to the formula library; refused casts (action locked after the
// map change) are not in its script.
func TestRangeSaveCaseRunsHeadless(t *testing.T) {
	a, _ := startRangeT(t, rangeEnv(t))
	game := a.game.String()
	if code, _, body := saveCase(t, game, `{"caseId":"range.empty"}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("nothing cast yet: %d %s", code, body)
	}
	w, snap := enterRange(t, game)
	dummy, skill := dummyIn(t, snap), rangeDefaultSkill(t)
	castOnDummy(t, w, dummy, skill)
	castOnDummy(t, w, dummy, skill)

	code, res, body := saveCase(t, game, `{"caseId":"range.saved","note":"本机试验场保存"}`)
	if code != http.StatusOK {
		t.Fatalf("save: %d %s", code, body)
	}
	y := res.GetCaseYaml()
	t.Logf("saved %s (warnings %q):\n%s", res.GetFileName(), res.GetWarnings(), y)
	if res.GetFileName() != "range.saved.testcase.yaml" || strings.Count(y, "equals_formula: combat.ResolveHit") < 2 ||
		!strings.Contains(y, "skill_id: "+skill) || strings.Count(y, "op: cast") < 2 {
		t.Fatalf("saved case (warnings %q):\n%s", res.GetWarnings(), y)
	}
	reg, err := schema.Load(filepath.Join(dataDir, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := yamlx.Parse([]byte(y))
	if err != nil {
		t.Fatal(err)
	}
	if is := reg.ValidateDocument("testcase/testcase", res.GetFileName(), doc); len(is) != 0 {
		t.Fatalf("schema: %+v\n%s", is, y)
	}
	p := filepath.Join(t.TempDir(), res.GetFileName())
	if err := os.WriteFile(p, []byte(y), 0o644); err != nil {
		t.Fatal(err)
	}
	content, err := contentreg.New()
	if err != nil {
		t.Fatal(err)
	}
	r := caserun.Run(p, caserun.Options{Registry: content, ConfigDir: filepath.Join(dataDir, "config")})
	if r.Err != "" {
		t.Fatalf("headless run of the saved case: %s\n%s", r.Err, y)
	}
	if len(r.Warnings) != 0 {
		t.Errorf("same configuration, yet warned: %q", r.Warnings)
	}
}
