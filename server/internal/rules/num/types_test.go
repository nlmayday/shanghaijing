package num

import (
	"errors"
	"math"
	"testing"
)

// 06_data/04 §4: _bps is basis points (100 = 1%), probability 0–10000.
func TestBPSApply(t *testing.T) {
	cases := []struct {
		v    int64
		b    BPS
		mode Rounding
		want int64
	}{
		{10000, 100, Floor, 100}, // exact: 1% of 10000
		{199, 100, Floor, 1},     // 1.99
		{199, 100, Ceil, 2},
		{150, 100, HalfUp, 2}, // 1.5
		{150, 100, HalfEven, 2},
		{250, 100, HalfEven, 2}, // 2.5 tie to even
		{250, 100, HalfUp, 3},
		{100, 100, Floor, 1}, // exact
		{101, 100, Ceil, 2},  // one unit over
		{99, 100, Ceil, 1},   // one unit under
		{99, 100, Floor, 0},
		{-199, 100, Floor, -2}, // negative operand
		{-199, 100, Ceil, -1},
		{-150, 100, HalfUp, -2},
	}
	for _, c := range cases {
		got, err := c.b.Apply(c.v, c.mode)
		if err != nil || got != c.want {
			t.Errorf("BPS(%d).Apply(%d, %v) = %d, %v; want %d", c.b, c.v, c.mode, got, err, c.want)
		}
	}
	if !BPS(0).IsProbability() || !BPS(BPSScale).IsProbability() {
		t.Error("0 and 10000 bps are valid probabilities")
	}
	if BPS(-1).IsProbability() || BPS(BPSScale+1).IsProbability() {
		t.Error("-1 and 10001 bps are not probabilities")
	}
	if BPS(2500).Float64() != 0.25 {
		t.Errorf("BPS(2500).Float64() = %v; want 0.25", BPS(2500).Float64())
	}
	if _, err := BPS(10000).Apply(math.MaxInt64, Floor); err != nil {
		t.Errorf("100%% of MaxInt64 must not overflow, got %v", err)
	}
	if _, err := BPS(20000).Apply(math.MaxInt64, Floor); !errors.Is(err, ErrOverflow) {
		t.Errorf("200%% of MaxInt64 err = %v; want ErrOverflow", err)
	}
}

// 06_data/04 §4: _ratio_fp fixed-point multiplier, 10000 = 1.0.
func TestRatioFP(t *testing.T) {
	if RatioOne != RatioFP(RatioScale) || RatioScale != 10000 {
		t.Fatalf("RatioOne = %d, RatioScale = %d", RatioOne, RatioScale)
	}
	cases := []struct {
		r    RatioFP
		v    int64
		mode Rounding
		want int64
	}{
		{15000, 170, Floor, 255}, // 05 §5: 170 × 1.5
		{9000, 255, Floor, 229},  // 229.5
		{9000, 255, Ceil, 230},
		{9000, 255, HalfUp, 230},
		{9000, 255, HalfEven, 230}, // 229.5 tie to even = 230
		{9000, 265, HalfEven, 238}, // 238.5 tie to even = 238
		{10000, -7, Floor, -7},
		{6250, -170, Floor, -107}, // -106.25
		{6250, -170, Ceil, -106},
	}
	for _, c := range cases {
		got, err := c.r.Apply(c.v, c.mode)
		if err != nil || got != c.want {
			t.Errorf("RatioFP(%d).Apply(%d, %v) = %d, %v; want %d", c.r, c.v, c.mode, got, err, c.want)
		}
	}
	prod, err := RatioFP(15000).Mul(9000, Floor) // 1.5 × 0.9 = 1.35
	if err != nil || prod != 13500 {
		t.Errorf("1.5 × 0.9 = %d, %v; want 13500", prod, err)
	}
	prod, err = RatioFP(3333).Mul(3333, HalfUp) // 0.11108889 -> 1110.8889 -> 1111
	if err != nil || prod != 1111 {
		t.Errorf("0.3333² = %d, %v; want 1111", prod, err)
	}
	if RatioFP(6250).Float64() != 0.625 {
		t.Errorf("RatioFP(6250).Float64() = %v", RatioFP(6250).Float64())
	}
	if _, err := RatioFP(math.MaxInt64).Mul(math.MaxInt64, Floor); !errors.Is(err, ErrOverflow) {
		t.Errorf("huge ratio product err = %v; want ErrOverflow", err)
	}
}

// 02_requirements/11 §4: r_i = sqrt(A_realm_first/60) ∈ {1, √2, 2, √8, 4}.
func TestRealmRadicand(t *testing.T) {
	realms := []RealmRadicand{RealmQiRefining, RealmFoundation, RealmCoreFormation,
		RealmNascentSoul, RealmSpiritTransformation}
	wantRadicand := []int64{1, 2, 4, 8, 16}
	// 22 §1: bound-material synthesis fee ceil(10 × r_target) = 10/15/20/29/40.
	wantFee := []int64{10, 15, 20, 29, 40}
	for i, r := range realms {
		if int64(r) != wantRadicand[i] || !r.Valid() {
			t.Errorf("realm %d radicand = %d valid=%v; want %d", i, r, r.Valid(), wantRadicand[i])
		}
		fee, err := r.Scale(10, Ceil)
		if err != nil || fee != wantFee[i] {
			t.Errorf("ceil(10 × sqrt(%d)) = %d, %v; want %d", r, fee, err, wantFee[i])
		}
		got, err := NewRealmRadicand(wantRadicand[i])
		if err != nil || got != r {
			t.Errorf("NewRealmRadicand(%d) = %d, %v", wantRadicand[i], got, err)
		}
	}
	for _, bad := range []int64{0, 3, 5, 32, -4} {
		if _, err := NewRealmRadicand(bad); !errors.Is(err, ErrDomain) {
			t.Errorf("NewRealmRadicand(%d) err = %v; want ErrDomain", bad, err)
		}
		if RealmRadicand(bad).Valid() {
			t.Errorf("RealmRadicand(%d) must be invalid", bad)
		}
	}
	if _, err := RealmRadicand(3).Scale(10, Ceil); !errors.Is(err, ErrDomain) {
		t.Errorf("Scale on invalid radicand err = %v; want ErrDomain", err)
	}
	// 22 §2.1.1: node-20 Spirit Transformation silver 13764 × 4 = 55056.
	if got, err := RealmSpiritTransformation.Scale(13764, Ceil); err != nil || got != 55056 {
		t.Errorf("13764 × r(16) = %d, %v; want 55056", got, err)
	}
}

// 06_data/04 §4: _ms millisecond integers, non-negative.
func TestMillis(t *testing.T) {
	m, err := MillisFromSeconds(30)
	if err != nil || m != 30000 {
		t.Errorf("MillisFromSeconds(30) = %d, %v", m, err)
	}
	if _, err := MillisFromSeconds(math.MaxInt64 / 100); !errors.Is(err, ErrOverflow) {
		t.Errorf("MillisFromSeconds overflow err = %v", err)
	}
	if _, err := MillisFromSeconds(-1); !errors.Is(err, ErrDomain) {
		t.Errorf("MillisFromSeconds(-1) err = %v; want ErrDomain", err)
	}
	s, err := Millis(1500).Seconds(Floor)
	if err != nil || s != 1 {
		t.Errorf("1500ms floor seconds = %d, %v", s, err)
	}
	s, err = Millis(1500).Seconds(Ceil)
	if err != nil || s != 2 {
		t.Errorf("1500ms ceil seconds = %d, %v", s, err)
	}
	if !Millis(0).Valid() || Millis(-1).Valid() {
		t.Error("Millis validity: 0 valid, -1 invalid")
	}
}

// 06_data/04 §4: _m world metres; 0.5 m grid unless geometry is continuous.
func TestMillimetres(t *testing.T) {
	d, err := MillimetresFromMetres(12)
	if err != nil || d != 12000 {
		t.Errorf("MillimetresFromMetres(12) = %d, %v", d, err)
	}
	if _, err := MillimetresFromMetres(math.MaxInt64 / 10); !errors.Is(err, ErrOverflow) {
		t.Errorf("MillimetresFromMetres overflow err = %v", err)
	}
	for _, ok := range []Millimetres{0, 500, 1000, 1500, -500} {
		if !ok.OnHalfMetreGrid() {
			t.Errorf("%d mm should be on the 0.5 m grid", ok)
		}
	}
	for _, bad := range []Millimetres{1, 499, 501, 1250, -1} {
		if bad.OnHalfMetreGrid() {
			t.Errorf("%d mm should not be on the 0.5 m grid", bad)
		}
	}
	m, err := Millimetres(1250).Metres(HalfUp)
	if err != nil || m != 1 {
		t.Errorf("1250mm half-up metres = %d, %v", m, err)
	}
}
