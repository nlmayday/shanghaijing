package sim

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

func formalCombat(t *testing.T) *CombatEnv {
	t.Helper()
	data := filepath.Join("..", "..", "..", "data")
	reg, err := schema.Load(filepath.Join(data, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC))}).Load(filepath.Join(data, "config"))
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewCombatEnv(s, bind.Bind(s))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func section(t *testing.T, r Report, prefix string) Section {
	t.Helper()
	for _, s := range r.Sections {
		if strings.HasPrefix(s.Title, prefix) {
			return s
		}
	}
	t.Fatalf("no section %q in %v", prefix, titles(r))
	return Section{}
}

func titles(r Report) []string {
	var out []string
	for _, s := range r.Sections {
		out = append(out, s.Title)
	}
	return out
}

func col(t *testing.T, s Section, name string) int {
	t.Helper()
	i := slices.Index(s.Columns, name)
	if i < 0 {
		t.Fatalf("section %q has no column %q (%v)", s.Title, name, s.Columns)
	}
	return i
}

// The 23 §6 ruler bodies: G1 mid of a sword cultivator is 1.08 / 1.02 /
// 1.03 of the node anchors (bare 50%×1.10 / 60% / 50% plus equipment
// 50% / 40% / 50% × 1.06); the attack end takes the DPS band's attack top
// and HP, defense bottom (04 §3.1).
func TestRulerBodies(t *testing.T) {
	e := formalCombat(t)
	_, mid, err := e.bodyTargets(e.Ruler.Node, "qmj", "DPS", "G1", "MID")
	if err != nil {
		t.Fatal(err)
	}
	_, atk, _ := e.bodyTargets(e.Ruler.Node, "qmj", "DPS", "G1", "ATTACK")
	anchors, err := e.anchors()
	if err != nil {
		t.Fatal(err)
	}
	ratio := func(v, a int64) float64 { return float64(v) / float64(a) }
	near := func(x, want float64) bool { return x > want-0.001 && x < want+0.001 }
	if r := ratio(mid[0], anchors.Attack); r < 1.075 || r > 1.085 {
		t.Errorf("G1 mid attack ratio %.4f", r)
	}
	if r := ratio(mid[1], anchors.HP); r < 1.015 || r > 1.03 {
		t.Errorf("G1 mid HP ratio %.4f", r)
	}
	if !near(ratio(atk[0], anchors.Attack), 1.12) || !near(ratio(atk[1], anchors.HP), 0.92) || !near(ratio(atk[2], anchors.Defense), 0.90) {
		t.Errorf("G1 attack end %v of %+v", atk, anchors)
	}
	_, g3, _ := e.bodyTargets(e.Ruler.Node, "qmj", "DPS", "G3", "MID")
	if g3[0] <= mid[0] {
		t.Errorf("G3 ruler attack %d not above G1 %d", g3[0], mid[0])
	}
}

// shj-sim rotation: the eight manuals' 60 s dummy from the formal
// configuration, with the 04 §9 judgement and the deviation from the §9.1
// static coefficients; the same seed gives the same report.
func TestRotationFromFormalConfig(t *testing.T) {
	e := formalCombat(t)
	o := CombatOptions{Seed: 1, Seeds: 2}
	r, err := Rotation(e, o)
	if err != nil {
		t.Fatal(err)
	}
	s := section(t, r, "60 秒木桩")
	if len(s.Rows) != 8 {
		t.Fatalf("%d rows", len(s.Rows))
	}
	for _, c := range []string{"manual", "coef_per_s", "static", "deviation", "dps_p50", "share_of_reference", "control_60_ms", "mobility_60_mm", "verdict"} {
		col(t, s, c)
	}
	for _, row := range s.Rows {
		if row[col(t, s, "coef_per_s")] == "0.0000" {
			t.Errorf("%s deals no damage", row[0])
		}
	}
	for _, m := range []string{"wly_qi", "wly_feng"} {
		i := slices.IndexFunc(s.Rows, func(row []string) bool { return row[0] == m })
		if v := s.Rows[i][col(t, s, "verdict")]; v != "PASS" && v != "OUTSIDE_TARGET" {
			t.Errorf("%s verdict %q", m, v)
		}
	}
	section(t, r, "御兽三轴")
	again, _ := Rotation(e, o)
	a, _ := r.JSON()
	b, _ := again.JSON()
	if !bytes.Equal(a, b) {
		t.Error("same seed, different report")
	}
}

// matrixRecords are the nine records of every cell (07_qa/02 §4.1).
var matrixRecords = []string{"dps", "burst_3", "ehp", "recovery_5", "control_60_ms", "mobility_60_mm", "resource_curve", "ttk_p50_s", "failure"}

// shj-sim matrix: 128 cells from the formal configuration, each with the
// nine records and a replay ID; failing cells go to the review list with
// their replay IDs; the G3/G1 scan judges every manual against
// band_ratio_limit.
func TestMatrixFromFormalConfig(t *testing.T) {
	e := formalCombat(t)
	r, err := Matrix(e, CombatOptions{Seed: 1, Seeds: 2})
	if err != nil {
		t.Fatal(err)
	}
	s := section(t, r, "128 格")
	if len(s.Rows) != 128 {
		t.Fatalf("%d cells", len(s.Rows))
	}
	if err := checkRecords(s, matrixRecords); err != nil {
		t.Fatal(err)
	}
	rep := col(t, s, "replay")
	for _, row := range s.Rows {
		if !strings.HasPrefix(row[rep], "matrix:") {
			t.Fatalf("cell %s replay %q", row[0], row[rep])
		}
		if f := row[col(t, s, "failure")]; f != "-" && !slices.ContainsFunc(r.Review, func(x string) bool { return strings.Contains(x, row[rep]) }) {
			t.Errorf("failing cell %s (%s) not in the review list", row[0], f)
		}
	}
	g := section(t, r, "G3/G1")
	if len(g.Rows) != 8 {
		t.Fatalf("G3/G1 rows %d", len(g.Rows))
	}
	col(t, g, "pve_dps_ratio")
	col(t, g, "pvp_ehp_ratio")
	col(t, g, "verdict")
}

// Generation fails when a cell misses one of the nine records.
func TestMatrixRecordsRequired(t *testing.T) {
	s := Section{Title: "128 格", Columns: append([]string{"cell"}, matrixRecords...), Rows: [][]string{{"x", "1", "2", "3", "4", "5", "6", "7", "8", "-"}}}
	if err := checkRecords(s, matrixRecords); err != nil {
		t.Fatalf("complete cell refused: %v", err)
	}
	s.Rows[0][3] = ""
	if err := checkRecords(s, matrixRecords); err == nil {
		t.Fatal("empty record accepted")
	}
	s.Columns = s.Columns[:5]
	if err := checkRecords(s, matrixRecords); err == nil {
		t.Fatal("missing column accepted")
	}
}

// shj-sim duel: ordered pairs × bands × ends with win rate (A on each side
// half the games), side-0 win rate, fight duration and one-way kill time
// percentiles (04 §3.1 A→B and B→A), resource and the DEC-2026-012 verdict
// on the one-way A→B time (DEC-2026-098).
func TestDuelFromFormalConfig(t *testing.T) {
	e := formalCombat(t)
	r, err := Duel(e, CombatOptions{Seed: 1, Seeds: 2})
	if err != nil {
		t.Fatal(err)
	}
	s := section(t, r, "有序对局")
	if len(s.Rows) != 8*8*3*3 {
		t.Fatalf("%d duels", len(s.Rows))
	}
	for _, c := range []string{"band", "end", "a", "b", "class", "a_win_rate", "side0_win_rate", "fight_p50_s", "fight_p90_s",
		"ttk_ab_p10_s", "ttk_ab_p50_s", "ttk_ab_p90_s", "ttk_ba_p50_s", "ttk_ba_p90_s", "a_mp_spent_p50", "verdict", "replay"} {
		col(t, s, c)
	}
	v := col(t, s, "verdict")
	for _, row := range s.Rows {
		if !slices.Contains([]string{"PASS", "OUTSIDE_OBSERVATION", "BLOCKING"}, row[v]) {
			t.Fatalf("duel %v verdict %q", row[:4], row[v])
		}
	}
}

// shj-sim replay: a replay ID reproduces the same event stream.
func TestReplayReproducesEvents(t *testing.T) {
	e := formalCombat(t)
	r, err := Matrix(e, CombatOptions{Seed: 3, Seeds: 1})
	if err != nil {
		t.Fatal(err)
	}
	s := section(t, r, "128 格")
	id := s.Rows[5][col(t, s, "replay")]
	a, err := Replay(e, id)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Replay(e, id)
	if a.Markdown() != b.Markdown() || len(section(t, a, "事件流水").Rows) == 0 {
		t.Fatal("replay not reproducible or empty")
	}
	if !strings.Contains(strings.Join(a.Notes, "\n"), "事件哈希") {
		t.Fatalf("notes %v", a.Notes)
	}
	if _, err := Replay(e, "matrix:nope:1"); err == nil {
		t.Fatal("unknown replay ID accepted")
	}
}
