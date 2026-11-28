package sim

import (
	"bytes"
	"embed"
	"fmt"
	"math"
	"slices"

	"github.com/goccy/go-yaml"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/forge"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

//go:embed scenarios/*.yaml
var scenarioFS embed.FS

// EconomyScenario is one scenario of the 365-day skeleton (11 §11.2). It
// holds player and population assumptions only; P0 has the baseline.
type EconomyScenario struct {
	ID               string `yaml:"id"`
	Days             int    `yaml:"days"`
	Players          int    `yaml:"players"`
	DailyMilliHours  int64  `yaml:"daily_milli_hours"`
	ElitePerKiloHour int64  `yaml:"elite_per_kilo_hour"`
	ListShareBPS     int64  `yaml:"list_share_bps"`
}

// ParseEconomyScenario reads a scenario file; unknown fields fail.
func ParseEconomyScenario(b []byte) (EconomyScenario, error) {
	var sc EconomyScenario
	if err := yaml.NewDecoder(bytes.NewReader(b), yaml.DisallowUnknownField()).Decode(&sc); err != nil {
		return sc, fmt.Errorf("sim: economy scenario: %w", err)
	}
	if sc.ID == "" || sc.Days <= 0 || sc.Players < 2 || sc.DailyMilliHours <= 0 || sc.ElitePerKiloHour < 0 || sc.ListShareBPS < 0 || sc.ListShareBPS > num.BPSScale {
		return sc, fmt.Errorf("sim: economy scenario %q: days, players (≥2), hours must be positive and shares within 0–10000", sc.ID)
	}
	return sc, nil
}

// LoadEconomyScenario reads scenarios/economy_<id>.yaml.
func LoadEconomyScenario(id string) (EconomyScenario, error) {
	b, err := scenarioFS.ReadFile("scenarios/economy_" + id + ".yaml")
	if err != nil {
		return EconomyScenario{}, fmt.Errorf("sim: economy scenario %q: %w", id, err)
	}
	return ParseEconomyScenario(b)
}

// EconomyInput is what shj-sim economy reads.
type EconomyInput struct {
	Loot     loot.Params
	Econ     econ.Params
	Forge    forge.Params
	Scenario EconomyScenario
	Seed     uint64
}

// NewEconomyInput binds the base scenario to the bound packages.
func NewEconomyInput(b bind.Bundle, _ bind.Source) (EconomyInput, error) {
	for _, p := range []bind.Package{bind.Loot, bind.Econ, bind.Forge} {
		if err := b.Err(p); err != nil {
			return EconomyInput{}, err
		}
	}
	sc, err := LoadEconomyScenario("baseline")
	if err != nil {
		return EconomyInput{}, err
	}
	return EconomyInput{Loot: b.Loot.Params, Econ: b.Econ.Params, Forge: b.Forge.Params, Scenario: sc}, nil
}

// StoneLedger is one day's spirit stone ledger (11 §11.1).
type StoneLedger struct {
	Open, Mint, Consume, Tax, Close int64
	Closed                          bool
}

// AssetLedger is one day's ledger of one asset kind (11 §11.1).
type AssetLedger struct {
	Kind                                                    string
	Open, Drops, CraftOut, CraftIn, Salvage, Destroy, Close int64
	Closed                                                  bool
}

// EconomyDay is one day of the skeleton.
type EconomyDay struct {
	Day                  int
	Stone                StoneLedger
	Equipment, Material  AssetLedger
	Trades               int64
	MinBalance, MinStock int64
	MedianStone          int64
}

type econItem struct {
	slot, grade int8
	node        build.Node
}

type econPlayer struct {
	milli    int64
	stone    int64
	mats     map[build.MaterialID]int64
	equipped [maxSlots]econItem
	has      [maxSlots]bool
	level    [maxSlots]int
	surplus  []econItem
	carry    [4]float64 // stone, material, normal equipment, elite equipment
}

// econWorld runs the skeleton.
type econWorld struct {
	in      EconomyInput
	players []*econPlayer
	day     EconomyDay
	slotW   []uint64
	maxLv   int
	// Memoised rule results (pure functions of their keys).
	pools   map[poolKey][]uint64
	costs   map[costKey]forge.LevelCost
	yields  map[costKey]int64
	yieldKs map[poolKey]loot.Expectation
}

type poolKey struct {
	tier  loot.Tier
	node  build.Node
	kills int64
}

type costKey struct {
	node        build.Node
	slot, level int8
}

// EconomyRun plays the scenario day by day and checks every day's ledger
// equations against the stocks summed from the players.
func EconomyRun(in EconomyInput) ([]EconomyDay, error) {
	sc := in.Scenario
	w := &econWorld{in: in, slotW: slotWeights(in.Loot), maxLv: len(in.Forge.Levels), pools: map[poolKey][]uint64{},
		costs: map[costKey]forge.LevelCost{}, yields: map[costKey]int64{}, yieldKs: map[poolKey]loot.Expectation{}}
	if len(in.Loot.Slots) > maxSlots || len(in.Econ.Realms) == 0 {
		return nil, fmt.Errorf("sim: economy needs at most %d slots and at least one realm", maxSlots)
	}
	for range sc.Players {
		w.players = append(w.players, &econPlayer{mats: map[build.MaterialID]int64{}})
	}
	out := make([]EconomyDay, 0, sc.Days)
	for d := 1; d <= sc.Days; d++ {
		day, err := w.playDay(d)
		if err != nil {
			return out, err
		}
		out = append(out, day)
	}
	return out, nil
}

func (w *econWorld) playDay(d int) (EconomyDay, error) {
	stone, equip, mat := w.stocks()
	w.day = EconomyDay{Day: d, Stone: StoneLedger{Open: stone}, Equipment: AssetLedger{Kind: "equipment", Open: equip}, Material: AssetLedger{Kind: "material", Open: mat}}
	r := rng.NewGen(w.in.Seed*1_000_003+uint64(d), 0x45434f4e)
	for _, p := range w.players {
		if err := w.yield(p, r); err != nil {
			return w.day, err
		}
	}
	if err := w.market(r); err != nil {
		return w.day, err
	}
	for _, p := range w.players {
		if err := w.salvage(p); err != nil {
			return w.day, err
		}
		if err := w.enhance(p); err != nil {
			return w.day, err
		}
		p.milli += w.in.Scenario.DailyMilliHours
	}
	return w.close()
}

// stocks sums the stone, equipment and material stocks over the players.
func (w *econWorld) stocks() (int64, int64, int64) {
	var s, e, m int64
	for _, p := range w.players {
		s += p.stone
		e += int64(len(p.surplus))
		for i := range p.has {
			if p.has[i] {
				e++
			}
		}
		for _, q := range p.mats {
			m += q
		}
	}
	return s, e, m
}

func (w *econWorld) close() (EconomyDay, error) {
	d := &w.day
	d.Stone.Close, d.Equipment.Close, d.Material.Close = w.stocks()
	d.Stone.Closed = d.Stone.Close-d.Stone.Open == d.Stone.Mint-d.Stone.Consume-d.Stone.Tax
	for _, a := range []*AssetLedger{&d.Equipment, &d.Material} {
		a.Closed = a.Close-a.Open == a.Drops+a.CraftOut-a.CraftIn-a.Salvage-a.Destroy
	}
	d.MinBalance, d.MinStock = math.MaxInt64, math.MaxInt64
	balances := make([]int64, 0, len(w.players))
	for _, p := range w.players {
		d.MinBalance = min(d.MinBalance, p.stone)
		balances = append(balances, p.stone)
		for _, q := range p.mats {
			d.MinStock = min(d.MinStock, q)
		}
	}
	if d.MinStock == math.MaxInt64 {
		d.MinStock = 0
	}
	slices.Sort(balances)
	d.MedianStone = balances[len(balances)/2]
	if !d.Stone.Closed || !d.Equipment.Closed || !d.Material.Closed {
		return *d, fmt.Errorf("sim: economy day %d: ledger does not close: %+v", d.Day, *d)
	}
	if d.MinBalance < 0 || d.MinStock < 0 {
		return *d, fmt.Errorf("sim: economy day %d: negative balance %d or stock %d", d.Day, d.MinBalance, d.MinStock)
	}
	return *d, nil
}

// node is the player's node: realms follow their expected stays (00 §5),
// four nodes per realm stay, the last realm keeps its last node.
func (w *econWorld) node(p *econPlayer) build.Node {
	start := int64(0)
	rs := w.in.Econ.Realms
	for _, r := range rs {
		if stay := r.StayMilliHours; stay > 0 && p.milli < start+stay {
			span := int64(r.LastNode - r.FirstNode + 1)
			return r.FirstNode + build.Node(min((p.milli-start)*span/stay, span-1))
		}
		start += r.StayMilliHours
	}
	return rs[len(rs)-1].LastNode
}

// take turns a fractional expectation into whole units, carrying the rest.
func take(carry *float64, x float64) int64 {
	*carry += x
	n := math.Floor(*carry)
	*carry -= n
	return int64(n)
}

// yield credits a day of normal and elite kills at their exact expectation
// (loot.ExpectedYield), drawing each equipment piece's slot and grade.
func (w *econWorld) yield(p *econPlayer, r *rng.Source) error {
	sc := w.in.Scenario
	node := w.node(p)
	rp, ok := realmProfile(w.in.Loot, node)
	if !ok {
		return fmt.Errorf("sim: economy: no realm for node %d", node)
	}
	kills := []struct {
		tier  loot.Tier
		n     int64
		carry int
	}{{"NORMAL", w.in.Econ.Cycle.KillsPerHour * sc.DailyMilliHours / 1000, 2}, {"ELITE", sc.ElitePerKiloHour * sc.DailyMilliHours / 1_000_000, 3}}
	for _, k := range kills {
		if k.n <= 0 {
			continue
		}
		e, err := w.expected(k.tier, node, k.n)
		if err != nil {
			return err
		}
		stone, mat := take(&p.carry[0], e.SpiritStone), take(&p.carry[1], e.Material)
		p.stone += stone
		w.day.Stone.Mint += stone
		if rp.Material != "" {
			p.mats[rp.Material] += mat
			w.day.Material.Drops += mat
		}
		if err := w.dropItems(p, r, k.tier, node, take(&p.carry[k.carry], e.Equipment)); err != nil {
			return err
		}
	}
	return nil
}

func (w *econWorld) dropItems(p *econPlayer, r *rng.Source, tier loot.Tier, node build.Node, n int64) error {
	if n <= 0 {
		return nil
	}
	weights, err := w.gradePool(tier, node)
	if err != nil {
		return err
	}
	for range n {
		s, err := r.WeightedPick(w.slotW)
		if err != nil {
			return err
		}
		g, err := r.WeightedPick(weights)
		if err != nil {
			return err
		}
		w.day.Equipment.Drops++
		w.equip(p, econItem{slot: int8(s), grade: int8(g), node: node})
	}
	return nil
}

func realmProfile(p loot.Params, n build.Node) (loot.RealmProfile, bool) {
	for _, r := range p.Realms {
		if n >= r.NodeMin && n <= r.NodeMax {
			return r, true
		}
	}
	return loot.RealmProfile{}, false
}

// better: a later realm, or the same realm and a higher grade.
func (w *econWorld) better(a, b econItem) bool {
	ra, _ := realmProfile(w.in.Loot, a.node)
	rb, _ := realmProfile(w.in.Loot, b.node)
	if ra.Realm != rb.Realm {
		return a.node > b.node
	}
	return a.grade > b.grade
}

// equip wears an upgrade (its enhancement starts again; inheritance comes
// in P3) and keeps everything else as surplus.
func (w *econWorld) equip(p *econPlayer, it econItem) {
	if p.has[it.slot] && !w.better(it, p.equipped[it.slot]) {
		p.surplus = append(p.surplus, it)
		return
	}
	if p.has[it.slot] {
		p.surplus = append(p.surplus, p.equipped[it.slot])
	}
	p.equipped[it.slot], p.has[it.slot], p.level[it.slot] = it, true, 0
}

// market lists a share of each player's surplus; one random other player
// looks at each listing and buys it at the system minimum valuation when it
// is an upgrade he can pay for; the seller pays the trade tax (11 §7.4).
func (w *econWorld) market(r *rng.Source) error {
	n := len(w.players)
	for i, seller := range w.players {
		kept := seller.surplus[:0]
		for _, it := range seller.surplus {
			if r.Uint64N(num.BPSScale) >= uint64(w.in.Scenario.ListShareBPS) {
				kept = append(kept, it)
				continue
			}
			j := (i + 1 + r.IntN(n-1)) % n
			sold, err := w.trade(seller, w.players[j], it)
			if err != nil {
				return err
			}
			if !sold {
				kept = append(kept, it)
			}
		}
		seller.surplus = kept
	}
	return nil
}

func (w *econWorld) trade(seller, buyer *econPlayer, it econItem) (bool, error) {
	if buyer.has[it.slot] && !w.better(it, buyer.equipped[it.slot]) {
		return false, nil
	}
	rp, _ := realmProfile(w.in.Loot, it.node)
	v, err := econ.SystemMinValuation(w.in.Econ, econ.Asset{Type: econ.AssetEquipment, Grade: w.in.Loot.Grades[it.grade], Realm: rp.Realm, Qty: 1})
	if err != nil || v.Value <= 0 || buyer.stone < v.Value {
		return false, err
	}
	tax, err := econ.TradeTax(w.in.Econ, v.Value, econ.OutcomeFilled)
	if err != nil {
		return false, err
	}
	buyer.stone -= v.Value
	seller.stone += v.Value - tax
	w.day.Stone.Tax += tax
	w.day.Trades++
	w.equip(buyer, it)
	return true, nil
}

// salvage breaks every surplus piece into its realm's material
// (forge.SalvageYield).
func (w *econWorld) salvage(p *econPlayer) error {
	for _, it := range p.surplus {
		rp, _ := realmProfile(w.in.Loot, it.node)
		y, err := w.salvageYield(it)
		if err != nil {
			return err
		}
		w.day.Equipment.Salvage++
		if rp.Material != "" {
			p.mats[rp.Material] += y
			w.day.Material.CraftOut += y
		}
	}
	p.surplus = p.surplus[:0]
	return nil
}

// enhance raises the lowest worn piece one level at a time while the
// materials last and the stone spent stays within the enhancement share of
// the wallet (00 §10, enhance_stone_share).
func (w *econWorld) enhance(p *econPlayer) error {
	budget, err := w.in.Econ.Cycle.EnhanceStoneShare.Apply(p.stone, num.Floor)
	if err != nil {
		return err
	}
	for range len(w.in.Loot.Slots) * w.maxLv {
		s := w.lowest(p)
		if s < 0 {
			return nil
		}
		it := p.equipped[s]
		rp, _ := realmProfile(w.in.Loot, it.node)
		cost, err := w.enhanceCost(it.node, s, p.level[s]+1)
		if err != nil {
			return err
		}
		if rp.Material == "" || p.mats[rp.Material] < cost.Materials || cost.Stone > budget {
			return nil
		}
		p.mats[rp.Material] -= cost.Materials
		p.stone -= cost.Stone
		budget -= cost.Stone
		p.level[s]++
		w.day.Material.CraftIn += cost.Materials
		w.day.Stone.Consume += cost.Stone
	}
	return nil
}

func (w *econWorld) lowest(p *econPlayer) int {
	best := -1
	for s := range w.in.Loot.Slots {
		if p.has[s] && p.level[s] < w.maxLv && (best < 0 || p.level[s] < p.level[best]) {
			best = s
		}
	}
	return best
}

func (w *econWorld) expected(t loot.Tier, n build.Node, kills int64) (loot.Expectation, error) {
	k := poolKey{t, n, kills}
	if e, ok := w.yieldKs[k]; ok {
		return e, nil
	}
	e, err := loot.ExpectedYield(w.in.Loot, t, n, kills)
	w.yieldKs[k] = e
	return e, err
}

func (w *econWorld) gradePool(t loot.Tier, n build.Node) ([]uint64, error) {
	k := poolKey{tier: t, node: n}
	if g, ok := w.pools[k]; ok {
		return g, nil
	}
	d, err := loot.GradePool(w.in.Loot, loot.DeathEvent{Tier: t, Node: n, Eligible: 1})
	w.pools[k] = d.Weights
	return d.Weights, err
}

func (w *econWorld) enhanceCost(n build.Node, slot, level int) (forge.LevelCost, error) {
	k := costKey{n, int8(slot), int8(level)}
	if c, ok := w.costs[k]; ok {
		return c, nil
	}
	c, err := forge.EnhanceCost(w.in.Forge, n, w.in.Loot.Slots[slot].Slot, level)
	w.costs[k] = c
	return c, err
}

func (w *econWorld) salvageYield(it econItem) (int64, error) {
	k := costKey{it.node, it.slot, -1 - it.grade}
	if y, ok := w.yields[k]; ok {
		return y, nil
	}
	y, err := forge.SalvageYield(w.in.Forge, it.node, w.in.Loot.Slots[it.slot].Slot, w.in.Loot.Grades[it.grade])
	w.yields[k] = y
	return y, err
}
