package bind

import (
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
)

// The attr package binds from the formal configuration and its cap table
// agrees with the formula library's own expectation file (P0-D11 测试先行
// 第 1、2 条, attr).
func TestAttrBindsFromFormalConfig(t *testing.T) {
	snap := formalSnapshot(t)
	b := Bind(snap)
	if err := b.Err(Attr); err != nil {
		t.Fatalf("attr: %v", err)
	}
	p := b.Attr.Params
	if p.FormulaVersion == "" || p.CapVersion == "" {
		t.Fatalf("identity %q %q", p.FormulaVersion, p.CapVersion)
	}
	var want struct {
		Params struct {
			Caps []struct {
				Stat        string `json:"stat"`
				Basis       string `json:"basis"`
				Permanent   int64  `json:"permanent"`
				Combat      int64  `json:"combat"`
				Min         int64  `json:"min"`
				NoPermanent bool   `json:"no_permanent"`
				Condition   string `json:"condition"`
			} `json:"caps"`
		} `json:"params"`
	}
	readJSON(t, filepath.Join("..", "..", "rules", "attr", "testdata", "caps.json"), &want)
	bases := map[string]attr.CapBasis{"absolute": attr.CapAbsolute, "attack": attr.CapAttackAnchor, "hp": attr.CapHPAnchor, "defense": attr.CapDefenseAnchor}
	for _, w := range want.Params.Caps {
		var got *attr.StatCap
		for i := range p.Caps {
			if string(p.Caps[i].Stat) == w.Stat && string(p.Caps[i].Condition) == w.Condition {
				got = &p.Caps[i]
			}
		}
		if got == nil {
			t.Errorf("cap %s %q missing", w.Stat, w.Condition)
			continue
		}
		if got.Basis != bases[w.Basis] || got.Permanent != w.Permanent || got.Combat != w.Combat || got.Min != w.Min || got.NoPermanentSource != w.NoPermanent {
			t.Errorf("cap %s %q = %+v, want %+v", w.Stat, w.Condition, *got, w)
		}
	}
	if p.AttackSpread != 1000 {
		t.Errorf("attack spread %d", p.AttackSpread)
	}
	if len(p.AuthorisedMultipliers) != 0 {
		t.Errorf("authorised multipliers %v: no effect declares independent_multiplier", p.AuthorisedMultipliers)
	}
}
