package sim

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"runtime"
	"slices"
	"strconv"
	"sync"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/soul"
)

// legalitySection generates GenSamples equipment instances from the loot
// requests of the regular pools (each request reused with fresh generation
// event IDs until the count is reached) and rechecks every instance's
// budget and per-piece rules (07 §7, §16.1); it draws SoulSamples soul
// grades on the scene pools and generates every soul request (08 §18.1).
func legalitySection(ip item.Params, sp soul.Params, lp loot.Params, res []stratumResult, in LootInput) (Section, error) {
	s := Section{Title: "生成合法性", Columns: []string{"check", "samples", "illegal", "errors"}}
	var reqs []item.GenerateRequest
	var souls []soul.GenerateRequest
	for _, x := range res {
		reqs = append(reqs, x.t.equipReqs...)
		souls = append(souls, x.t.soulReqs...)
	}
	if len(reqs) == 0 {
		return s, fmt.Errorf("sim: no equipment request to generate")
	}
	ill, errs := parallelCount(in.GenSamples, func(i int64) (bool, error) {
		req := reqs[i%int64(len(reqs))]
		req.GenEventID = (in.Seed+7)*stratumSeedStride + uint64(i)
		if req.AptitudeScheme == "" {
			req.AptitudeScheme = bind.SchemeNatural
		}
		g, err := item.Generate(ip, req, contract.PlatformStreams{})
		if err != nil {
			return false, err
		}
		return !g.Budget.Fits || item.CheckInstanceRules(ip, g.Instance) != nil, nil
	})
	s.Rows = append(s.Rows, []string{"equipment.generate", i64(in.GenSamples), i64(ill), i64(errs)})
	soulIll, soulErrs := soulEligibility(lp, res, in)
	s.Rows = append(s.Rows, []string{"soul.grade_eligibility", i64(in.SoulSamples), i64(soulIll), i64(soulErrs)})
	gi, ge := parallelCount(int64(len(souls)), func(i int64) (bool, error) {
		g, err := soul.Generate(sp, wildSoul(souls[i]), contract.PlatformStreams{})
		if err != nil {
			return false, err
		}
		return g.Instance.Grade != souls[i].Grade, nil
	})
	s.Rows = append(s.Rows, []string{"soul.generate", i64(int64(len(souls))), i64(gi), i64(ge)})
	return s, nil
}

// soulEligibility draws soul grades on every stratum's scene pool and
// counts draws of a grade the scene may not yield, and top grades from a
// stratum whose souls are blocked (instance versions, 10 §10.2).
func soulEligibility(p loot.Params, res []stratumResult, in LootInput) (int64, int64) {
	var scenes []stratumResult
	for _, x := range res {
		if len(x.soulDist) > 0 {
			scenes = append(scenes, x)
		}
	}
	if len(scenes) == 0 {
		return 0, in.SoulSamples
	}
	return parallelCount(in.SoulSamples, func(i int64) (bool, error) {
		x := scenes[i%int64(len(scenes))]
		gi, err := contract.PlatformStreams{}.Gen((in.Seed+11)*stratumSeedStride+uint64(i), soul.GenStepGrade).WeightedPick(x.soulDist)
		if err != nil {
			return false, err
		}
		blocked := x.t.soulRolls == 0 && slices.Contains(p.TopGrades, p.Grades[gi])
		return x.soulDist[gi] == 0 || blocked, nil
	})
}

// parallelCount runs f for 0..n-1 on all cores and counts true results and
// errors; the count does not depend on scheduling.
func parallelCount(n int64, f func(int64) (bool, error)) (int64, int64) {
	workers := int64(runtime.GOMAXPROCS(0))
	counts := make([][2]int64, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := w; i < n; i += workers {
				bad, err := f(i)
				if err != nil {
					counts[w][1]++
				} else if bad {
					counts[w][0]++
				}
			}
		}()
	}
	wg.Wait()
	var bad, errs int64
	for _, c := range counts {
		bad += c[0]
		errs += c[1]
	}
	return bad, errs
}

func legalityFailures(s Section) []string {
	var out []string
	for _, r := range s.Rows {
		if r[2] != "0" || r[3] != "0" {
			out = append(out, fmt.Sprintf("生成合法性 %s：%s 个样本中非法 %s、出错 %s", r[0], r[1], r[2], r[3]))
		}
	}
	return out
}

// reachSection is the source reachability report of loot.EnumerateSources
// (P0-G06 第 4 条): uniques, sets, equipment grades, soul grades and soul
// species (one ability each); illegal routes are top grades from a tier
// that may not yield them and replacements below their tier or grade floor.
func reachSection(p loot.Params) (Section, error) {
	routes, err := loot.EnumerateSources(p)
	if err != nil {
		return Section{}, err
	}
	s := Section{Title: "来源可达性", Columns: []string{"kind", "targets", "reachable", "unreachable", "illegal", "missing", "scene_pool_only"}}
	tierOf := map[string]loot.Tier{}
	for _, m := range p.Monsters {
		tierOf[m.ID] = m.Tier
	}
	got := map[string]map[string]bool{}
	illegal := map[string]int{}
	mark := func(kind, id string) {
		if got[kind] == nil {
			got[kind] = map[string]bool{}
		}
		got[kind][id] = true
	}
	for _, r := range routes {
		for _, o := range r.Origins {
			if bad := illegalOrigin(p, r, o, tierOf[o.Monster]); bad != "" {
				illegal[bad]++
			}
		}
		switch r.Kind {
		case loot.RouteEquipment:
			mark("equipment_grade", string(r.Grade))
			if r.UniqueID != "" {
				mark("unique", string(r.UniqueID))
			}
			if r.SetID != "" {
				mark("set", string(r.SetID))
			}
		case loot.RouteSoul:
			mark("soul_grade", string(r.Grade))
			mark("soul_species", string(r.Species))
		}
	}
	pools := scenePoolGrades(p)
	for _, k := range reachTargets(p) {
		var missing, poolOnly []string
		for _, id := range k.ids {
			switch {
			case got[k.kind][id]:
			case pools[k.kind][id]:
				poolOnly = append(poolOnly, id)
			default:
				missing = append(missing, id)
			}
		}
		s.Rows = append(s.Rows, []string{k.kind, strconv.Itoa(len(k.ids)), strconv.Itoa(len(k.ids) - len(missing)), strconv.Itoa(len(missing)),
			strconv.Itoa(illegal[k.kind]), fmt.Sprint(missing), fmt.Sprint(poolOnly)})
	}
	return s, nil
}

// scenePoolGrades lists the grades the cave scene pools can yield: cave
// monsters are entered in P1 and P2, so a cave grade has no monster route
// yet and is reachable through its scene pool (10 §10.1; 08 §11.1).
func scenePoolGrades(p loot.Params) map[string]map[string]bool {
	out := map[string]map[string]bool{"equipment_grade": {}, "soul_grade": {}}
	add := func(kind string, sel []loot.PoolRule, pools []loot.QualityPool) {
		for _, r := range sel {
			if r.CaveTier == "" {
				continue
			}
			for _, q := range pools {
				if q.ID != r.Pool {
					continue
				}
				for gi, w := range q.Weights {
					if w > 0 && gi < len(p.Grades) {
						out[kind][string(p.Grades[gi])] = true
					}
				}
			}
		}
	}
	add("equipment_grade", p.PoolSelect, p.QualityPools)
	add("soul_grade", p.SoulPoolSelect, p.SoulQualityPools)
	return out
}

type reachTarget struct {
	kind string
	ids  []string
}

func reachTargets(p loot.Params) []reachTarget {
	var uniques, sets, grades, species []string
	for _, u := range p.Uniques {
		uniques = append(uniques, string(u.ID))
	}
	for _, x := range p.Sets {
		sets = append(sets, string(x.ID))
	}
	for _, g := range p.Grades {
		grades = append(grades, string(g))
	}
	add := func(id build.SpeciesID) {
		if !slices.Contains(species, string(id)) {
			species = append(species, string(id))
		}
	}
	for _, r := range p.Regions {
		for _, id := range append(slices.Clone(r.Common), r.Rare...) {
			add(id)
		}
	}
	for _, m := range p.Monsters {
		for _, w := range m.Species {
			add(w.Species)
		}
	}
	slices.Sort(species)
	return []reachTarget{{"unique", uniques}, {"set", sets}, {"equipment_grade", grades}, {"soul_grade", grades}, {"soul_species", species}}
}

// illegalOrigin names the kind whose route is illegal at this origin, or "".
func illegalOrigin(p loot.Params, r loot.SourceRoute, o loot.RouteOrigin, tier loot.Tier) string {
	top := slices.Contains(p.TopGrades, r.Grade)
	switch r.Kind {
	case loot.RouteEquipment:
		if top && !slices.Contains(p.TopGradeTiers, tier) {
			return "equipment_grade"
		}
		if (r.UniqueID != "" || r.SetID != "") && !slices.Contains(p.Replace.Tiers, tier) {
			if r.UniqueID != "" {
				return "unique"
			}
			return "set"
		}
	case loot.RouteSoul:
		if slices.Contains(p.InstanceNoSoulTiers, tier) && !o.FieldEvent {
			return "soul_grade"
		}
	}
	return ""
}

func reachFailures(s Section) []string {
	var out []string
	for _, r := range s.Rows {
		if r[3] != "0" || r[4] != "0" {
			out = append(out, fmt.Sprintf("来源可达性 %s：不可达 %s %s，非法可达 %s", r[0], r[3], r[5], r[4]))
		}
	}
	return out
}
