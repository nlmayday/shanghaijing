package bind

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Parameter sets of the reward ledger and cycle binding (ISS-114: kept as
// parameter sets until the P1 contract decides on tables, DEC-2026-085).
const (
	ledgerSet     = "ECO-REWARD-LEDGER-V1"
	cycleSet      = "ECO-CYCLE-V1"
	graduationSet = "COMBAT-GRADUATION-TARGET-V1"
)

// Fixed parts of the ledger key names (rules/econ/testdata/ledger.txt).
const (
	budgetPrefix   = "BUD-"
	questSubPrefix = "QUEST-"
	reserveSub     = "reserve"
	msPerMilliHour = msPerHour / 1000
)

var (
	questTierKey = regexp.MustCompile(`^quest\.(tier_[0-9_]+)\.from_node$`)
	questSubKey  = regexp.MustCompile(`^quest\.(tier_[0-9_]+)\.([a-z_]+)\.stone_r$`)
	auditKey     = regexp.MustCompile(`^audit\.(g[0-9]+)\.node_([0-9]+)\.from_level$`)
	bandP50Key   = regexp.MustCompile(`^(g[0-9]+)\.p50$`)
)

// machineID turns a configuration key part (cult_quest) into the ledger's
// machine code (CULT-QUEST).
func machineID(s string) string { return strings.ToUpper(strings.ReplaceAll(s, "_", "-")) }

// setReader reads one parameter set; a missing key fails the binding.
type setReader struct {
	set  string
	ps   gamedata.ParamSet
	miss []string
}

func newSetReader(c *bctx, set string) (*setReader, error) {
	ps, ok := c.src.ParamSet(set)
	if !ok {
		return nil, fmt.Errorf("%w: parameter set %s", ErrMissingParam, set)
	}
	return &setReader{set: set, ps: ps}, nil
}

func (r *setReader) int(key string) int64 {
	p, ok := r.ps.Params[key]
	n, isInt := p.Value.(int64)
	if !ok || !isInt {
		r.miss = append(r.miss, key)
	}
	return n
}

func (r *setReader) str(key string) string {
	p, ok := r.ps.Params[key]
	if !ok {
		r.miss = append(r.miss, key)
	}
	return asString(p.Value)
}

// milliHours reads a duration parameter (any duration suffix) as 1/1000 h.
func (r *setReader) milliHours(key string) int64 {
	p, ok := r.ps.Params[key]
	scale, dur := durationScale[p.Type]
	n, isInt := p.Value.(int64)
	if !ok || !dur || !isInt {
		r.miss = append(r.miss, key)
		return 0
	}
	return n * scale / msPerMilliHour
}

// names lists the first key part after prefix for keys ending in suffix.
func (r *setReader) names(prefix, suffix string) []string {
	var out []string
	for k := range r.ps.Params {
		if strings.HasPrefix(k, prefix) && strings.HasSuffix(k, suffix) {
			out = append(out, strings.TrimSuffix(strings.TrimPrefix(k, prefix), suffix))
		}
	}
	slices.Sort(out)
	return out
}

func (r *setReader) err() error {
	if len(r.miss) == 0 {
		return nil
	}
	slices.Sort(r.miss)
	return fmt.Errorf("%w: param:%s %v", ErrMissingParam, r.set, r.miss)
}

// bindLedger reads ECO-REWARD-LEDGER-V1 into the ledger part of econ.Params
// (02_requirements/00 §3–§3.4, §5).
func bindLedger(c *bctx, p *econ.Params) error {
	r, err := newSetReader(c, ledgerSet)
	if err != nil {
		return err
	}
	for i := range p.Realms {
		p.Realms[i].StayMilliHours = r.milliHours("realm." + string(p.Realms[i].Realm) + ".stay_h")
	}
	for _, id := range r.names("stone_source.", ".cap_r") {
		key := "stone_source." + id
		p.StoneSources = append(p.StoneSources, econ.StoneSource{ID: machineID(id), CapR: r.int(key + ".cap_r"), ExpectedR: r.int(key + ".expected_r")})
	}
	p.NormalCultivationShare = num.BPS(r.int("cultivation.normal_share_bps"))
	for _, id := range r.names("cultivation.", ".cap_bps") {
		key := "cultivation." + id
		p.CultAccounts = append(p.CultAccounts, econ.CultAccount{ID: econ.AccountID(machineID(id)),
			Cap: num.BPS(r.int(key + ".cap_bps")), Expected: num.BPS(r.int(key + ".expected_bps"))})
	}
	for _, id := range stringsOf(r.ps.Params["cultivation.independent_accounts"].Value) {
		p.CultAccounts = append(p.CultAccounts, econ.CultAccount{ID: econ.AccountID(machineID(id)), Independent: true})
	}
	for _, name := range r.names("budget.", ".stone_cap_r") {
		// BUD-ACHIEVE has no cultivation account and is not a ledger
		// account of econ.Params; BudgetNotes reports it (DEC-2026-085).
		if _, ok := r.ps.Params["budget."+name+".cultivation_account"]; ok {
			p.Budgets = append(p.Budgets, ledgerBudget(r, name))
		}
	}
	p.MaterialPoolCapMilli = r.int("budget.material_pool_cap_milli")
	quest := r.str("quest.budget")
	p.QuestBudget = budgetID(quest, r.str("budget."+quest+".cultivation_account"))
	p.QuestTiers = ledgerQuestTiers(r)
	p.RVector = econ.RVectorParams{CultivationShare: num.BPS(r.int("r_vector.cultivation_share_bps")), Minutes: r.int("r_vector.minutes"),
		StoneR: r.int("r_vector.stone_r"), MaterialMilli: r.int("r_vector.material_milli"), EquipmentMilli: r.int("r_vector.equipment_milli")}
	// Main-quest packages as shares of R_i (25 §1; P2-B14): quest_package.<qr_x>.*_bps.
	for _, id := range r.names("quest_package.", ".cultivation_bps") {
		key := "quest_package." + id
		p.QuestPackages = append(p.QuestPackages, econ.QuestPackage{ID: econ.QuestPackageID(machineID(id)),
			CultivationBPS: num.BPS(r.int(key + ".cultivation_bps")), StoneBPS: num.BPS(r.int(key + ".stone_bps")),
			MaterialBPS: num.BPS(r.int(key + ".material_bps"))})
	}
	return r.err()
}

// budgetID is reward_bundles.budget_id: BUD-QUEST/CULT-QUEST.
func budgetID(name, cult string) econ.BudgetID {
	return econ.BudgetID(budgetPrefix + machineID(name) + "/" + machineID(cult))
}

// ledgerBudget reads one budget account. The design gives no equipment cap
// (ISS-114, DEC-2026-085), so EquipmentCapMilli stays 0 and the workbench
// reports it as not set.
func ledgerBudget(r *setReader, name string) econ.BudgetAccount {
	key := "budget." + name
	cult := r.str(key + ".cultivation_account")
	return econ.BudgetAccount{ID: budgetID(name, cult), StoneCapR: r.int(key + ".stone_cap_r"), CultAccount: econ.AccountID(machineID(cult)),
		MaterialCapMilli: r.int(key + ".material_cap_milli"), InMaterialPool: r.int(key+".in_material_pool") == 1}
}

func ledgerQuestTiers(r *setReader) []econ.QuestTier {
	subs := map[string][]string{}
	for k := range r.ps.Params {
		if m := questSubKey.FindStringSubmatch(k); m != nil {
			subs[m[1]] = append(subs[m[1]], m[2])
		}
	}
	var out []econ.QuestTier
	for k := range r.ps.Params {
		m := questTierKey.FindStringSubmatch(k)
		if m == nil {
			continue
		}
		key := "quest." + m[1]
		t := econ.QuestTier{FromNode: build.Node(r.int(key + ".from_node")), ToNode: build.Node(r.int(key + ".to_node"))}
		names := subs[m[1]]
		slices.Sort(names)
		for _, s := range names {
			sk := key + "." + s
			sub := econ.QuestSub{ID: econ.SubBudgetID(questSubPrefix + machineID(s)), StoneR: r.int(sk + ".stone_r"),
				Cult: num.BPS(r.int(sk + ".cultivation_bps")), MaterialMilli: r.int(sk + ".material_milli"), Reserve: s == reserveSub}
			if sub.Reserve {
				sub.ID = econ.SubBudgetID(machineID(s))
			}
			t.Subs = append(t.Subs, sub)
		}
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b econ.QuestTier) int { return cmp.Compare(a.FromNode, b.FromNode) })
	return out
}

// bindCycle reads ECO-CYCLE-V1 and the G2/G3 P50 of
// COMBAT-GRADUATION-TARGET-V1 into econ.CycleParams (00 §4, §5, §9, §10;
// 22 §2.1.1; 23 §7). Stays come from the ledger; the G1 stay share and its
// 2–8 hour clamp come from ECO-CYCLE-V1 so econ.G1P50 computes G1 (DEC-2026-087;
// the graduation set's g1.<realm> values only cross-check it).
func bindCycle(c *bctx, p *econ.Params) error {
	r, err := newSetReader(c, cycleSet)
	if err != nil {
		return err
	}
	cy := econ.CycleParams{Stays: map[build.RealmID]int64{}, Redlines: map[build.Band]econ.Redline{},
		MaterialExpected: r.int("material_expected_per_hour"), MaterialConservative: r.int("material_conservative_per_hour"),
		StoneBudget: r.int("stone_budget_per_hour"), StonePerMaterial: r.int("stone_per_material"),
		EnhanceStoneShare: num.BPS(r.int("enhance_stone_share_bps")), P90Factor: r.int("p90_factor"),
		KillsPerHour: r.int("kills_per_hour"), EquipDraw: num.BPS(r.int("equip_draw_bps")), SlotCount: r.int("slot_count"),
		ClassCount: r.int("class_count"), BaoShare: num.BPS(r.int("bao_share_bps")), TargetProbability: num.BPS(r.int("target_probability_bps")),
		G1StayShare: num.BPS(r.int("g1_stay_share_bps")), G1Min: r.milliHours("g1_lo_min"), G1Max: r.milliHours("g1_hi_min")}
	for _, rr := range p.Realms {
		cy.Stays[rr.Realm] = rr.StayMilliHours
	}
	for _, g := range r.names("redline.", ".min_bps") {
		cy.Redlines[build.Band(strings.ToUpper(g))] = econ.Redline{Min: num.BPS(r.int("redline." + g + ".min_bps")), Max: num.BPS(r.int("redline." + g + ".max_bps"))}
	}
	cy.Audits = cycleAudits(r)
	if err := r.err(); err != nil {
		return err
	}
	g, err := newSetReader(c, graduationSet)
	if err != nil {
		return err
	}
	for k := range g.ps.Params {
		m := bandP50Key.FindStringSubmatch(k)
		if m == nil {
			continue
		}
		band := build.Band(strings.ToUpper(m[1]))
		if _, ok := cy.Redlines[band]; ok && band != build.BandG1 {
			cy.Targets = append(cy.Targets, econ.BandTarget{Band: band, P50: g.milliHours(k)})
		}
	}
	slices.SortFunc(cy.Targets, func(a, b econ.BandTarget) int { return cmp.Compare(a.Band, b.Band) })
	p.Cycle = cy
	return g.err()
}

func cycleAudits(r *setReader) []econ.Audit {
	var out []econ.Audit
	for k := range r.ps.Params {
		m := auditKey.FindStringSubmatch(k)
		if m == nil {
			continue
		}
		node, _ := strconv.Atoi(m[2])
		key := "audit." + m[1] + ".node_" + m[2]
		out = append(out, econ.Audit{Band: build.Band(strings.ToUpper(m[1])), Node: build.Node(node),
			From: int(r.int(key + ".from_level")), To: int(r.int(key + ".to_level")),
			InheritNode: build.Node(r.int(key + ".inherit_node")), InheritLevel: int(r.int(key + ".inherit_level"))})
	}
	slices.SortFunc(out, func(a, b econ.Audit) int { return cmp.Or(cmp.Compare(a.Band, b.Band), cmp.Compare(a.Node, b.Node)) })
	return out
}
