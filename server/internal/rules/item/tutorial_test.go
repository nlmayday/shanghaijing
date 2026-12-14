package item

import (
	"errors"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/contract"
)

func tutorialRequest(ev uint64) TutorialRequest {
	return TutorialRequest{GenEventID: ev, Template: "eq-lq-wpn-qm", Node: 1, Grade: "ling", Aptitude: 10000, AffixTier: 1,
		AffixCount: 1, Qualified: []build.AffixID{"aff_hp", "aff_atk", "aff_crit", "aff_crit_dmg"}, Entitlement: "bundle_starter_qr_e"}
}

// QR-E tutorial gear (25 §3): the template's realm at the given node's first
// item level, the given quality and aptitude, +0, one T1 affix drawn
// (RNG_GEN) from the qualified families the slot's pool allows, bound,
// with the progression entitlement, no set and no unique.
func TestGenerateTutorial(t *testing.T) {
	p := loadParams(t)
	seen := map[build.AffixID]bool{}
	for ev := uint64(1); ev <= 60; ev++ {
		res, err := GenerateTutorial(p, tutorialRequest(ev), contract.PlatformStreams{})
		if err != nil {
			t.Fatal(err)
		}
		in := res.Instance
		if in.TemplateID != "eq-lq-wpn-qm" || in.Slot != "weapon" || in.Node != 1 || in.ItemLevel != 1 || in.Grade != "ling" ||
			in.Aptitude != 10000 || in.EnhanceLevel != 0 || in.SetID != "" || in.UniqueID != "" || !in.Binding ||
			in.ProgressionEntitlement != "bundle_starter_qr_e" || in.BaseShare <= 0 {
			t.Fatalf("event %d: instance %+v", ev, in)
		}
		if len(in.Affixes) != 1 || in.Affixes[0].Tier != 1 {
			t.Fatalf("event %d: affixes %+v, want one T1", ev, in.Affixes)
		}
		id := in.Affixes[0].AffixID
		if id == "aff_hp" || !slices.Contains(p.Roll.Pools["weapon"], id) {
			t.Fatalf("event %d: affix %s is not a qualified weapon family", ev, id)
		}
		want, _ := AffixValue(p, id, 1, 1)
		if in.Affixes[0].Value != want {
			t.Fatalf("event %d: %s value %d, want %d", ev, id, in.Affixes[0].Value, want)
		}
		seen[id] = true
		again, _ := GenerateTutorial(p, tutorialRequest(ev), contract.PlatformStreams{})
		if again.Instance.Affixes[0] != in.Affixes[0] {
			t.Fatalf("event %d not deterministic", ev)
		}
	}
	if len(seen) < 2 {
		t.Fatalf("affix never varies across events: %v", seen)
	}
}

// A request the configuration cannot honour is refused: no qualified family
// in the slot pool, a node outside the template's realm, an unknown grade.
func TestGenerateTutorialRefused(t *testing.T) {
	p := loadParams(t)
	bad := []func(*TutorialRequest){
		func(r *TutorialRequest) { r.Qualified = []build.AffixID{"aff_hp"} },
		func(r *TutorialRequest) { r.Node = 20 },
		func(r *TutorialRequest) { r.Grade = "nope" },
		func(r *TutorialRequest) { r.AffixTier = 0 },
		func(r *TutorialRequest) { r.Entitlement = "" },
	}
	for i, f := range bad {
		r := tutorialRequest(1)
		f(&r)
		if _, err := GenerateTutorial(p, r, contract.PlatformStreams{}); !errors.Is(err, ErrBadInput) && !errors.Is(err, ErrUnknown) {
			t.Errorf("case %d: %v, want a refusal", i, err)
		}
	}
}
