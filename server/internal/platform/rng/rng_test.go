package rng

import (
	"math"
	"testing"
)

func draw(s Stream, n int) []uint64 {
	out := make([]uint64, n)
	for i := range out {
		out[i] = s.Uint64()
	}
	return out
}

func equal(a, b []uint64) bool {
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

func TestSameInputsSameOutputs(t *testing.T) {
	for _, p := range []Purpose{Combat, Loot, Gen} {
		a, err := Derive(p, 123456789, 7, "crit")
		if err != nil {
			t.Fatalf("Derive(%v): %v", p, err)
		}
		b, _ := Derive(p, 123456789, 7, "crit")
		x, y := draw(a, 32), draw(b, 32)
		if !equal(x, y) {
			t.Fatalf("%v: two derivations differ:\n%v\n%v", p, x, y)
		}
		if allZero(x) {
			t.Fatalf("%v: stream produced only zeros", p)
		}
	}
}

func allZero(v []uint64) bool {
	for _, x := range v {
		if x != 0 {
			return false
		}
	}
	return true
}

// TC-RNG-001 basis: consuming the combat stream must not change loot or gen.
func TestStreamsAreIndependent(t *testing.T) {
	const event = 42
	baseLoot := draw(NewLoot(event, 0), 8)
	baseGen := draw(NewGen(event, 0), 8)

	combat := NewCombat(event, 0, "atk")
	for range 10 {
		combat.Uint64()
	}
	if got := draw(NewLoot(event, 0), 8); !equal(got, baseLoot) {
		t.Fatalf("loot changed after combat draws: %v vs %v", got, baseLoot)
	}
	if got := draw(NewGen(event, 0), 8); !equal(got, baseGen) {
		t.Fatalf("gen changed after combat draws: %v vs %v", got, baseGen)
	}
	if equal(baseLoot, baseGen) {
		t.Fatal("loot and gen streams for the same event ID must differ")
	}
}

func TestInputsSeparateStreams(t *testing.T) {
	base := draw(NewCombat(1, 1, "atk"), 4)
	variants := map[string]Stream{
		"event":   NewCombat(2, 1, "atk"),
		"seq":     NewCombat(1, 2, "atk"),
		"tag":     NewCombat(1, 1, "crit"),
		"purpose": mustDerive(t, Loot, 1, 1, "atk"),
	}
	for name, s := range variants {
		if equal(draw(s, 4), base) {
			t.Fatalf("changing %s did not change the stream", name)
		}
	}
	// Length-prefixed fields: ("ab","") must not collide with ("a","b")-style shifts.
	if equal(draw(NewCombat(1, 1, ""), 4), draw(NewCombat(1, 1, "\x00"), 4)) {
		t.Fatal("empty tag collides with NUL tag")
	}
}

func mustDerive(t *testing.T, p Purpose, ev, seq uint64, tag string) *Source {
	t.Helper()
	s, err := Derive(p, ev, seq, tag)
	if err != nil {
		t.Fatalf("Derive: %v", err)
	}
	return s
}

func TestConvenienceMatchesDerive(t *testing.T) {
	pairs := []struct {
		a, b Stream
	}{
		{NewCombat(9, 3, "block"), mustDerive(t, Combat, 9, 3, "block")},
		{NewLoot(9, 3), mustDerive(t, Loot, 9, 3, "")},
		{NewGen(9, 3), mustDerive(t, Gen, 9, 3, "")},
	}
	for i, p := range pairs {
		if !equal(draw(p.a, 4), draw(p.b, 4)) {
			t.Fatalf("pair %d: convenience constructor differs from Derive", i)
		}
	}
}

func TestDeriveRejectsUnknownPurpose(t *testing.T) {
	for _, p := range []Purpose{0, 4, 255} {
		if _, err := Derive(p, 1, 1, ""); err == nil {
			t.Fatalf("Derive(%d): want error", p)
		}
	}
}

func TestPurposeString(t *testing.T) {
	want := map[Purpose]string{Combat: "RNG_COMBAT", Loot: "RNG_LOOT", Gen: "RNG_GEN", 9: "RNG_UNKNOWN(9)"}
	for p, w := range want {
		if got := p.String(); got != w {
			t.Fatalf("Purpose(%d).String()=%q, want %q", p, got, w)
		}
	}
}

func TestAuditRecordsIdentityAndDraws(t *testing.T) {
	s := NewCombat(77, 5, "crit")
	s.Uint64()
	s.IntN(10)
	s.Float64()
	got := s.Audit()
	want := Audit{Algorithm: Algorithm, Version: AlgorithmVersion, Purpose: Combat,
		EventID: 77, Seq: 5, Tag: "crit", Draws: 3}
	if got != want {
		t.Fatalf("Audit()=%+v, want %+v", got, want)
	}
	if AlgorithmVersion < 1 || Algorithm == "" {
		t.Fatal("algorithm identity constants must be set")
	}
}

func TestUint64NRangeAndCoverage(t *testing.T) {
	s := NewGen(5, 5)
	for _, n := range []uint64{1, 2, 3, 7, 10, 1000, math.MaxUint64} {
		for range 200 {
			if v := s.Uint64N(n); v >= n {
				t.Fatalf("Uint64N(%d)=%d out of range", n, v)
			}
		}
	}
	seen := make(map[uint64]bool)
	for range 500 {
		seen[s.Uint64N(6)] = true
	}
	if len(seen) != 6 {
		t.Fatalf("Uint64N(6) produced %d distinct values in 500 draws, want 6", len(seen))
	}
}

// A chi-square smoke test: uniform enough over 10 buckets.
func TestIntNRoughlyUniform(t *testing.T) {
	const buckets, n = 10, 100000
	s := NewLoot(2026, 1)
	var counts [buckets]int
	for range n {
		v := s.IntN(buckets)
		if v < 0 || v >= buckets {
			t.Fatalf("IntN out of range: %d", v)
		}
		counts[v]++
	}
	exp := float64(n) / buckets
	chi := 0.0
	for _, c := range counts {
		d := float64(c) - exp
		chi += d * d / exp
	}
	// df=9, p=0.001 critical value is about 27.9.
	if chi > 27.9 {
		t.Fatalf("chi-square %.2f too high: %v", chi, counts)
	}
}

func TestPanicsOnInvalidBounds(t *testing.T) {
	s := NewCombat(1, 1, "")
	cases := map[string]func(){
		"Uint64N(0)":   func() { s.Uint64N(0) },
		"IntN(0)":      func() { s.IntN(0) },
		"IntN(-1)":     func() { s.IntN(-1) },
		"Chance(1, 0)": func() { s.Chance(1, 0) },
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("%s did not panic", name)
				}
			}()
			f()
		})
	}
}

func TestFloat64Range(t *testing.T) {
	s := NewCombat(3, 3, "atk")
	sum := 0.0
	for range 10000 {
		f := s.Float64()
		if f < 0 || f >= 1 {
			t.Fatalf("Float64()=%v out of [0,1)", f)
		}
		sum += f
	}
	if mean := sum / 10000; mean < 0.48 || mean > 0.52 {
		t.Fatalf("Float64 mean %.4f far from 0.5", mean)
	}
}

func TestChance(t *testing.T) {
	s := NewCombat(4, 4, "crit")
	for range 100 {
		if s.Chance(0, 10000) {
			t.Fatal("Chance(0, den) returned true")
		}
		if !s.Chance(10000, 10000) {
			t.Fatal("Chance(den, den) returned false")
		}
		if !s.Chance(20000, 10000) {
			t.Fatal("Chance(num>den) returned false")
		}
	}
	hits := 0
	for range 100000 {
		if s.Chance(2500, 10000) {
			hits++
		}
	}
	if hits < 24000 || hits > 26000 {
		t.Fatalf("Chance(25%%) hit %d/100000", hits)
	}
}

func TestWeightedPick(t *testing.T) {
	s := NewLoot(8, 8)
	weights := []uint64{0, 1, 0, 3}
	var counts [4]int
	for range 40000 {
		i, err := s.WeightedPick(weights)
		if err != nil {
			t.Fatalf("WeightedPick: %v", err)
		}
		counts[i]++
	}
	if counts[0] != 0 || counts[2] != 0 {
		t.Fatalf("zero-weight entries picked: %v", counts)
	}
	if counts[1] < 9000 || counts[1] > 11000 {
		t.Fatalf("weight 1/4 picked %d/40000", counts[1])
	}
}

func TestWeightedPickErrors(t *testing.T) {
	s := NewLoot(8, 9)
	bad := map[string][]uint64{
		"empty":    nil,
		"all zero": {0, 0},
		"overflow": {math.MaxUint64, 1},
	}
	for name, w := range bad {
		if _, err := s.WeightedPick(w); err == nil {
			t.Fatalf("%s: want error", name)
		}
	}
	before := s.Audit().Draws
	_, _ = s.WeightedPick(nil)
	if s.Audit().Draws != before {
		t.Fatal("failed WeightedPick must not consume the stream")
	}
}

func TestWeightedPickSingle(t *testing.T) {
	s := NewGen(1, 1)
	i, err := s.WeightedPick([]uint64{5})
	if err != nil || i != 0 {
		t.Fatalf("WeightedPick([5])=(%d,%v), want (0,nil)", i, err)
	}
}

func TestSourceImplementsStream(t *testing.T) {
	var _ Stream = NewGen(0, 0)
}

func BenchmarkCombatDeriveAndDraw(b *testing.B) {
	b.ReportAllocs()
	for i := range b.N {
		s := NewCombat(uint64(i), 1, "atk")
		_ = s.Float64()
	}
}

func BenchmarkUint64(b *testing.B) {
	s := NewCombat(1, 1, "atk")
	for range b.N {
		_ = s.Uint64()
	}
}
