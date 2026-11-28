package num

import "fmt"

// BPS is a basis-point value (_bps, 06_data/04 §4): 100 = 1%, 10000 = 100%.
type BPS int64

// BPSScale is the basis-point denominator.
const BPSScale = 10000

// Apply returns v × b / 10000 rounded by mode.
func (b BPS) Apply(v int64, mode Rounding) (int64, error) {
	r, err := MulDiv(v, int64(b), BPSScale, mode)
	if err != nil {
		return 0, fmt.Errorf("BPS(%d).Apply(%d): %w", b, v, err)
	}
	return r, nil
}

// IsProbability reports whether b lies in the probability range 0–10000.
func (b BPS) IsProbability() bool { return b >= 0 && b <= BPSScale }

// Float64 returns b as a fraction for float intermediates. Rounding: one
// IEEE-754 binary64 division, round to nearest even (deterministic).
func (b BPS) Float64() float64 { return float64(b) / BPSScale }

// RatioFP is a fixed-point multiplier (_ratio_fp, 06_data/04 §4) with scale
// RatioScale: 10000 = 1.0.
type RatioFP int64

// RatioScale is the fixed-point scale; RatioOne is the multiplier 1.0.
const (
	RatioScale         = 10000
	RatioOne   RatioFP = RatioScale
)

// Apply returns v × r rounded by mode.
func (r RatioFP) Apply(v int64, mode Rounding) (int64, error) {
	out, err := MulDiv(v, int64(r), RatioScale, mode)
	if err != nil {
		return 0, fmt.Errorf("RatioFP(%d).Apply(%d): %w", r, v, err)
	}
	return out, nil
}

// Mul returns the multiplier r × o rounded by mode at the fixed-point scale.
func (r RatioFP) Mul(o RatioFP, mode Rounding) (RatioFP, error) {
	out, err := MulDiv(int64(r), int64(o), RatioScale, mode)
	if err != nil {
		return 0, fmt.Errorf("RatioFP(%d).Mul(%d): %w", r, o, err)
	}
	return RatioFP(out), nil
}

// Float64 returns r as a float multiplier. Rounding: one IEEE-754 binary64
// division, round to nearest even (deterministic).
func (r RatioFP) Float64() float64 { return float64(r) / RatioScale }

// RealmRadicand represents the major-realm economy multiplier
// r_i = sqrt(A_realm_first/60) of 02_requirements/11 §4 by its radicand, so
// r is exact: radicand 1, 2, 4, 8, 16 gives r = 1, √2, 2, √8, 4.
type RealmRadicand int64

// The five major realms, in order.
const (
	RealmQiRefining           RealmRadicand = 1  // 炼气
	RealmFoundation           RealmRadicand = 2  // 筑基
	RealmCoreFormation        RealmRadicand = 4  // 金丹
	RealmNascentSoul          RealmRadicand = 8  // 元婴
	RealmSpiritTransformation RealmRadicand = 16 // 化神
)

// NewRealmRadicand validates a radicand read from configuration.
func NewRealmRadicand(v int64) (RealmRadicand, error) {
	r := RealmRadicand(v)
	if !r.Valid() {
		return 0, fmt.Errorf("realm radicand %d: %w", v, ErrDomain)
	}
	return r, nil
}

// Valid reports whether r is one of 1, 2, 4, 8, 16.
func (r RealmRadicand) Valid() bool {
	return r > 0 && r <= RealmSpiritTransformation && r&(r-1) == 0
}

// Scale returns v × sqrt(r) rounded by mode, exactly, for example a shop
// price ceil(base × r) (02_requirements/24 §2).
func (r RealmRadicand) Scale(v int64, mode Rounding) (int64, error) {
	if !r.Valid() {
		return 0, fmt.Errorf("realm radicand %d: %w", r, ErrDomain)
	}
	return MulSqrt(v, int64(r), mode)
}

// Millis is a millisecond duration (_ms, _ttl; 06_data/04 §4).
type Millis int64

// MillisPerSecond converts seconds to milliseconds.
const MillisPerSecond = 1000

// MillisFromSeconds converts a non-negative second count, checking overflow.
func MillisFromSeconds(s int64) (Millis, error) {
	if s < 0 {
		return 0, fmt.Errorf("MillisFromSeconds(%d): %w", s, ErrDomain)
	}
	v, ok := MulChecked(s, MillisPerSecond)
	if !ok {
		return 0, fmt.Errorf("MillisFromSeconds(%d): %w", s, ErrOverflow)
	}
	return Millis(v), nil
}

// Seconds returns m in whole seconds rounded by mode.
func (m Millis) Seconds(mode Rounding) (int64, error) {
	return Div(int64(m), MillisPerSecond, mode)
}

// Valid reports whether m is non-negative, as 06_data/04 §4 requires of _ms.
func (m Millis) Valid() bool { return m >= 0 }

// Millimetres is a world distance in millimetres; configuration _m values
// are metre fixed-point numbers converted to this unit.
type Millimetres int64

// Millimetre scale and the 0.5 m minimum grid of 06_data/04 §4.
const (
	MillimetresPerMetre = 1000
	HalfMetre           = MillimetresPerMetre >> 1
)

// MillimetresFromMetres converts whole metres, checking overflow.
func MillimetresFromMetres(m int64) (Millimetres, error) {
	v, ok := MulChecked(m, MillimetresPerMetre)
	if !ok {
		return 0, fmt.Errorf("MillimetresFromMetres(%d): %w", m, ErrOverflow)
	}
	return Millimetres(v), nil
}

// OnHalfMetreGrid reports whether d is a multiple of 0.5 m.
func (d Millimetres) OnHalfMetreGrid() bool {
	q, err := DivFloor(int64(d), HalfMetre)
	return err == nil && q*HalfMetre == int64(d)
}

// Metres returns d in whole metres rounded by mode.
func (d Millimetres) Metres(mode Rounding) (int64, error) {
	return Div(int64(d), MillimetresPerMetre, mode)
}
