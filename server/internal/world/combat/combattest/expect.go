package combattest

import (
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// expect checks one case expectation now.
func (r *run) expect(e caseExpect) {
	f := r.f
	f.tb.Helper()
	switch {
	case e.Status != "":
		has := f.Stacks(r.name(e.Target), api.StatusID(e.Status)) > 0
		if e.Present != nil && has != *e.Present {
			f.fatalf("status %s on %s: present %v, want %v", e.Status, e.Target, has, *e.Present)
		}
	case e.Metric != "":
		r.metric(e)
	case e.Select != nil:
		h := r.selected(e.Select)
		switch {
		case e.EqualsFormula != "":
			r.formula(e.EqualsFormula, h)
		case e.Equals != nil:
			if got := field(f, h, e.Select.Field); got != *e.Equals {
				f.fatalf("%s of damage %d: %d, want %d", e.Select.Field, e.Select.Index, got, *e.Equals)
			}
		}
	default:
		f.fatalf("empty expectation")
	}
}

// selected is the damage settlement a select names (index among the
// settlements on its target, or all).
func (r *run) selected(s *caseSelect) Hit {
	f := r.f
	f.tb.Helper()
	if s.Event != "damage" {
		f.fatalf("select event %s: only damage settlements in P1 (heal and shield arrive with P2, the others with P1-A20)", s.Event)
	}
	var tgt api.EntityID
	if s.Target != "" {
		tgt = r.name(s.Target)
	}
	n := 0
	for _, h := range f.hits {
		if tgt != 0 && h.Report.Target != tgt {
			continue
		}
		if n == s.Index {
			return h
		}
		n++
	}
	f.fatalf("no damage %d on %q (%d settled)", s.Index, s.Target, n)
	return Hit{}
}

func (r *run) formula(entry string, h Hit) {
	f := r.f
	f.tb.Helper()
	switch entry {
	case "combat.ResolveHit":
		f.AssertFormula(h)
	case "combat.ApplyDamage":
		f.AssertFormula(h)
		a := h.Report.Applied
		if a.Shielded != 0 {
			f.fatalf("combat.ApplyDamage with shields arrives with the settlement detail of P1-A20")
		}
		want, err := combat.ApplyDamage(f.env.bundle.Combat.Params, h.Report.Hit, combat.TargetState{HP: a.Target.HP + a.HPDamage})
		if err != nil {
			f.fatalf("formula: %v", err)
		}
		if want.HPDamage != a.HPDamage || want.Lethal != a.Lethal {
			f.fatalf("applied %+v, formula library %+v", a, want)
		}
	default:
		f.fatalf("equals_formula %s: heals arrive with P2", entry)
	}
}

// field is a settlement field by its case name.
func field(f *fixture, h Hit, name string) int64 {
	f.tb.Helper()
	x := h.Report
	switch name {
	case "hp_damage":
		return x.Applied.HPDamage
	case "raw":
		return x.Hit.Raw
	case "mitigated":
		return x.Hit.Mitigated
	case "final":
		return x.Hit.Final
	case "shielded":
		return x.Applied.Shielded
	case "critical":
		if x.Hit.Critical {
			return 1
		}
		return 0
	}
	f.fatalf("unknown settlement field %q", name)
	return 0
}

// metric checks a statistic of the run against its range.
func (r *run) metric(e caseExpect) {
	f := r.f
	f.tb.Helper()
	var tgt api.EntityID
	if e.Target != "" {
		tgt = r.name(e.Target)
	}
	var total int64
	var kill float64 = -1
	for _, h := range f.hits {
		if tgt != 0 && h.Report.Target != tgt {
			continue
		}
		total += h.Report.Applied.HPDamage
		if h.Report.Applied.Lethal && kill < 0 {
			kill = float64(h.At - r.start)
		}
	}
	dur := float64(f.at - r.start)
	var v float64
	switch e.Metric {
	case "dps":
		if dur <= 0 {
			f.fatalf("dps over an empty run")
		}
		v = float64(total) * 1000 / dur
	case "damage_taken":
		v = float64(total)
	case "duration_ms":
		v = dur
	case "kill_time_ms":
		v = kill
	default:
		f.fatalf("metric %s arrives with P2 (healing)", e.Metric)
	}
	if (e.Min != nil && v < *e.Min) || (e.Max != nil && v > *e.Max) {
		f.fatalf("%s on %q = %v, want in [%v, %v]", e.Metric, e.Target, v, deref(e.Min), deref(e.Max))
	}
}

func deref(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}
