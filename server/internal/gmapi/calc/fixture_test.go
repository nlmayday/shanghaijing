package calc

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// The calc tests run the formula library against its own expectation files:
// combat Params come from server/internal/rules/combat/testdata, so the
// numbers the workbench returns are the numbers the library tests assert.
var combatTestdata = filepath.Join("..", "..", "rules", "combat", "testdata")

const fixtureHash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func readJSON(t testing.TB, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

type jsonCombat struct {
	FormulaVersion string `json:"formula_version"`
	CritCapBPS     int64  `json:"crit_cap_bps"`
	Scenes         []struct {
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

type jsonStatus struct {
	Control struct {
		DRStepsBPS               []int64 `json:"dr_steps_bps"`
		DRResetMS                int64   `json:"dr_reset_ms"`
		MinControlMS             int64   `json:"min_control_ms"`
		InterruptibleWindupMinMS int64   `json:"interruptible_windup_min_ms"`
		PlayerCastStability      int     `json:"player_cast_stability"`
		BossCastStability        int     `json:"boss_cast_stability"`
		OnInterruptMPCostBPS     int64   `json:"on_interrupt_mp_cost_bps"`
		OnInterruptCooldownBPS   int64   `json:"on_interrupt_cooldown_bps"`
	} `json:"control"`
	Statuses []struct {
		ID               string   `json:"id"`
		Category         string   `json:"category"`
		Stack            string   `json:"stack"`
		Dispel           string   `json:"dispel"`
		End              []string `json:"end"`
		DRGroup          string   `json:"dr_group"`
		InterruptPower   int      `json:"interrupt_power"`
		SuperArmorImmune bool     `json:"super_armor_immune"`
		MaxStacks        int      `json:"max_stacks"`
		KnockbackMM      int64    `json:"knockback_distance_mm"`
		KnockbackMS      int64    `json:"knockback_window_ms"`
	} `json:"statuses"`
}

// combatFixture is combat.Params built from the combat package's testdata.
func combatFixture(t testing.TB) combat.Params {
	t.Helper()
	var j jsonCombat
	readJSON(t, filepath.Join(combatTestdata, "params.json"), &j)
	p := combat.Params{FormulaVersion: j.FormulaVersion, ConfigHash: fixtureHash, StepOrder: combat.StepOrder(), CritCap: num.BPS(j.CritCapBPS)}
	for _, s := range j.Scenes {
		p.Scenes = append(p.Scenes, combat.SceneModifier{
			Scene: combat.SceneType(s.Scene), Damage: num.RatioFP(s.DamageFP), Heal: num.RatioFP(s.HealFP),
			Lifesteal: num.RatioFP(s.LifestealFP), SelfEffect: num.RatioFP(s.SelfEffectFP),
			RecoveryCap: num.BPS(s.RecoveryCapBPS), AlwaysSelfScale: s.AlwaysSelf,
		})
	}
	h := j.Heal
	p.Heal = combat.HealParams{
		RecoveryWindow: num.Millis(h.RecoveryWindowMS), PVPSelfEffect: num.RatioFP(h.PVPSelfEffectFP),
		ShieldSingleCap: num.BPS(h.ShieldSingleCapBPS), ShieldTotalCap: num.BPS(h.ShieldTotalCapBPS),
		LifestealSecondary: num.BPS(h.LifestealSecondaryBPS), AreaFalloffWindow: num.Millis(h.AreaFalloffWindowMS),
	}
	for _, f := range h.AreaFalloff {
		p.Heal.AreaFalloff = append(p.Heal.AreaFalloff, combat.FalloffStep{FromSeq: f.FromSeq, Factor: num.BPS(f.FactorBPS)})
	}
	tr := j.Triggers
	p.Triggers = combat.TriggerParams{MaxDepth: tr.MaxDepth, DefaultICD: num.Millis(tr.DefaultICDMS), MinICD: num.Millis(tr.MinICDMS), RatePerWindow: tr.RatePerWindow, RateWindow: num.Millis(tr.RateWindowMS)}
	p.Control = controlFixture(t)
	if err := p.Validate(); err != nil {
		t.Fatalf("combat fixture invalid: %v", err)
	}
	return p
}

func controlFixture(t testing.TB) combat.ControlParams {
	var j jsonStatus
	readJSON(t, filepath.Join(combatTestdata, "status.json"), &j)
	c := j.Control
	out := combat.ControlParams{
		DRReset: num.Millis(c.DRResetMS), MinControl: num.Millis(c.MinControlMS),
		InterruptibleWindupMin: num.Millis(c.InterruptibleWindupMinMS), PlayerCastStability: c.PlayerCastStability,
		BossCastStability: c.BossCastStability, OnInterruptMPCost: num.BPS(c.OnInterruptMPCostBPS), OnInterruptCooldown: num.BPS(c.OnInterruptCooldownBPS),
	}
	for _, v := range c.DRStepsBPS {
		out.DRSteps = append(out.DRSteps, num.BPS(v))
	}
	for _, s := range j.Statuses {
		d := combat.StatusDef{
			ID: s.ID, Category: combat.StatusCategory(s.Category), Stack: combat.StackRule(s.Stack), Dispel: combat.DispelLevel(s.Dispel),
			DRGroup: s.DRGroup, InterruptPower: s.InterruptPower, SuperArmorImmune: s.SuperArmorImmune,
			MaxStacks: s.MaxStacks, KnockbackDistance: num.Millimetres(s.KnockbackMM), KnockbackWindow: num.Millis(s.KnockbackMS),
		}
		for _, e := range s.End {
			d.EndRules = append(d.EndRules, combat.EndRule(e))
		}
		out.Statuses = append(out.Statuses, d)
	}
	return out
}

// notBound marks a package the fixture does not provide.
func notBound(p bind.Package) error {
	return &bind.MissingTableError{Package: p, Table: "fixture/none", Task: "P0-D08"}
}

// fixtureBundle binds combat from testdata and leaves the rest unbound.
func fixtureBundle(t testing.TB) bind.Bundle {
	b := bind.Bundle{ConfigHash: fixtureHash}
	b.Combat.Params = combatFixture(t)
	b.Attr.Err = notBound(bind.Attr)
	b.Skill.Err = notBound(bind.Skill)
	b.Loot.Err = notBound(bind.Loot)
	b.PK.Err = notBound(bind.PK)
	b.Realm.Err = notBound(bind.Realm)
	b.Item.Err = notBound(bind.Item)
	b.Forge.Err = notBound(bind.Forge)
	b.Soul.Err = notBound(bind.Soul)
	b.Econ.Err = notBound(bind.Econ)
	return b
}

// fixtureEnvs serves one fixed Env; overlays are rejected.
type fixtureEnvs struct{ env *Env }

func (f fixtureEnvs) Base() (*Env, error) { return f.env, nil }
func (f fixtureEnvs) Overlay([]Override) (*Env, error) {
	return nil, invalid("overrides need a loaded configuration", "ctx.overrides")
}

func fixtureEnv(t testing.TB) *Env {
	return &Env{
		Identity: gamedata.Identity{ConfigVersion: "dev-" + fixtureHash[:12], ConfigHash: fixtureHash},
		LoadedAt: time.Date(2026, 11, 28, 4, 0, 0, 0, time.UTC),
		Bundle:   fixtureBundle(t),
	}
}

func newTestServer(t testing.TB) *Server {
	t.Helper()
	return New(Config{Envs: fixtureEnvs{fixtureEnv(t)}, Clock: clock.NewFake(time.Date(2026, 11, 28, 4, 0, 0, 0, time.UTC))})
}

// call posts a protojson request and decodes the response into out (or the
// ErrorReply when the status is not 200).
func doCall(t testing.TB, h http.Handler, method string, req proto.Message, out proto.Message) (int, *pb.ErrorReply) {
	t.Helper()
	body, err := protojson.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	return post(t, h, method, body, out)
}

func post(t testing.TB, h http.Handler, method string, body []byte, out proto.Message) (int, *pb.ErrorReply) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/shj.v1.CalcService/"+method, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		er := &pb.ErrorReply{}
		if err := protojson.Unmarshal(w.Body.Bytes(), er); err != nil {
			t.Fatalf("%s: status %d body %q is not an ErrorReply: %v", method, w.Code, w.Body.String(), err)
		}
		return w.Code, er
	}
	if err := protojson.Unmarshal(w.Body.Bytes(), out); err != nil {
		t.Fatalf("%s: response %q: %v", method, w.Body.String(), err)
	}
	return w.Code, nil
}

// mustOK(t)(doCall(...)) fails the test unless the call returned 200.
func mustOK(t testing.TB) func(int, *pb.ErrorReply) {
	return func(code int, er *pb.ErrorReply) {
		t.Helper()
		if code != http.StatusOK {
			t.Fatalf("status %d: %v", code, er)
		}
	}
}

func i64(v int64) *int64 { return &v }

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }
func jsonMarshal(v any) ([]byte, error)   { return json.Marshal(v) }

func unmarshalReply(b []byte, er *pb.ErrorReply) error { return protojson.Unmarshal(b, er) }
