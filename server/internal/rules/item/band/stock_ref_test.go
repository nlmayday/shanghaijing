package band

import (
	"math/bits"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
)

// P1-D21 等价性: the stock solver before the speed-up, kept verbatim as the
// reference. The optimised Feasible and Assign must answer every random
// stock and requirement exactly as it does (same verdict, same pieces).

func (s *Stock) refSolve(req Requirement, c Conds, track bool) ([]int32, bool) {
	nd := need{a: -1, b: -1}
	if c&ReqApt != 0 {
		nd.lv = req.Level
	}
	if c&ReqGrade != 0 {
		nd.g = req.Grades
	}
	if c&ReqAffix != 0 {
		nd.q = req.Qualified
	}
	if !s.refPrecheck(nd) {
		return nil, false
	}
	if c&ReqSet == 0 || len(req.Combos) == 0 {
		return s.refDP(nd, track)
	}
	nd.t = req.MinReal
	for _, combo := range req.Combos {
		if refs, ok := s.refSolveCombo(nd, combo, track); ok {
			return refs, true
		}
	}
	return nil, false
}

func (s *Stock) refSolveCombo(nd need, combo SetCombo, track bool) ([]int32, bool) {
	for a := range s.sets {
		var ok bool
		if nd.a, nd.na, nd.topA, ok = s.refSetRole(nd, a, combo[0]); !ok {
			continue
		}
		if len(combo) == 1 {
			nd.b, nd.nb, nd.topB = -1, 0, 0
			if refs, ok := s.refDP(nd, track); ok {
				return refs, true
			}
			continue
		}
		for b := range s.sets {
			if b == a {
				continue
			}
			if nd.b, nd.nb, nd.topB, ok = s.refSetRole(nd, b, combo[1]); ok {
				if refs, ok := s.refDP(nd, track); ok {
					return refs, true
				}
			}
		}
	}
	return nil, false
}

func (s *Stock) refSetRole(nd need, i, want int) (int, int, int, bool) {
	sh := s.lay.Sets[i]
	n, top, ok := sh.pieces(want)
	if !ok || n <= 0 || bits.OnesCount16(sh.Members) < n {
		return -1, 0, 0, false
	}
	tp := btoi(top)
	return i, n, tp, s.refSetCount(nd, i, tp) >= n
}

func (s *Stock) refSetCount(nd need, i, top int) int {
	n := 0
	for si := range s.lay.Slots {
		lv := int(nd.lv[si])
		for g := range 2 {
			if s.set[s.roleIdx(si, lv, i, g, top)].q >= 0 || s.eq[s.roleIdx(si, lv, i, g, top)].q >= 0 {
				n++
				break
			}
		}
	}
	return n
}

func (s *Stock) refFreeQ(si, lv, g int) entry {
	e := s.free[s.freeIdx(si, lv, g)]
	if g == 0 && lv == 0 && e.q < 0 && s.lay.Filler {
		return entry{q: 0, ref: -1}
	}
	return e
}

func (s *Stock) refPrecheck(nd need) bool {
	grades, affix := 0, 0
	for si := range s.lay.Slots {
		lv := int(nd.lv[si])
		if lv >= s.levels {
			return false
		}
		q0, q1 := s.refFreeQ(si, lv, 0), s.refFreeQ(si, lv, 1)
		if q0.q < 0 && q1.q < 0 {
			return false
		}
		if q1.q >= 0 {
			grades++
		}
		affix += int(max(q0.q, q1.q))
	}
	return grades >= nd.g && affix >= nd.q
}

func (s *Stock) refDP(nd need, track bool) ([]int32, bool) {
	size := (nd.na + 1) * (nd.nb + 1) * (nd.g + 1) * (nd.t + 1)
	if size > maxStates {
		return nil, false
	}
	var cur, nxt [maxStates]int16
	var trail [][maxStates]step
	if track {
		trail = make([][maxStates]step, s.lay.Slots)
	}
	for i := range size {
		cur[i] = -1
	}
	cur[0] = 0
	for si := range s.lay.Slots {
		for i := range size {
			nxt[i] = -1
		}
		var tr *[maxStates]step
		if track {
			tr = &trail[si]
		}
		for i := range size {
			if cur[i] >= 0 {
				s.refDPStep(nd, si, i, cur[i], &nxt, tr)
			}
		}
		cur = nxt
	}
	if cur[size-1] < int16(nd.q) {
		return nil, false
	}
	if !track {
		return nil, true
	}
	refs, st := make([]int32, s.lay.Slots), int16(size-1)
	for si := s.lay.Slots - 1; si >= 0; si-- {
		refs[si], st = trail[si][st].ref, trail[si][st].from
	}
	return refs, true
}

func (s *Stock) refDPStep(nd need, si, i int, v int16, nxt *[maxStates]int16, tr *[maxStates]step) {
	db, dg, dt := nd.nb+1, nd.g+1, nd.t+1
	lv := int(nd.lv[si])
	ca, cb, cg, ct := i/(db*dg*dt), i/(dg*dt)%db, i/dt%dg, i%dt
	add := func(na, nb, g, t int, e entry) {
		if e.q < 0 {
			return
		}
		j := ((min(na, nd.na)*db+min(nb, nd.nb))*dg+min(cg+g, nd.g))*dt + min(t, nd.t)
		if w := v + int16(e.q); w > nxt[j] {
			nxt[j] = w
			if tr != nil {
				tr[j] = step{from: int16(i), ref: e.ref}
			}
		}
	}
	for g := range 2 {
		add(ca, cb, g, ct, s.refFreeQ(si, lv, g))
		if nd.a >= 0 {
			add(ca+1, cb, g, ct+1, s.set[s.roleIdx(si, lv, nd.a, g, nd.topA)])
			add(ca+1, cb, g, ct, s.eq[s.roleIdx(si, lv, nd.a, g, nd.topA)])
		}
		if nd.b >= 0 {
			add(ca, cb+1, g, ct+1, s.set[s.roleIdx(si, lv, nd.b, g, nd.topB)])
			add(ca, cb+1, g, ct, s.eq[s.roleIdx(si, lv, nd.b, g, nd.topB)])
		}
	}
}

// randomLayout is eight slots, two aptitude levels and five sets with
// random members, thresholds and top-realm rules.
func randomLayout(r *rng.Source) Layout {
	lay := Layout{Slots: 8, Levels: 2, Filler: r.IntN(4) > 0}
	for range 5 {
		sh := SetShape{Members: uint16(r.Uint64N(256)) | 0b1111, TopLast: r.IntN(3) == 0}
		if r.IntN(2) == 0 {
			sh.Thresholds = []int{2, 4, 6}
		}
		lay.Sets = append(lay.Sets, sh)
	}
	return lay
}

func randomItem(r *rng.Source, ref int32) Item {
	it := Item{Slot: r.IntN(8), Level: r.IntN(3), Set: r.IntN(7) - 2, Grade: r.IntN(2) == 0, Qualified: r.IntN(4), Ref: ref}
	it.Equiv = uint16(r.Uint64N(32))
	it.Equiv &^= uint16(r.Uint64N(32))
	it.Top = uint16(r.Uint64N(32))
	if it.Set < 0 {
		it.Set = -1
	}
	return it
}

var refCombos = [][]SetCombo{nil, {{4}}, {{6}, {4, 2}}, {{2}}, {{4, 2}}}

func randomRequirement(r *rng.Source) Requirement {
	req := Requirement{Combos: refCombos[r.IntN(len(refCombos))], MinReal: r.IntN(5), Grades: r.IntN(7), Qualified: r.IntN(14)}
	for i := range 8 {
		req.Level[i] = int8(r.IntN(3))
	}
	return req
}

// P1-D21: a reset stock (reused by the next graduation character) answers
// like a new one, and Assign reusing its trail answers like the first call.
func TestStockResetLikeNew(t *testing.T) {
	r := rng.NewGen(21, 3)
	for range 100 {
		lay := randomLayout(r)
		used, err := NewStock(lay)
		if err != nil {
			t.Fatal(err)
		}
		for k := range 30 {
			used.Add(randomItem(r, int32(100+k)))
		}
		req := randomRequirement(r)
		used.Assign(req, ReqEquipment)
		used.Reset()
		fresh, _ := NewStock(lay)
		for k := range 12 {
			it := randomItem(r, int32(k))
			if a, b := used.Add(it), fresh.Add(it); a != b {
				t.Fatalf("Add %+v: reset stock %v, new stock %v", it, a, b)
			}
		}
		for c := Conds(0); c <= ReqEquipment; c++ {
			got, gok := used.Assign(req, c)
			want, wok := fresh.Assign(req, c)
			if gok != wok || !slices.Equal(got, want) {
				t.Fatalf("req %+v conds %b: reset stock %v %v, new stock %v %v", req, c, got, gok, want, wok)
			}
		}
	}
}

func TestStockMatchesReference(t *testing.T) {
	r := rng.NewGen(21, 1)
	checks, holds := 0, 0
	for range 400 {
		s, err := NewStock(randomLayout(r))
		if err != nil {
			t.Fatal(err)
		}
		for k := range 24 {
			s.Add(randomItem(r, int32(k)))
			req := randomRequirement(r)
			if req.Validate(s.lay) != nil {
				continue
			}
			for c := Conds(0); c <= ReqEquipment; c++ {
				checks++
				want, wok := s.refSolve(req, c, true)
				got, gok := s.Assign(req, c)
				if f := s.Feasible(req, c); f != wok || gok != wok || !slices.Equal(got, want) {
					t.Fatalf("req %+v conds %b: Feasible %v, Assign %v %v; reference %v %v", req, c, f, got, gok, want, wok)
				}
				if wok {
					holds++
				}
			}
		}
	}
	t.Logf("%d of %d checks hold", holds, checks)
	if holds == 0 || holds == checks {
		t.Fatalf("%d of %d checks hold: the random cases do not cover both verdicts", holds, checks)
	}
}
