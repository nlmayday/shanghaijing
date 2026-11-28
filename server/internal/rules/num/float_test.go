package num

import (
	"bufio"
	"errors"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

// testdata/float_golden.txt was generated once by a CPython script (kept
// outside the repo). CPython rounds every binary64 operation separately and
// never fuses multiply-add, so it is an independent oracle for the policy
// that each product is explicitly rounded. The same file must pass bit for
// bit on arm64 (dev machines) and amd64 (CI). Every muladd case was chosen so
// that a fused multiply-add gives a different result.

func parseBits(t *testing.T, s string) float64 {
	t.Helper()
	u, err := strconv.ParseUint(s, 16, 64)
	if err != nil {
		t.Fatalf("bad hex float %q: %v", s, err)
	}
	return math.Float64frombits(u)
}

func loadGolden(t *testing.T) [][]string {
	t.Helper()
	f, err := os.Open("testdata/float_golden.txt")
	if err != nil {
		t.Fatalf("open golden: %v", err)
	}
	defer func() { _ = f.Close() }()
	var out [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, strings.Fields(line))
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan golden: %v", err)
	}
	return out
}

func evalGolden(t *testing.T, op string, in []float64) float64 {
	t.Helper()
	switch op {
	case "mul":
		return MulF(in[0], in[1])
	case "muladd":
		return MulAddF(in[0], in[1], in[2])
	case "lerp":
		return LerpF(in[0], in[1], in[2])
	case "product":
		return ProductF(in...)
	case "damage":
		// 02_requirements/05 §4.3 chain shape: R = A×coef + flat, then factors.
		r := MulAddF(in[0], in[1], in[2])
		return ProductF(r, in[3], 1+in[4], 1+in[5], in[6], 1-in[7], in[8])
	}
	t.Fatalf("unknown golden op %q", op)
	return 0
}

func TestFloatGoldenBitIdentical(t *testing.T) {
	rows := loadGolden(t)
	seen := map[string]int{}
	for _, fs := range rows {
		op := fs[0]
		seen[op]++
		if op == "toint" {
			checkToInt(t, fs)
			continue
		}
		in := make([]float64, 0, len(fs)-2)
		for _, s := range fs[1 : len(fs)-1] {
			in = append(in, parseBits(t, s))
		}
		want := parseBits(t, fs[len(fs)-1])
		got := evalGolden(t, op, in)
		if math.Float64bits(got) != math.Float64bits(want) {
			t.Errorf("%v: got %016x want %016x", fs, math.Float64bits(got), math.Float64bits(want))
		}
		if op == "muladd" && math.Float64bits(math.FMA(in[0], in[1], in[2])) == math.Float64bits(want) {
			t.Errorf("%v: case does not discriminate fused from separate rounding", fs)
		}
	}
	for _, op := range []string{"mul", "muladd", "lerp", "product", "damage", "toint"} {
		if seen[op] == 0 {
			t.Errorf("golden has no %s cases", op)
		}
	}
}

func checkToInt(t *testing.T, fs []string) {
	t.Helper()
	x := parseBits(t, fs[1])
	modes := []Rounding{Floor, Ceil, HalfUp, HalfEven}
	for i, mode := range modes {
		want, err := strconv.ParseInt(fs[2+i], 10, 64)
		if err != nil {
			t.Fatalf("%v: %v", fs, err)
		}
		got, err := FloatToInt(x, mode)
		if err != nil || got != want {
			t.Errorf("FloatToInt(%v, %v) = %d, %v; want %d", x, mode, got, err, want)
		}
	}
}

func TestFloatToIntEntryPoints(t *testing.T) {
	// 05 §5 sample: floor(95.625) = 95, floor(143.4375) = 143.
	if v, err := FloorFloat(95.625); err != nil || v != 95 {
		t.Errorf("FloorFloat(95.625) = %d, %v", v, err)
	}
	if v, err := CeilFloat(95.625); err != nil || v != 96 {
		t.Errorf("CeilFloat(95.625) = %d, %v", v, err)
	}
	if v, err := RoundHalfUpFloat(-2.5); err != nil || v != -3 {
		t.Errorf("RoundHalfUpFloat(-2.5) = %d, %v", v, err)
	}
	bad := []float64{math.NaN(), math.Inf(1), math.Inf(-1), 9.3e18, -9.3e18, 0x1p63}
	for _, x := range bad {
		if _, err := FloatToInt(x, Floor); !errors.Is(err, ErrDomain) {
			t.Errorf("FloatToInt(%v) err = %v; want ErrDomain", x, err)
		}
	}
	if v, err := FloatToInt(-0x1p63, Floor); err != nil || v != math.MinInt64 {
		t.Errorf("FloatToInt(-2^63) = %d, %v", v, err)
	}
	if _, err := FloatToInt(1.5, Rounding(0)); !errors.Is(err, ErrUnknownRounding) {
		t.Errorf("FloatToInt bad mode err = %v", err)
	}
	if ProductF() != 1 {
		t.Error("empty product must be 1")
	}
}
