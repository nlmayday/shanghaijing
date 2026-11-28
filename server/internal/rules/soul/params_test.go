package soul

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

func readRows(t testing.TB, path string) [][]string {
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

func atoi(t testing.TB, s string) int64 {
	t.Helper()
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

func list(s string) []string {
	if s == "-" {
		return nil
	}
	return strings.Split(s, ",")
}

func speciesList(s string) []build.SpeciesID {
	var out []build.SpeciesID
	for _, x := range list(s) {
		out = append(out, build.SpeciesID(x))
	}
	return out
}

func mustRounding(t testing.TB, s string) num.Rounding {
	t.Helper()
	m, err := num.ParseRounding(s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// loadParams reads testdata/soul.txt (and, when present, craft.txt) into Params.
func loadParams(t testing.TB) Params {
	t.Helper()
	p := Params{FormulaVersion: "SOUL-TEST", CategoryByType: map[build.SourceType]SourceCategory{}}
	species := map[build.SpeciesID]int{}
	for _, r := range readRows(t, "testdata/soul.txt") {
		switch r[0] {
		case "ability_rounding":
			p.AbilityRounding = mustRounding(t, r[1])
		case "passive_rounding":
			p.PassiveRounding = mustRounding(t, r[1])
		case "compatibility_max":
			p.CompatibilityMax = int(atoi(t, r[1]))
		case "grade":
			p.Grades = append(p.Grades, GradeRow{Grade: build.Grade(r[1]), Order: int(atoi(t, r[2])),
				Coefficient: num.RatioFP(atoi(t, r[3])), BudgetIndex: atoi(t, r[4]), MutationRate: num.BPS(atoi(t, r[5]))})
		case "band":
			p.Bands = append(p.Bands, BandRow{Band: r[1], Min: num.BPS(atoi(t, r[2])), Max: num.BPS(atoi(t, r[3])), Weight: uint64(atoi(t, r[4]))})
		case "category":
			c := SourceCategory(r[1])
			p.Categories = append(p.Categories, CategoryRule{Category: c, MaxGrade: build.Grade(r[2]),
				MutationAllowed: r[3] == "1", Bound: c != CategoryWild})
		case "map":
			p.CategoryByType[build.SourceType(r[1])] = SourceCategory(r[2])
		case "realm":
			p.Realms = append(p.Realms, RealmRow{Realm: build.RealmID(r[1]), Order: int(atoi(t, r[2])), Radicand: num.RealmRadicand(atoi(t, r[3]))})
		case "species":
			species[build.SpeciesID(r[1])] = len(p.Species)
			p.Species = append(p.Species, SpeciesRow{Species: build.SpeciesID(r[1]), NatalSelectable: r[3] == "1",
				Scaling: ScalingTarget(r[4]), Skill: skill.Contract{SkillID: build.SkillID(r[2]), Owner: r[1],
					Windup: num.Millis(atoi(t, r[5])), Cooldown: num.Millis(atoi(t, r[6])),
					Range: num.Millimetres(atoi(t, r[7])), Radius: num.Millimetres(atoi(t, r[8])), Duration: num.Millis(atoi(t, r[9]))}})
		case "value":
			i := species[build.SpeciesID(r[1])]
			p.Species[i].Values = append(p.Species[i].Values, ValueComponent{ID: r[2], Kind: ValueKind(r[3]), Base: atoi(t, r[4]), Scales: r[5] == "1"})
		case "passive":
			row := PassiveRow{Passive: build.PassiveID(r[1]), Basis: ScaleBasis(r[2]), PerPoint: num.RatioFP(atoi(t, r[3])), Species: speciesList(r[6])}
			if r[4] != "-" {
				row.Condition = attr.ConditionTag(r[4])
			}
			for _, s := range list(r[5]) {
				row.Stats = append(row.Stats, attr.StatID(s))
			}
			p.Passives = append(p.Passives, row)
		case "mutation":
			row := MutationRow{Mutation: build.MutationID(r[1]), EffectID: r[2], ICD: num.Millis(atoi(t, r[3])), Species: speciesList(r[4])}
			for _, m := range list(r[5]) {
				row.ExclusiveWith = append(row.ExclusiveWith, build.MutationID(m))
			}
			p.Mutations = append(p.Mutations, row)
		default:
			t.Fatalf("soul.txt: unknown row %v", r)
		}
	}
	loadCraft(t, &p)
	return p
}
