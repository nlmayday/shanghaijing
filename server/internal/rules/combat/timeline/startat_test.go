package timeline

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

func castTimes(r Result, source string) []num.Millis {
	var out []num.Millis
	for _, e := range r.Events {
		if e.Kind == EventCast && e.Source == source {
			out = append(out, e.At)
		}
	}
	return out
}

// DEC-2026-103: Combatant.StartAt shifts a combatant's first cast (the
// dummy's swing phase); its later swings keep the interval from there.
func TestStartAtShiftsFirstCast(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "zyw_xue")
	m.DummyIntervalMS = 1800
	start := 6 * p.Step
	d := woodDummy(f, m)
	d.StartAt = start
	r := run(t, p, manualScenario(m, 5000), striker(f, m, manualAttack), d)
	got := castTimes(r, "z")
	want := []num.Millis{start, start + 1800, start + 3600}
	if len(got) != len(want) {
		t.Fatalf("dummy casts at %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("dummy casts at %v, want %v", got, want)
		}
	}
	if a := castTimes(r, "a"); len(a) == 0 || a[0] != 0 {
		t.Errorf("striker without StartAt casts at %v, want from 0", a)
	}
}

// StartAt must be a non-negative multiple of the step (every event time is
// a multiple of the step).
func TestStartAtValidated(t *testing.T) {
	p, f := loadKernel(t)
	m := manual(t, "zyw_xue")
	for _, bad := range []num.Millis{-p.Step, p.Step + 1} {
		d := woodDummy(f, m)
		d.StartAt = bad
		_, err := Run(p, manualScenario(m, 1000), []Combatant{striker(f, m, manualAttack), d})
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("StartAt %d: %v, want ErrInvalid", bad, err)
		}
	}
}
