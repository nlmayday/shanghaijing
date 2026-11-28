package combat

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/platform/rng"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

type jsonScene struct {
	Scene          string `json:"scene"`
	DamageFP       int64  `json:"damage_fp"`
	HealFP         int64  `json:"heal_fp"`
	LifestealFP    int64  `json:"lifesteal_fp"`
	SelfEffectFP   int64  `json:"self_effect_fp"`
	RecoveryCapBPS int64  `json:"recovery_cap_bps"`
	AlwaysSelf     bool   `json:"always_self_scale"`
}

type jsonParams struct {
	FormulaVersion string      `json:"formula_version"`
	ConfigHash     string      `json:"config_hash"`
	CritCapBPS     int64       `json:"crit_cap_bps"`
	Scenes         []jsonScene `json:"scenes"`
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

func testParams(t testing.TB) Params {
	t.Helper()
	var j jsonParams
	loadJSON(t, "testdata/params.json", &j)
	p := Params{
		FormulaVersion: j.FormulaVersion,
		ConfigHash:     j.ConfigHash,
		StepOrder:      StepOrder(),
		CritCap:        num.BPS(j.CritCapBPS),
	}
	for _, s := range j.Scenes {
		p.Scenes = append(p.Scenes, SceneModifier{
			Scene: SceneType(s.Scene), Damage: num.RatioFP(s.DamageFP), Heal: num.RatioFP(s.HealFP),
			Lifesteal: num.RatioFP(s.LifestealFP), SelfEffect: num.RatioFP(s.SelfEffectFP),
			RecoveryCap: num.BPS(s.RecoveryCapBPS), AlwaysSelfScale: s.AlwaysSelf,
		})
	}
	extendParams(t, &p)
	if err := p.Validate(); err != nil {
		t.Fatalf("params invalid: %v", err)
	}
	return p
}

// snap builds a snapshot from stat values.
func snap(version uint64, vals map[attr.StatID]int64) attr.Snapshot {
	s := attr.Snapshot{PanelVersion: version, Layer: attr.LayerCombat}
	for k, v := range vals {
		i, ok := k.Index()
		if !ok {
			panic("unknown stat " + string(k))
		}
		s.Values[i] = v
	}
	return s
}

// avgAttack is a snapshot with ATK_MIN = ATK_MAX = a.
func avgAttack(a int64, extra map[attr.StatID]int64) map[attr.StatID]int64 {
	m := map[attr.StatID]int64{attr.StatAtkMin: a, attr.StatAtkMax: a, attr.StatCritMult: 15000}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

// fakeStream: "low" makes every chance with a positive numerator succeed and
// draws U = 0; "high" makes every chance below certainty fail.
type fakeStream struct {
	high  bool
	tag   string
	draws uint64
}

func (s *fakeStream) Uint64() uint64 { s.draws++; return 0 }
func (s *fakeStream) Uint64N(n uint64) uint64 {
	s.draws++
	if s.high {
		return n - 1
	}
	return 0
}
func (s *fakeStream) IntN(n int) int { return int(s.Uint64N(uint64(n))) }
func (s *fakeStream) Float64() float64 {
	s.draws++
	if s.high {
		return 1 - 0x1p-53
	}
	return 0
}
func (s *fakeStream) Chance(num, den uint64) bool { return s.Uint64N(den) < num }
func (s *fakeStream) WeightedPick(w []uint64) (int, error) {
	s.draws++
	return 0, nil
}
func (s *fakeStream) Audit() rng.Audit {
	return rng.Audit{Purpose: rng.Combat, Tag: s.tag, Draws: s.draws}
}

type fakeStreams struct {
	high bool
	used []*fakeStream
}

func (f *fakeStreams) Combat(_, _ uint64, tag string) rng.Stream {
	s := &fakeStream{high: f.high, tag: tag}
	f.used = append(f.used, s)
	return s
}
func (f *fakeStreams) Loot(_, _ uint64) rng.Stream { return &fakeStream{high: f.high} }
func (f *fakeStreams) Gen(_, _ uint64) rng.Stream  { return &fakeStream{high: f.high} }

func anchorsK(k int64) attr.NodeAnchors {
	return attr.NodeAnchors{Node: 5, K: k, Attack: 120, HP: 2400, Defense: 60}
}

func msOf(v int64) num.Millis { return num.Millis(v) }
func bps(v int64) num.BPS     { return num.BPS(v) }
