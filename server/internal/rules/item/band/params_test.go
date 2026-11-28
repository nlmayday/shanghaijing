package band

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item/itemtest"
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

func gradeCount(t *testing.T, s string) GradeCount {
	g, n, _ := strings.Cut(s, ":")
	return GradeCount{Grade: build.Grade(g), Count: int(atoi(t, n))}
}

func parseBand(t *testing.T, r []string) BandRule {
	b := BandRule{Band: build.Band(r[1])}
	for _, kv := range r[2:] {
		k, v, _ := strings.Cut(kv, "=")
		switch k {
		case "min_realm":
			b.MinRealm = build.RealmID(v)
		case "equip":
			mode, realm, _ := strings.Cut(v, ":")
			b.Equip = EquipLayer{Mode: LayerMode(mode), Realm: build.RealmID(realm)}
		case "grade_slots":
			b.GradeSlots = gradeCount(t, v)
		case "enhance":
			b.Enhance = int(atoi(t, v))
		case "qualified":
			b.Qualified = int(atoi(t, v))
		case "key_apt":
			b.KeyApt = num.BPS(atoi(t, v))
		case "other_apt":
			b.OtherApt = num.BPS(atoi(t, v))
		case "sets":
			for _, combo := range strings.Split(v, "|") {
				var c SetCombo
				for _, n := range strings.Split(combo, "+") {
					c = append(c, int(atoi(t, n)))
				}
				b.SetCombos = append(b.SetCombos, c)
			}
		case "min_set":
			b.MinSetPieces = int(atoi(t, v))
		case "souls":
			b.Souls = int(atoi(t, v))
		case "soul_stages":
			for _, st := range strings.Split(v, "|") {
				realm, n, _ := strings.Cut(st, ":")
				b.SoulStages = append(b.SoulStages, SoulStage{From: build.RealmID(realm), Souls: int(atoi(t, n))})
			}
		case "soul_grade":
			b.SoulGrade = gradeCount(t, v)
		case "wild_grade":
			b.WildGrade = gradeCount(t, v)
		case "distinct_active":
			b.DistinctActive = v == "1"
		case "natal":
			b.Natal = v == "1"
		default:
			t.Fatalf("band rule key %s", k)
		}
	}
	return b
}

// loadParams builds band Params from testdata; item parameters come from the
// item package's expectation files.
func loadParams(t *testing.T) Params {
	t.Helper()
	p := Params{FormulaVersion: "BAND-TEST", Item: itemtest.Load(t, "../.."), Qualified: map[build.ManualID][]build.AffixID{},
		SoulCategory: map[build.SourceType]string{}, Ruler: RulerSpec{Grade: map[build.Band]build.Grade{},
			KeyApt: map[build.Band]num.BPS{}, OtherApt: map[build.Band]num.BPS{}, Enhance: map[build.Band]int{},
			Tier: map[build.Band]int{}, Affixes: map[Role]map[build.Band][]AffixCount{}}}
	manuals := map[build.ManualID]*ManualRuler{}
	var order []build.ManualID
	for _, r := range readRows(t, "testdata/band.txt") {
		switch r[0] {
		case "realm_order":
			for _, x := range r[1:] {
				p.RealmOrder = append(p.RealmOrder, build.RealmID(x))
			}
		case "key_slots":
			for _, x := range r[1:] {
				p.KeySlots = append(p.KeySlots, build.SlotID(x))
			}
		case "enhance_bonus":
			for _, x := range r[1:] {
				p.EnhanceBonus = append(p.EnhanceBonus, num.BPS(atoi(t, x)))
			}
		case "soul_category":
			p.SoulCategory[build.SourceType(r[1])] = r[2]
		case "band":
			p.Bands = append(p.Bands, parseBand(t, r))
		case "qualified":
			for _, x := range strings.Split(r[2], ",") {
				p.Qualified[build.ManualID(r[1])] = append(p.Qualified[build.ManualID(r[1])], build.AffixID(x))
			}
		case "ruler_grade":
			p.Ruler.Grade[build.Band(r[1])] = build.Grade(r[2])
		case "ruler_apt":
			p.Ruler.KeyApt[build.Band(r[1])] = num.BPS(atoi(t, r[2]))
			p.Ruler.OtherApt[build.Band(r[1])] = num.BPS(atoi(t, r[3]))
		case "ruler_enhance":
			p.Ruler.Enhance[build.Band(r[1])] = int(atoi(t, r[2]))
		case "ruler_tier":
			p.Ruler.Tier[build.Band(r[1])] = int(atoi(t, r[2]))
		case "ruler_affix":
			role := Role(r[1])
			if p.Ruler.Affixes[role] == nil {
				p.Ruler.Affixes[role] = map[build.Band][]AffixCount{}
			}
			for _, x := range r[3:] {
				id, n, _ := strings.Cut(x, ":")
				p.Ruler.Affixes[role][build.Band(r[2])] = append(p.Ruler.Affixes[role][build.Band(r[2])],
					AffixCount{Affix: build.AffixID(id), Count: int(atoi(t, n))})
			}
		case "manual":
			m := &ManualRuler{Manual: build.ManualID(r[1]), Class: build.ClassID(r[2]), Role: Role(r[3]),
				Sets: map[build.Band][]SetPieces{}, Souls: map[build.Band][]RulerSoul{}}
			for _, s := range strings.Split(r[4], ",") {
				m.Skills = append(m.Skills, build.SkillID(s))
			}
			manuals[m.Manual] = m
			order = append(order, m.Manual)
		case "ruler_set":
			m := manuals[build.ManualID(r[1])]
			for _, x := range r[3:] {
				set, slots, _ := strings.Cut(x, ":")
				sp := SetPieces{Set: build.SetID(set)}
				for _, s := range strings.Split(slots, ",") {
					sp.Slots = append(sp.Slots, build.SlotID(s))
				}
				m.Sets[build.Band(r[2])] = append(m.Sets[build.Band(r[2])], sp)
			}
		case "ruler_soul":
			m := manuals[build.ManualID(r[1])]
			for _, x := range r[3:] {
				f := strings.Split(x, ":")
				m.Souls[build.Band(r[2])] = append(m.Souls[build.Band(r[2])], RulerSoul{Species: build.SpeciesID(f[0]),
					Skill: build.SkillID(f[1]), Grade: build.Grade(f[2]), SourceType: build.SourceType(f[3])})
			}
		default:
			t.Fatalf("band.txt: unknown key %s", r[0])
		}
	}
	for _, id := range order {
		p.Manuals = append(p.Manuals, *manuals[id])
	}
	return p
}
