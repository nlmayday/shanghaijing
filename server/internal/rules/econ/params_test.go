package econ

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func readRows(t *testing.T, path string) [][]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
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
		t.Fatalf("scan %s: %v", path, err)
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

// loadParams builds econ Params from the testdata files the way a config
// loader would from the budget accounts, reward vector and realm rows.
func loadParams(t *testing.T) Params {
	t.Helper()
	p := Params{FormulaVersion: "ECON-TEST"}
	var tier *QuestTier
	for _, r := range readRows(t, "testdata/ledger.txt") {
		switch r[0] {
		case "realm":
			p.Realms = append(p.Realms, RealmRow{Realm: build.RealmID(r[1]), Radicand: num.RealmRadicand(atoi(t, r[2])),
				StdCultivationPerHour: atoi(t, r[3]), StayMilliHours: atoi(t, r[4]),
				FirstNode: build.Node(atoi(t, r[5])), LastNode: build.Node(atoi(t, r[6]))})
		case "stone_source":
			p.StoneSources = append(p.StoneSources, StoneSource{ID: r[1], CapR: atoi(t, r[2]), ExpectedR: atoi(t, r[3])})
		case "normal_cultivation_share_bps":
			p.NormalCultivationShare = num.BPS(atoi(t, r[1]))
		case "cult_account":
			p.CultAccounts = append(p.CultAccounts, CultAccount{ID: AccountID(r[1]), Cap: num.BPS(atoi(t, r[2])),
				Expected: num.BPS(atoi(t, r[3])), Independent: r[4] == "1"})
		case "budget":
			p.Budgets = append(p.Budgets, BudgetAccount{ID: BudgetID(r[1]), StoneCapR: atoi(t, r[2]),
				CultAccount: AccountID(r[3]), MaterialCapMilli: atoi(t, r[4]), InMaterialPool: r[5] == "1",
				EquipmentCapMilli: atoi(t, r[6])})
		case "material_pool_cap_milli":
			p.MaterialPoolCapMilli = atoi(t, r[1])
		case "quest_budget":
			p.QuestBudget = BudgetID(r[1])
		case "quest_tier":
			p.QuestTiers = append(p.QuestTiers, QuestTier{FromNode: build.Node(atoi(t, r[1])), ToNode: build.Node(atoi(t, r[2]))})
			tier = &p.QuestTiers[len(p.QuestTiers)-1]
		case "quest_sub":
			tier.Subs = append(tier.Subs, QuestSub{ID: SubBudgetID(r[1]), StoneR: atoi(t, r[2]), Cult: num.BPS(atoi(t, r[3])),
				MaterialMilli: atoi(t, r[4]), Reserve: r[5] == "1"})
		case "r_vector":
			p.RVector = RVectorParams{CultivationShare: num.BPS(atoi(t, r[1])), Minutes: atoi(t, r[2]),
				StoneR: atoi(t, r[3]), MaterialMilli: atoi(t, r[4]), EquipmentMilli: atoi(t, r[5])}
		case "quest_package":
			p.QuestPackages = append(p.QuestPackages, QuestPackage{ID: QuestPackageID(r[1]),
				CultivationBPS: num.BPS(atoi(t, r[2])), StoneBPS: num.BPS(atoi(t, r[3])), MaterialBPS: num.BPS(atoi(t, r[4]))})
		default:
			t.Fatalf("ledger.txt: unknown row %v", r)
		}
	}
	loadTrade(t, &p)
	return p
}
