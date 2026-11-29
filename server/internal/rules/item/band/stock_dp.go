package band

import "math/bits"

// need is one feasibility question: the floors, grade slots, qualified
// affixes and real set pieces asked for, and the sets A and B (−1 none)
// with their piece counts and top-realm restriction.
type need struct {
	lv         [MaxSlots]int8
	a, b       int
	na, nb     int
	topA, topB int
	g, q, t    int
}

// solve searches with the feasibility DP alone and, when a choice is
// wanted, reruns the winning DP once with its trail (P1-D21: the trail of
// every failed combination was allocated and thrown away).
func (s *Stock) solve(req Requirement, c Conds, track bool) ([]int32, bool) {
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
	if !s.precheck(nd) {
		return nil, false
	}
	if c&ReqSet == 0 || len(req.Combos) == 0 {
		return s.dp(nd, track)
	}
	nd.t = req.MinReal
	for _, combo := range req.Combos {
		if s.solveCombo(&nd, combo) {
			if !track {
				return nil, true
			}
			return s.dp(nd, true)
		}
	}
	return nil, false
}

// solveCombo tries every set A for the combination's first want and every
// other set B for its second; on success nd is the need that holds.
func (s *Stock) solveCombo(nd *need, combo SetCombo) bool {
	for a := range s.sets {
		var ok bool
		if nd.a, nd.na, nd.topA, ok = s.setRole(*nd, a, combo[0]); !ok {
			continue
		}
		if len(combo) == 1 {
			nd.b, nd.nb, nd.topB = -1, 0, 0
			if _, ok := s.dp(*nd, false); ok {
				return true
			}
			continue
		}
		for b := range s.sets {
			if b == a {
				continue
			}
			if nd.b, nd.nb, nd.topB, ok = s.setRole(*nd, b, combo[1]); ok {
				if _, ok := s.dp(*nd, false); ok {
					return true
				}
			}
		}
	}
	return false
}

// setRole is set i asked for want pieces: its piece count, top-realm
// restriction and whether enough slots hold a candidate.
func (s *Stock) setRole(nd need, i, want int) (int, int, int, bool) {
	sh := s.lay.Sets[i]
	n, top, ok := sh.pieces(want)
	if !ok || n <= 0 || bits.OnesCount16(sh.Members) < n {
		return -1, 0, 0, false
	}
	tp := btoi(top)
	return i, n, tp, s.setCount(nd, i, tp) >= n
}

// setCount counts the slots that can hold a piece of set i or an
// equivalent piece standing in for one.
func (s *Stock) setCount(nd need, i, top int) int {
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

// freeQ is the best free choice of a slot for grade flag g; a slot without
// a floor can hold transition gear when the layout allows it.
func (s *Stock) freeQ(si, lv, g int) entry {
	e := s.free[s.freeIdx(si, lv, g)]
	if g == 0 && lv == 0 && e.q < 0 && s.lay.Filler {
		return entry{q: 0, ref: -1}
	}
	return e
}

func (s *Stock) precheck(nd need) bool {
	grades, affix := 0, 0
	for si := range s.lay.Slots {
		lv := int(nd.lv[si])
		if lv >= s.levels {
			return false
		}
		q0, q1 := s.freeQ(si, lv, 0), s.freeQ(si, lv, 1)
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

// step is one slot's choice reaching a state: the state it came from and
// the piece it used.
type step struct {
	from int16
	ref  int32
}

// dp assigns one piece per slot (set A, set B or free), maximising
// qualified affixes over (pieces of A, pieces of B, grade slots, real set
// pieces), each capped at its need; an equivalent piece counts toward its
// set but not as a real piece (DEC-2026-095).
func (s *Stock) dp(nd need, track bool) ([]int32, bool) {
	size := (nd.na + 1) * (nd.nb + 1) * (nd.g + 1) * (nd.t + 1)
	if size > maxStates {
		return nil, false
	}
	var cur, nxt [maxStates]int16
	var trail [][maxStates]step
	if track {
		// Every state the backtrack reads was written in this run.
		if s.trail == nil {
			s.trail = make([][maxStates]step, s.lay.Slots)
		}
		trail = s.trail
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
				s.dpStep(nd, si, i, cur[i], &nxt, tr)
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

// dpStep extends state i (value v) by every choice for slot si.
func (s *Stock) dpStep(nd need, si, i int, v int16, nxt *[maxStates]int16, tr *[maxStates]step) {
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
		add(ca, cb, g, ct, s.freeQ(si, lv, g))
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
