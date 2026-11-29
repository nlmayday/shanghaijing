package sim

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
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
