package bind

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
)

var repoData = filepath.Join("..", "..", "..", "..", "data")

// formal holds the formal data/config, loaded once per test binary: loading
// it took 5-15 s under -race and machine load, and the package's tests
// loaded it 35 times. A Snapshot is read-only (its accessors hand out deep
// copies of rows and parameters), so the tests share one.
var formal struct {
	once sync.Once
	snap *gamedata.Snapshot
	err  error
}

func formalSnapshot(t *testing.T) *gamedata.Snapshot {
	t.Helper()
	formal.once.Do(func() {
		reg, err := schema.Load(filepath.Join(repoData, "schema"))
		if err != nil {
			formal.err = err
			return
		}
		l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC))}
		formal.snap, formal.err = l.Load(filepath.Join(repoData, "config"))
	})
	if formal.err != nil {
		t.Fatal(formal.err)
	}
	return formal.snap
}

// checkInterruptsChannel: ISS-274④ — the status dictionary's
// interrupts_channel (default false) marks the hard controls that break a
// channel: the hard control group and knockback (05 §7.0 interrupt sources)
// and silence (the ruling's list); root and slow (soft control) do not.
func checkInterruptsChannel(t *testing.T, statuses []combat.StatusDef) {
	t.Helper()
	want := map[string]bool{"stun": true, "knockup": true, "fear": true, "daze": true, "knockback": true, "silence": true,
		"root": false, "slow": false, "disarm": false, "anti_heal": false, "shield": false}
	seen := map[string]bool{}
	for _, s := range statuses {
		if w, ok := want[s.ID]; ok {
			seen[s.ID] = true
			if s.InterruptsChannel != w {
				t.Errorf("status %s interrupts_channel %v, want %v", s.ID, s.InterruptsChannel, w)
			}
		} else if s.InterruptsChannel {
			t.Errorf("status %s interrupts_channel set, not in the ruling's list", s.ID)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("status %s not bound", id)
		}
	}
}

// The combat package binds from the formal configuration and agrees with the
// formula library's own expectation file (P0-D11 测试先行第 1、2 条, combat).
func TestCombatBindsFromFormalConfig(t *testing.T) {
	snap := formalSnapshot(t)
	b := Bind(snap)
	if err := b.Err(Combat); err != nil {
		t.Fatalf("combat: %v", err)
	}
	p := b.Combat.Params
	if p.ConfigHash != snap.Hash() || p.FormulaVersion == "" {
		t.Fatalf("identity %q %q", p.ConfigHash, p.FormulaVersion)
	}
	var want struct {
		CritCapBPS int64 `json:"crit_cap_bps"`
		Scenes     []struct {
			Scene          string `json:"scene"`
			DamageFP       int64  `json:"damage_fp"`
			HealFP         int64  `json:"heal_fp"`
			LifestealFP    int64  `json:"lifesteal_fp"`
			SelfEffectFP   int64  `json:"self_effect_fp"`
			RecoveryCapBPS int64  `json:"recovery_cap_bps"`
			AlwaysSelf     bool   `json:"always_self_scale"`
		} `json:"scenes"`
		Heal struct {
			RecoveryWindowMS      int64 `json:"recovery_window_ms"`
			PVPSelfEffectFP       int64 `json:"pvp_self_effect_fp"`
			ShieldSingleCapBPS    int64 `json:"shield_single_cap_bps"`
			ShieldTotalCapBPS     int64 `json:"shield_total_cap_bps"`
			LifestealSecondaryBPS int64 `json:"lifesteal_secondary_bps"`
			AreaFalloffWindowMS   int64 `json:"area_falloff_window_ms"`
			AreaFalloff           []struct {
				FromSeq   int   `json:"from_seq"`
				FactorBPS int64 `json:"factor_bps"`
			} `json:"area_falloff"`
		} `json:"heal"`
		Triggers struct {
			MaxDepth      int   `json:"max_depth"`
			DefaultICDMS  int64 `json:"default_icd_ms"`
			MinICDMS      int64 `json:"min_icd_ms"`
			RatePerWindow int   `json:"rate_per_window"`
			RateWindowMS  int64 `json:"rate_window_ms"`
		} `json:"triggers"`
	}
	readJSON(t, filepath.Join("..", "..", "rules", "combat", "testdata", "params.json"), &want)
	if int64(p.CritCap) != want.CritCapBPS {
		t.Errorf("crit cap %d, want %d", p.CritCap, want.CritCapBPS)
	}
	for _, ws := range want.Scenes {
		var got *combat.SceneModifier
		for i := range p.Scenes {
			if string(p.Scenes[i].Scene) == ws.Scene {
				got = &p.Scenes[i]
			}
		}
		if got == nil {
			t.Errorf("scene %s missing", ws.Scene)
			continue
		}
		if int64(got.Damage) != ws.DamageFP || int64(got.Heal) != ws.HealFP || int64(got.Lifesteal) != ws.LifestealFP ||
			int64(got.SelfEffect) != ws.SelfEffectFP || int64(got.RecoveryCap) != ws.RecoveryCapBPS || got.AlwaysSelfScale != ws.AlwaysSelf {
			t.Errorf("scene %s = %+v, want %+v", ws.Scene, *got, ws)
		}
	}
	h := p.Heal
	if int64(h.RecoveryWindow) != want.Heal.RecoveryWindowMS || int64(h.PVPSelfEffect) != want.Heal.PVPSelfEffectFP ||
		int64(h.ShieldSingleCap) != want.Heal.ShieldSingleCapBPS || int64(h.ShieldTotalCap) != want.Heal.ShieldTotalCapBPS ||
		int64(h.LifestealSecondary) != want.Heal.LifestealSecondaryBPS || int64(h.AreaFalloffWindow) != want.Heal.AreaFalloffWindowMS ||
		len(h.AreaFalloff) != len(want.Heal.AreaFalloff) {
		t.Errorf("heal %+v, want %+v", h, want.Heal)
	}
	for i, f := range want.Heal.AreaFalloff {
		if i < len(h.AreaFalloff) && (h.AreaFalloff[i].FromSeq != f.FromSeq || int64(h.AreaFalloff[i].Factor) != f.FactorBPS) {
			t.Errorf("falloff %d = %+v, want %+v", i, h.AreaFalloff[i], f)
		}
	}
	tr := p.Triggers
	if tr.MaxDepth != want.Triggers.MaxDepth || int64(tr.DefaultICD) != want.Triggers.DefaultICDMS || int64(tr.MinICD) != want.Triggers.MinICDMS ||
		tr.RatePerWindow != want.Triggers.RatePerWindow || int64(tr.RateWindow) != want.Triggers.RateWindowMS {
		t.Errorf("triggers %+v, want %+v", tr, want.Triggers)
	}
	c := p.Control
	if len(c.DRSteps) != 4 || c.DRSteps[1] != 5000 || c.DRSteps[3] != 0 || c.DRReset != 8000 || c.MinControl != 100 || c.InterruptibleWindupMin != 600 {
		t.Errorf("control %+v", c)
	}
	var hard bool
	for _, s := range c.Statuses {
		if s.DRGroup == "HARD" && s.Stack == combat.StackDRGroup {
			hard = true
		}
		if s.Category == combat.CategoryKnockback && (s.KnockbackDistance != 1500 || s.KnockbackWindow != 2000) {
			t.Errorf("knockback %+v", s)
		}
	}
	if !hard {
		t.Error("no HARD DR status bound")
	}
	checkInterruptsChannel(t, c.Statuses)
	if v, err := CritBaseMultiplier(snap); err != nil || v != 15000 {
		t.Errorf("crit base multiplier %d, %v", v, err)
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}
