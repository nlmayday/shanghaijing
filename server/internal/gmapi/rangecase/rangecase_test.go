package rangecase

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/yamlx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Test identifiers (configuration row IDs and arbitrary record values;
// nothing here is a gameplay number the converter reads).
const (
	char      = 7
	mapPreset = 3 // entities the map put in before the range's inputs
	hash      = "dc508331ac7495a9c0b5d94b4f1a39dcaea2c0afee95cb6c0daa859d67fc1e41"
)

// rec builds a record: tick i (from 1) at 1000 + 50·(i−1) ms.
type rec struct {
	r record
}

func newRec(ticks int) *rec {
	b := &rec{r: record{Version: 1, ConfigHash: hash, FormulaVersion: "combat.v1", MapID: "test_range", Instance: "test_range#r1"}}
	for i := range ticks {
		b.r.TickAt = append(b.r.TickAt, 1000+50*int64(i))
	}
	return b
}

func msg(t *testing.T, m proto.Message) []byte {
	t.Helper()
	b, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (b *rec) dummy(t *testing.T, tick uint64, x, y int32, hp, def int64) {
	b.r.Inputs = append(b.r.Inputs, input{Tick: tick, Op: opDummy, Msg: msg(t, &pb.PlaceDummyRequest{
		Position: &pb.Vec2{XMm: x, YMm: y}, HpMax: hp, Defense: def})})
}

func (b *rec) join(tick uint64, x, y int32, gear bool) {
	j := &join{GM: true}
	j.Loadout.Class, j.Loadout.Manual, j.Loadout.Node, j.Loadout.Bar = "qmj", "qmj_sha", 3, []string{"qmj_a0", "qmj_a1"}
	j.State.PosXMM, j.State.PosYMM = x, y
	if gear {
		j.Loadout.Gear = json.RawMessage(`{"Version":1,"Pieces":[{"Slot":"weapon"}]}`)
	}
	b.r.Inputs = append(b.r.Inputs, input{Tick: tick, Op: opJoin, Character: char, Join: j})
}

func (b *rec) cast(t *testing.T, tick uint64, skill string, target uint64) {
	b.r.Inputs = append(b.r.Inputs, input{Tick: tick, Op: opCommand, Character: char, Msg: msg(t, &pb.Envelope{
		Payload: &pb.Envelope_SkillSubmit{SkillSubmit: &pb.SkillSubmit{SkillId: skill, TargetEntityId: target}}})})
}

func (b *rec) move(t *testing.T, tick uint64) {
	b.r.Inputs = append(b.r.Inputs, input{Tick: tick, Op: opCommand, Character: char, Msg: msg(t, &pb.Envelope{
		Payload: &pb.Envelope_MoveIntent{MoveIntent: &pb.MoveIntent{Seq: 1}}})})
}

func (b *rec) gm(t *testing.T, tick uint64, op string, ent uint64, m proto.Message) {
	in := input{Tick: tick, Op: op, Entity: ent}
	if m != nil {
		in.Msg = msg(t, m)
	}
	b.r.Inputs = append(b.r.Inputs, in)
}

func (b *rec) bytes(t *testing.T) []byte {
	t.Helper()
	out, err := json.Marshal(&b.r)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func hit(id, tick uint64, root uint64, src, tgt uint64, skill string, hp int64) *pb.SettlementDetail {
	return &pb.SettlementDetail{SettlementId: id, Kind: pb.SettlementKind_SETTLEMENT_KIND_DAMAGE, Tick: tick,
		AtUnixMs: 1000 + 50*int64(tick-1), RootEventId: root, SourceEntityId: src, TargetEntityId: tgt, SkillId: skill, HpDamage: hp}
}

// standard is a dummy placed (entity 4), the character joining (entity 5)
// 2 m west of it, a refused cast at tick 9, two casts that settled.
func standard(t *testing.T) (*rec, []*pb.SettlementDetail) {
	b := newRec(60)
	b.dummy(t, 1, 52000, 50000, 100000, 60)
	b.join(2, 50000, 50000, false)
	const dummy, me = mapPreset + 1, mapPreset + 2
	b.cast(t, 9, "qmj_a1", dummy) // refused (action locked): no settlement
	b.cast(t, 10, "qmj_a1", dummy)
	b.cast(t, 30, "qmj_a0", dummy)
	return b, []*pb.SettlementDetail{
		hit(1, 15, 100, me, dummy, "qmj_a1", 30),
		hit(2, 32, 101, me, dummy, "qmj_a0", 20),
		hit(3, 40, 102, dummy, me, "m101_a0", 5), // the dummy hitting back is not the caster's
	}
}

func validate(t *testing.T, y []byte) map[string]any {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	reg, err := schema.Load(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "data", "schema"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := yamlx.Parse(y)
	if err != nil {
		t.Fatalf("%v\n%s", err, y)
	}
	if is := reg.ValidateDocument("testcase/testcase", "saved.testcase.yaml", doc); len(is) != 0 {
		t.Fatalf("saved case fails the schema: %+v\n%s", is, y)
	}
	return doc.(map[string]any)
}

func TestBuildTurnsRangeIntoSchemaValidCase(t *testing.T) {
	b, ds := standard(t)
	res, err := Build(b.bytes(t), ds, Options{ID: "qingming.saved", Note: "试验场保存"})
	if err != nil {
		t.Fatal(err)
	}
	doc := validate(t, res.YAML)
	s := string(res.YAML)
	for _, want := range []string{"config_hash: " + hash, "class_id: qmj", "manual_id: qmj_sha", "distance_mm: 2000",
		"def: 60", "hp: 100000", "skill_id: qmj_a1", "skill_id: qmj_a0", "equals_formula: combat.ResolveHit", "on_mismatch: warn"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	acts := doc["script"].(map[string]any)["actions"].([]any)
	if len(acts) != 3 { // two settled casts and the closing wait; the refused cast is dropped
		t.Fatalf("actions %v", acts)
	}
	if at := acts[1].(map[string]any)["at_ms"]; at != uint64(1000) && at != int64(1000) && at != 1000 {
		t.Errorf("second cast at %v, want 1000 (ticks 10 → 30 of 50 ms)", at)
	}
	if exp := doc["expect"].([]any); len(exp) != 2 {
		t.Errorf("expectations %v: want one formula check per caster hit", exp)
	}
	if res.FileName != "qingming.saved.testcase.yaml" {
		t.Errorf("file name %q", res.FileName)
	}
}

func TestBuildBandFromObservedDamage(t *testing.T) {
	b, ds := standard(t)
	res, err := Build(b.bytes(t), ds, Options{ID: "x", DPSBandBP: 2000})
	if err != nil {
		t.Fatal(err)
	}
	validate(t, res.YAML)
	// 50 damage over the run: closing wait at the last hit (tick 32,
	// 1100 ms after the first cast) plus one tick = 1150 ms → 43.47…/s.
	if !strings.Contains(string(res.YAML), "metric: dps") || !strings.Contains(string(res.YAML), "min: 34") ||
		!strings.Contains(string(res.YAML), "max: 53") {
		t.Fatalf("band:\n%s", res.YAML)
	}
}

func TestBuildWarnsAndDropsBandWhenNotReproducible(t *testing.T) {
	b, ds := standard(t)
	b.r.Inputs[1].Join.Loadout.Gear = json.RawMessage(`{"Version":2,"Pieces":[{"Slot":"weapon"}]}`)
	res, err := Build(b.bytes(t), ds, Options{ID: "x", DPSBandBP: 2000})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(res.YAML), "metric: dps") || len(res.Warnings) == 0 {
		t.Fatalf("worn gear must warn and drop the band: %q\n%s", res.Warnings, res.YAML)
	}
}

func TestBuildControlsFromGMOperations(t *testing.T) {
	b, ds := standard(t)
	b.gm(t, 3, opInvincible, mapPreset+2, &pb.SetInvincibleRequest{Enabled: true})
	b.gm(t, 20, opCooldowns, mapPreset+2, nil)
	res, err := Build(b.bytes(t), ds, Options{ID: "x"})
	if err != nil {
		t.Fatal(err)
	}
	validate(t, res.YAML)
	if s := string(res.YAML); !strings.Contains(s, "invulnerable: true") || !strings.Contains(s, "no_cooldown: true") {
		t.Fatalf("controls:\n%s", s)
	}
}

func TestBuildTeleportResetsPosition(t *testing.T) {
	b, ds := standard(t)
	b.move(t, 4)
	b.gm(t, 5, opTeleport, mapPreset+2, &pb.TeleportRequest{Position: &pb.Vec2{XMm: 49000, YMm: 50000}})
	res, err := Build(b.bytes(t), ds, Options{ID: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(res.YAML), "distance_mm: 3000") {
		t.Fatalf("teleported 1 m further west:\n%s", res.YAML)
	}
}

func TestBuildRefusesWhatCannotBeReplayed(t *testing.T) {
	cases := map[string]func(*testing.T) ([]byte, []*pb.SettlementDetail){
		"moved before casting": func(t *testing.T) ([]byte, []*pb.SettlementDetail) {
			b, ds := standard(t)
			b.move(t, 5)
			return b.bytes(t), ds
		},
		"no hits": func(t *testing.T) ([]byte, []*pb.SettlementDetail) {
			b, _ := standard(t)
			return b.bytes(t), nil
		},
		"truncated record": func(t *testing.T) ([]byte, []*pb.SettlementDetail) {
			b, ds := standard(t)
			b.r.Truncated = true
			return b.bytes(t), ds
		},
		"not json": func(*testing.T) ([]byte, []*pb.SettlementDetail) { return []byte("{"), nil },
	}
	for name, mk := range cases {
		t.Run(name, func(t *testing.T) {
			r, ds := mk(t)
			if _, err := Build(r, ds, Options{ID: "x"}); err == nil {
				t.Fatal("built a case")
			}
		})
	}
}

func TestBuildRejectsBadOptions(t *testing.T) {
	b, ds := standard(t)
	for _, o := range []Options{{ID: ""}, {ID: "Bad ID"}, {ID: "x", DPSBandBP: -1}, {ID: "x", DPSBandBP: 10000}} {
		if _, err := Build(b.bytes(t), ds, o); err == nil {
			t.Errorf("options %+v accepted", o)
		}
	}
}

func TestBuildWindowStartsAtSince(t *testing.T) {
	b, ds := standard(t)
	res, err := Build(b.bytes(t), ds, Options{ID: "x", SinceUnixMs: 1000 + 50*25})
	if err != nil {
		t.Fatal(err)
	}
	s := string(res.YAML)
	if strings.Contains(s, "qmj_a1\n") && strings.Contains(s, "op: cast\n    skill_id: qmj_a1") {
		t.Fatalf("cast before the window kept:\n%s", s)
	}
	doc := validate(t, res.YAML)
	if n := len(doc["script"].(map[string]any)["actions"].([]any)); n != 2 {
		t.Fatalf("actions %d, want the one cast in the window and the wait:\n%s", n, s)
	}
}
