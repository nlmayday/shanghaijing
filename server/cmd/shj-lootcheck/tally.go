package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// stratumKey is one death class of the report: a monster at a node on a
// map (its tier, region and pools follow from the configuration).
type stratumKey struct {
	Monster string
	Node    int
	MapID   string
}

func (k stratumKey) String() string { return fmt.Sprintf("%s@%d/%s", k.Monster, k.Node, k.MapID) }

func compareKeys(a, b stratumKey) int {
	return cmp.Or(cmp.Compare(a.Monster, b.Monster), cmp.Compare(a.Node, b.Node), cmp.Compare(a.MapID, b.MapID))
}

// recipKey is a death's recipient odds: the top contributor's weight and
// the sum of the qualified weights (each max(contribution, 1), ISS-339).
type recipKey struct{ Top, Sum int64 }

// stratumTally holds integer counts only, so merged worker tallies do not
// depend on scheduling.
type stratumTally struct {
	Deaths, Empty, EmptyBad int64
	// RollCounts: kind → draws in one death → deaths.
	RollCounts map[string]map[int]int64
	Rolls      map[string]int64
	Hits       map[string]int64
	Equip      int64
	Grade      map[string]int64
	Slot       map[string]int64
	Apt        map[string]int64
	Stone      intMoments
	Cult       map[int64]int64
	// Recip: recipient odds → [instances, instances to the top contributor].
	Recip                     map[recipKey]*[2]int64
	RecipChecked, Ineligible  int64
	PoolChecked, PoolMismatch int64
}

func newStratumTally() *stratumTally {
	return &stratumTally{RollCounts: map[string]map[int]int64{}, Rolls: map[string]int64{}, Hits: map[string]int64{},
		Grade: map[string]int64{}, Slot: map[string]int64{}, Apt: map[string]int64{}, Cult: map[int64]int64{},
		Recip: map[recipKey]*[2]int64{}}
}

// intMoments is the count, sum and sum of squares of integer samples.
type intMoments struct{ N, Sum, SumSq int64 }

func (m *intMoments) add(x int64) {
	m.N++
	m.Sum += x
	m.SumSq += x * x
}

func (m *intMoments) merge(o intMoments) {
	m.N += o.N
	m.Sum += o.Sum
	m.SumSq += o.SumSq
}

// Tally counts settled deaths by stratum. With dedupe it also remembers
// every death event ID and reports one seen more than once.
type Tally struct {
	strata map[stratumKey]*stratumTally
	seen   map[string]int
	// Excluded counts deaths left out, by reason (the joined source
	// classes of a non-natural settlement, or another reason).
	Excluded map[string]int64
}

// NewTally returns an empty tally; dedupe turns on the duplicate check.
func NewTally(dedupe bool) *Tally {
	t := &Tally{strata: map[stratumKey]*stratumTally{}, Excluded: map[string]int64{}}
	if dedupe {
		t.seen = map[string]int{}
	}
	return t
}

// Exclude counts a death left out before tallying (e.g. another config).
func (t *Tally) Exclude(reason string) { t.Excluded[reason]++ }

// Duplicates lists the death events seen more than once with their count.
func (t *Tally) Duplicates() []string {
	var out []string
	for ev, n := range t.seen {
		if n > 1 {
			out = append(out, fmt.Sprintf("死亡事件 %s 出现 %d 份结算", ev, n))
		}
	}
	slices.Sort(out)
	return out
}

// Add counts one death. A settlement whose sources are not exactly
// NATURAL is excluded and counted by its classes.
func (t *Tally) Add(d Death) {
	if t.seen != nil {
		t.seen[d.Event]++
		if t.seen[d.Event] > 1 {
			return
		}
	}
	if cls := classKey(d.Classes); cls != classNatural {
		t.Excluded[cls]++
		return
	}
	k := stratumKey{Monster: d.Monster, Node: d.Node, MapID: d.MapID}
	s := t.strata[k]
	if s == nil {
		s = newStratumTally()
		t.strata[k] = s
	}
	s.add(d)
}

func classKey(classes []string) string {
	if len(classes) == 0 {
		return "无来源分类"
	}
	c := slices.Clone(classes)
	slices.Sort(c)
	return strings.Join(slices.Compact(c), "+")
}

func (s *stratumTally) add(d Death) {
	if len(d.Eligible) == 0 { // nobody qualified: only the death is recorded (CONTRACT.md §4 step 2)
		s.Empty++
		if len(d.Rolls) > 0 || d.Stone != 0 || d.Cultivation != 0 {
			s.EmptyBad++
		}
		return
	}
	s.Deaths++
	per := map[string]int{}
	for _, r := range d.Rolls {
		per[r.Kind]++
		s.addRoll(d, r)
	}
	for _, k := range drawKinds {
		if s.RollCounts[k] == nil {
			s.RollCounts[k] = map[int]int64{}
		}
		s.RollCounts[k][per[k]]++
	}
	for _, c := range d.Receivers {
		s.checkRecipient(d, c)
	}
	s.Stone.add(d.Stone)
	s.Cult[d.Cultivation]++
	if d.PoolChecked {
		s.PoolChecked++
		if d.PoolMismatch {
			s.PoolMismatch++
		}
	}
}

func (s *stratumTally) addRoll(d Death, r Roll) {
	if r.Kind != KindStone {
		s.Rolls[r.Kind]++
		if r.Hit {
			s.Hits[r.Kind]++
		}
	}
	if e := r.Equipment; e != nil {
		s.Equip++
		s.Grade[e.Grade]++
		s.Slot[e.Slot]++
		s.Apt[e.Aptitude]++
	}
	if r.Recipient == 0 {
		return
	}
	s.checkRecipient(d, r.Recipient)
	if k, ok := recipOdds(d); ok && (r.Kind == KindEquipment || r.Kind == KindMaterial) {
		c := s.Recip[k]
		if c == nil {
			c = &[2]int64{}
			s.Recip[k] = c
		}
		c[0]++
		if r.Recipient == topContributor(d) {
			c[1]++
		}
	}
}

func (s *stratumTally) checkRecipient(d Death, c int64) {
	s.RecipChecked++
	if !slices.Contains(d.Eligible, c) {
		s.Ineligible++
	}
}

// recipOdds is a shared-pool death's recipient odds; false when there is
// no choice (one qualified player or no contribution weights).
func recipOdds(d Death) (recipKey, bool) {
	if len(d.Eligible) < 2 || d.Weights == nil {
		return recipKey{}, false
	}
	var k recipKey
	for _, c := range d.Eligible {
		w := max(d.Weights[c], 1)
		k.Sum += w
		k.Top = max(k.Top, w)
	}
	return k, true
}

// topContributor is the first qualified character with the largest weight.
func topContributor(d Death) int64 {
	var best, bw int64
	for _, c := range d.Eligible {
		if w := max(d.Weights[c], 1); w > bw {
			best, bw = c, w
		}
	}
	return best
}

// Merge adds o's counts (workers of the offline mode).
func (t *Tally) Merge(o *Tally) {
	for k, n := range o.Excluded {
		t.Excluded[k] += n
	}
	for k, os := range o.strata {
		s := t.strata[k]
		if s == nil {
			s = newStratumTally()
			t.strata[k] = s
		}
		s.merge(os)
	}
}

func (s *stratumTally) merge(o *stratumTally) {
	s.Deaths += o.Deaths
	s.Empty += o.Empty
	s.EmptyBad += o.EmptyBad
	for k, m := range o.RollCounts {
		if s.RollCounts[k] == nil {
			s.RollCounts[k] = map[int]int64{}
		}
		addCounts(s.RollCounts[k], m)
	}
	addCounts(s.Rolls, o.Rolls)
	addCounts(s.Hits, o.Hits)
	s.Equip += o.Equip
	addCounts(s.Grade, o.Grade)
	addCounts(s.Slot, o.Slot)
	addCounts(s.Apt, o.Apt)
	s.Stone.merge(o.Stone)
	addCounts(s.Cult, o.Cult)
	for k, c := range o.Recip {
		if s.Recip[k] == nil {
			s.Recip[k] = &[2]int64{}
		}
		s.Recip[k][0] += c[0]
		s.Recip[k][1] += c[1]
	}
	s.RecipChecked += o.RecipChecked
	s.Ineligible += o.Ineligible
	s.PoolChecked += o.PoolChecked
	s.PoolMismatch += o.PoolMismatch
}

func addCounts[K comparable](dst, src map[K]int64) {
	for k, n := range src {
		dst[k] += n
	}
}

// keys returns the strata in report order.
func (t *Tally) keys() []stratumKey {
	ks := slices.Collect(maps.Keys(t.strata))
	slices.SortFunc(ks, compareKeys)
	return ks
}
