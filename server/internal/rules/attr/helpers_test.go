package attr

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// jsonSource is the testdata spelling of a Source.
type jsonSource struct {
	ID         string   `json:"id"`
	Group      string   `json:"group"`
	Stat       string   `json:"stat"`
	Kind       string   `json:"kind"`
	Layer      string   `json:"layer"`
	Conditions []string `json:"conditions"`
	Raw        int64    `json:"raw"`
}

func (j jsonSource) source(t testing.TB) Source {
	t.Helper()
	kinds := map[string]ValueKind{"fixed": KindFixed, "ratio": KindRatio, "mult": KindIndependentMultiplier}
	layers := map[string]Layer{"": LayerPermanent, "permanent": LayerPermanent, "combat": LayerCombat}
	k, ok := kinds[j.Kind]
	if !ok {
		t.Fatalf("source %s: unknown kind %q", j.ID, j.Kind)
	}
	l, ok := layers[j.Layer]
	if !ok {
		t.Fatalf("source %s: unknown layer %q", j.ID, j.Layer)
	}
	var conds []ConditionTag
	for _, c := range j.Conditions {
		conds = append(conds, ConditionTag(c))
	}
	return Source{ID: SourceID(j.ID), Group: Group(j.Group), Stat: StatID(j.Stat), Kind: k, Layer: l, Conditions: conds, Raw: j.Raw}
}

func sources(t testing.TB, js []jsonSource) []Source {
	t.Helper()
	out := make([]Source, 0, len(js))
	for _, j := range js {
		out = append(out, j.source(t))
	}
	return out
}

type jsonCap struct {
	Stat        string `json:"stat"`
	Basis       string `json:"basis"`
	Permanent   int64  `json:"permanent"`
	Combat      int64  `json:"combat"`
	NoPermanent bool   `json:"no_permanent"`
	Min         int64  `json:"min"`
	Condition   string `json:"condition"`
}

type jsonParams struct {
	FormulaVersion        string    `json:"formula_version"`
	CapVersion            string    `json:"cap_version"`
	AttackSpreadBPS       int64     `json:"attack_spread_bps"`
	AuthorisedMultipliers []string  `json:"authorised_multipliers"`
	Caps                  []jsonCap `json:"caps"`
}

func (j jsonParams) params(t testing.TB) Params {
	t.Helper()
	bases := map[string]CapBasis{"absolute": CapAbsolute, "attack": CapAttackAnchor, "hp": CapHPAnchor, "defense": CapDefenseAnchor}
	p := Params{
		FormulaVersion: j.FormulaVersion,
		CapVersion:     j.CapVersion,
		AttackSpread:   num.BPS(j.AttackSpreadBPS),
	}
	for _, g := range j.AuthorisedMultipliers {
		p.AuthorisedMultipliers = append(p.AuthorisedMultipliers, Group(g))
	}
	for _, c := range j.Caps {
		b, ok := bases[c.Basis]
		if !ok {
			t.Fatalf("cap %s: unknown basis %q", c.Stat, c.Basis)
		}
		p.Caps = append(p.Caps, StatCap{
			Stat: StatID(c.Stat), Basis: b, Permanent: c.Permanent, Combat: c.Combat,
			NoPermanentSource: c.NoPermanent, Min: c.Min, Condition: ConditionTag(c.Condition),
		})
	}
	return p
}

func loadJSON(t testing.TB, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

var errorNames = map[string]error{
	"unauthorised_multiplier": ErrUnauthorisedMultiplier,
	"no_permanent_source":     ErrNoPermanentSource,
	"invalid_source":          ErrInvalidSource,
	"unsafe":                  num.ErrUnsafeMagnitude,
}

func wantError(t *testing.T, name string, err error) {
	t.Helper()
	want, ok := errorNames[name]
	if !ok {
		t.Fatalf("unknown error name %q", name)
	}
	if !errors.Is(err, want) {
		t.Fatalf("got error %v, want %v", err, want)
	}
}

func statValue(t testing.TB, a Aggregated, s StatID) int64 {
	t.Helper()
	v, ok := a.Snapshot.Get(s)
	if !ok {
		t.Fatalf("unknown stat %s", s)
	}
	if pv := a.Panel.Stats[s].Effective; pv != v {
		t.Fatalf("%s: panel %d and snapshot %d disagree", s, pv, v)
	}
	return v
}

// fixedStream returns the same value for every draw.
type fixedStream struct {
	f     float64
	draws uint64
}

func (s *fixedStream) Uint64() uint64          { s.draws++; return 0 }
func (s *fixedStream) Uint64N(uint64) uint64   { s.draws++; return 0 }
func (s *fixedStream) IntN(int) int            { s.draws++; return 0 }
func (s *fixedStream) Float64() float64        { s.draws++; return s.f }
func (s *fixedStream) Chance(_, _ uint64) bool { s.draws++; return false }
func (s *fixedStream) Audit() rng.Audit        { return rng.Audit{Draws: s.draws} }
func (s *fixedStream) WeightedPick([]uint64) (int, error) {
	s.draws++
	return 0, nil
}
