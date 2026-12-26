package sim

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat/matrix"
)

// P1-D21 基准: one band target of the base scenario (2000 characters), the
// unit of shj-sim graduation's run time; refJudge is the reference path.
func benchBandTarget(b *testing.B, band build.Band, ref bool) {
	in, err := NewGraduationInput(formalBundle(b), formalSnapshot(b))
	if err != nil {
		b.Fatal(err)
	}
	in.Seed, in.Characters, in.refJudge = 1, 2000, ref
	tg, err := in.bandTarget(band)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := runBandTarget(in, BaseGradScenario(), tg); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGraduationG2(b *testing.B)          { benchBandTarget(b, build.BandG2, false) }
func BenchmarkGraduationG2Reference(b *testing.B) { benchBandTarget(b, build.BandG2, true) }
func BenchmarkGraduationG3(b *testing.B)          { benchBandTarget(b, build.BandG3, false) }
func BenchmarkGraduationG3Reference(b *testing.B) { benchBandTarget(b, build.BandG3, true) }

// BenchmarkDuelSeed is one seed of one shj-sim duel cell: the first ordered
// pair with A on either side, each with its two one-way runs (six fights),
// the unit of shj-sim duel's run time.
func BenchmarkDuelSeed(b *testing.B) {
	s := formalSnapshot(b)
	e, err := NewCombatEnv(s, bind.Bind(s))
	if err != nil {
		b.Fatal(err)
	}
	pairs := matrix.DuelPairs(e.Matrix)
	if len(pairs) == 0 {
		b.Fatal("no duel pairs")
	}
	o := CombatOptions{Seed: 1, Seeds: 2, Workers: 1}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := DuelOneV(e, pairs[0], DuelVariant{}, o, true); err != nil {
			b.Fatal(err)
		}
	}
}
