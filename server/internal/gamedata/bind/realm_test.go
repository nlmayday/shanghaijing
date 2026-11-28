package bind

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

var realmTestdata = filepath.Join("..", "..", "rules", "realm", "testdata")

// txtRows reads a whitespace-separated testdata file, skipping comments.
func txtRows(t *testing.T, path string) [][]string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, strings.Fields(line))
	}
	return out
}

func txtKV(t *testing.T, path string) map[string]string {
	kv := map[string]string{}
	for _, r := range txtRows(t, path) {
		kv[r[0]] = r[1]
	}
	return kv
}

func mustInt(t *testing.T, s string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// The realm package binds from the formal configuration and agrees with the
// B line's testdata files; rounding follows DEC-2026-078 (P0-D11, realm).
func TestRealmBindsFromFormalConfig(t *testing.T) {
	b := Bind(formalSnapshot(t))
	if err := b.Err(Realm); err != nil {
		t.Fatalf("realm: %v", err)
	}
	p := b.Realm.Params
	nodes := txtRows(t, filepath.Join(realmTestdata, "realm_nodes.txt"))
	if len(p.Nodes) != len(nodes) {
		t.Fatalf("%d nodes, want %d", len(p.Nodes), len(nodes))
	}
	for i, r := range nodes {
		n := p.Nodes[i]
		got := []int64{int64(n.Node), int64(n.Stage), n.CultivationRequired, n.Attack, n.HP, n.Defense, n.K}
		want := []int64{mustInt(t, r[0]), mustInt(t, r[2]), mustInt(t, r[3]), mustInt(t, r[4]), mustInt(t, r[5]), mustInt(t, r[6]), mustInt(t, r[7])}
		if string(n.Realm) != r[1] || !equalInts(got, want) {
			t.Errorf("node %d = %+v, want %v", i+1, n, r)
		}
	}
	for i, r := range txtRows(t, filepath.Join(realmTestdata, "realms.txt")) {
		g := p.Realms[i]
		if string(g.Realm) != r[0] || int64(g.Order) != mustInt(t, r[1]) || int64(g.Radicand) != mustInt(t, r[2]) ||
			g.StdCultivationPerHour != mustInt(t, r[3]) || g.NormalKillCultivation != mustInt(t, r[4]) {
			t.Errorf("realm %d = %+v, want %v", i, g, r)
		}
	}
	// The testdata spells classes by role; the configuration uses class IDs.
	classOf := map[string]string{"sword": "qmj", "guard": "zyw", "herb": "bcd", "beast": "wly"}
	for _, r := range txtRows(t, filepath.Join(realmTestdata, "classes.txt")) {
		found := false
		for _, c := range p.Classes {
			if string(c.Class) != classOf[r[0]] {
				continue
			}
			found = true
			got := []int64{int64(c.HPRatio), int64(c.AttackRatio), int64(c.DefenseRatio), c.BaseMP, int64(c.MoveSpeedRatio)}
			want := []int64{mustInt(t, r[1]), mustInt(t, r[2]), mustInt(t, r[3]), mustInt(t, r[4]), mustInt(t, r[5])}
			if !equalInts(got, want) {
				t.Errorf("class %s = %v, want %v", c.Class, got, want)
			}
		}
		if !found {
			t.Errorf("class %s missing", classOf[r[0]])
		}
	}
	kv := txtKV(t, filepath.Join(realmTestdata, "shared.txt"))
	if int64(p.NodesPerRealm) != mustInt(t, kv["nodes_per_realm"]) || int64(p.BareShare.Attack) != mustInt(t, kv["bare_attack_share_bps"]) ||
		int64(p.BareShare.HP) != mustInt(t, kv["bare_hp_share_bps"]) || int64(p.BareShare.Defense) != mustInt(t, kv["bare_defense_share_bps"]) ||
		p.BaseMoveSpeed != mustInt(t, kv["base_move_speed_mm_s"]) {
		t.Errorf("shared %+v %+v", p.BareShare, p)
	}
	// DEC-2026-078: bare split rounds half up; each cultivation zone floors;
	// the manual switch fee is ceil(600×15/60×r).
	if p.BareRounding != num.HalfUp || p.Cultivation.Rounding != num.Floor || p.Cultivation.Switch.Rounding != num.Ceil {
		t.Errorf("rounding bare %v cultivation %v switch %v", p.BareRounding, p.Cultivation.Rounding, p.Cultivation.Switch.Rounding)
	}
	checkCultivation(t, p.Cultivation, txtKV(t, filepath.Join(realmTestdata, "cultivation.txt")))
	srcs, err := realm.NakedSources(p, 5, "qmj")
	if err != nil {
		t.Fatal(err)
	}
	var atk int64
	for _, s := range srcs {
		if s.Stat == attr.StatAtkAverage {
			atk += s.Raw
		}
	}
	if atk != 66 {
		t.Errorf("node 5 qmj bare attack %d, want 66 (02_requirements/06 §4.2)", atk)
	}
}

func checkCultivation(t *testing.T, c realm.CultivationParams, kv map[string]string) {
	t.Helper()
	got := map[string]int64{
		"kills_per_std_hour": c.KillsPerStdHour, "normal_kill_share_bps": int64(c.NormalKillShare),
		"catchup_per_node_bps": int64(c.Catchup.PerNode), "catchup_cap_bps": int64(c.Catchup.Cap), "catchup_min_node_diff": int64(c.Catchup.MinNodeDiff),
		"offline_rate_bps": int64(c.Offline.Rate), "offline_daily_cap_std_ms": int64(c.Offline.DailyCapStd), "offline_pass_daily_cap_std_ms": int64(c.Offline.PassDailyCapStd),
		"auto_daily_budget_ms": int64(c.Auto.DailyBudget), "auto_tick_ms": int64(c.Auto.Tick), "auto_cultivation_bps": int64(c.Auto.Cultivation),
		"auto_stone_material_bps": int64(c.Auto.StoneMaterial), "auto_equip_draw_bps": int64(c.Auto.EquipDraw),
		"switch_std_stone_per_hour": c.Switch.StdStonePerHour, "switch_minutes": c.Switch.Minutes, "switch_cooldown_ms": int64(c.Switch.Cooldown),
	}
	for k, v := range got {
		if v != mustInt(t, kv[k]) {
			t.Errorf("cultivation %s = %d, want %s", k, v, kv[k])
		}
	}
	accounts := map[string]realm.AccountID{"account_kill": c.Accounts.Kill, "account_quest": c.Accounts.Quest, "account_catchup": c.Accounts.Catchup,
		"account_pass": c.Accounts.Pass, "account_offline": c.Accounts.Offline, "account_auto": c.Accounts.Auto}
	for k, v := range accounts {
		if string(v) != kv[k] {
			t.Errorf("%s = %s, want %s", k, v, kv[k])
		}
	}
	// CULT-PASS ×1.10 (00 §3.3; DEC-2026-016) from commerce/monthly_pass.
	if int64(c.PassMultiplier) != mustInt(t, kv["pass_multiplier_fp"]) {
		t.Errorf("pass multiplier %d, want %s (commerce/monthly_pass cultivation_bonus)", c.PassMultiplier, kv["pass_multiplier_fp"])
	}
}

// The binding reads the pass multiplier and no longer lists it as a gap.
func TestPassMultiplierNotAGap(t *testing.T) {
	b := Bind(formalSnapshot(t))
	for _, g := range b.Gaps[Realm] {
		if strings.Contains(g, "PassMultiplier") {
			t.Errorf("realm gap still lists the pass multiplier: %s", g)
		}
	}
}

func equalInts(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
