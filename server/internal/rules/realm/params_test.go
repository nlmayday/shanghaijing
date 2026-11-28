package realm

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// readRows returns the whitespace-separated fields of every non-comment line
// of a testdata file.
func readRows(t *testing.T, name string) [][]string {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	defer func() { _ = f.Close() }()
	var rows [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rows = append(rows, strings.Fields(line))
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan %s: %v", name, err)
	}
	return rows
}

func atoi(t *testing.T, s string) int64 {
	t.Helper()
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

func keyValues(t *testing.T, name string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, r := range readRows(t, name) {
		out[r[0]] = r[1]
	}
	return out
}

// loadParams builds Params from the testdata files, the way a config loader
// would from realm_nodes, realms and base_stats.
func loadParams(t *testing.T) Params {
	t.Helper()
	var p Params
	p.FormulaVersion = "REALM-TEST"
	for _, r := range readRows(t, "realm_nodes.txt") {
		p.Nodes = append(p.Nodes, NodeRow{
			Node: build.Node(atoi(t, r[0])), Realm: build.RealmID(r[1]), Stage: int(atoi(t, r[2])),
			CultivationRequired: atoi(t, r[3]),
			Attack:              atoi(t, r[4]), HP: atoi(t, r[5]), Defense: atoi(t, r[6]), K: atoi(t, r[7]),
		})
	}
	for _, r := range readRows(t, "realms.txt") {
		p.Realms = append(p.Realms, RealmRow{
			Realm: build.RealmID(r[0]), Order: int(atoi(t, r[1])), Radicand: num.RealmRadicand(atoi(t, r[2])),
			StdCultivationPerHour: atoi(t, r[3]), NormalKillCultivation: atoi(t, r[4]),
		})
	}
	for _, r := range readRows(t, "classes.txt") {
		p.Classes = append(p.Classes, ClassBase{
			Class: build.ClassID(r[0]), HPRatio: num.RatioFP(atoi(t, r[1])), AttackRatio: num.RatioFP(atoi(t, r[2])),
			DefenseRatio: num.RatioFP(atoi(t, r[3])), BaseMP: atoi(t, r[4]), MoveSpeedRatio: num.RatioFP(atoi(t, r[5])),
		})
	}
	kv := keyValues(t, "shared.txt")
	p.NodesPerRealm = int(atoi(t, kv["nodes_per_realm"]))
	p.BareShare = BareShare{
		Attack:  num.BPS(atoi(t, kv["bare_attack_share_bps"])),
		HP:      num.BPS(atoi(t, kv["bare_hp_share_bps"])),
		Defense: num.BPS(atoi(t, kv["bare_defense_share_bps"])),
	}
	p.BaseMoveSpeed = atoi(t, kv["base_move_speed_mm_s"])
	mode, err := num.ParseRounding(kv["bare_rounding"])
	if err != nil {
		t.Fatalf("bare_rounding: %v", err)
	}
	p.BareRounding = mode
	return p
}
