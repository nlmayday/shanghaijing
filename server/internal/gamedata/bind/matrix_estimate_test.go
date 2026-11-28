package bind

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
)

// 04 §3.1: the table cells with complete estimator inputs (only G1 mid 金刚
// mirror, ISS-102) are COMBAT-MATRIX-V1 estimate.* parameters; the
// estimator on them gives the table's 50.2 s.
func TestMatrixEstimatesBindFromFormalConfig(t *testing.T) {
	rp, err := MatrixRuler(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(rp.Estimates) != 1 {
		t.Fatalf("estimate cells %+v, want exactly the 金刚 mirror", rp.Estimates)
	}
	c := rp.Estimates[0]
	if c.Attacker != "zyw_jin" || c.Defender != "zyw_jin" || c.Band != "G1" || c.End != "MID" || len(c.Input.Shields) != 3 {
		t.Fatalf("cell %+v", c)
	}
	p, _, err := Matrix(formalSnapshot(t), attr.Params{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := matrix.EstimateDuel(p, c.Input)
	if err != nil {
		t.Fatal(err)
	}
	if got.Seconds < 50.15 || got.Seconds > 50.25 {
		t.Fatalf("static estimate %.3f s, want 50.2", got.Seconds)
	}
}
