package sim

import (
	"bytes"
	"testing"
)

// P1-D21 等价性: the optimised band judgement path (mask pruning, graduation
// judging only the stop mask) and the reference path (every equipment mask
// judged after every improvement) give byte-identical reports at the same
// configuration and seed. equivChars is 20 000 without -race.
func TestGraduationReportEquivalent(t *testing.T) {
	skipLongInShort(t)
	in := gradInput(t, equivChars)
	in.Seed = 1
	ref := in
	ref.refJudge = true
	assertSameReport(t, "graduation", func(x GraduationInput) (Report, error) { return Graduation(x) }, in, ref)
}

// The condition analysis judges every mask; pruning keeps it identical.
func TestGraduationCondsEquivalent(t *testing.T) {
	skipLongInShort(t)
	in := gradInput(t, equivCondChars)
	ref := in
	ref.refJudge = true
	run := func(x GraduationInput) (Report, error) { return GraduationConds(CondInput{Grad: x}) }
	assertSameReport(t, "graduation-conds", run, in, ref)
}

func assertSameReport(t *testing.T, name string, run func(GraduationInput) (Report, error), in, ref GraduationInput) {
	t.Helper()
	a, err := run(in)
	if err != nil {
		t.Fatal(err)
	}
	b, err := run(ref)
	if err != nil {
		t.Fatal(err)
	}
	if a.Markdown() != b.Markdown() {
		t.Fatalf("%s: optimised and reference Markdown reports differ", name)
	}
	ja, err := a.JSON()
	if err != nil {
		t.Fatal(err)
	}
	jb, err := b.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ja, jb) {
		t.Fatalf("%s: optimised and reference JSON reports differ", name)
	}
}
