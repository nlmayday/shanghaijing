package api

import (
	"errors"
	"slices"
	"testing"
)

type markSkill struct {
	BaseSkill
	name string
}

type markEffect struct {
	BaseEffect
	name string
}

func TestRegistryLookup(t *testing.T) {
	r := NewRegistry()
	if err := r.RegisterSkill("qm_poxian", markSkill{name: "a"}); err != nil {
		t.Fatalf("RegisterSkill: %v", err)
	}
	if err := r.RegisterSkill("qm_duanyue", markSkill{name: "b"}); err != nil {
		t.Fatalf("RegisterSkill: %v", err)
	}
	if err := r.RegisterEffect("qm_sha_node1", markEffect{name: "c"}); err != nil {
		t.Fatalf("RegisterEffect: %v", err)
	}
	b, ok := r.Skill("qm_duanyue")
	if !ok || b.(markSkill).name != "b" {
		t.Fatalf("Skill(qm_duanyue) = %v, %v", b, ok)
	}
	h, ok := r.Effect("qm_sha_node1")
	if !ok || h.(markEffect).name != "c" {
		t.Fatalf("Effect(qm_sha_node1) = %v, %v", h, ok)
	}
	if got := r.SkillKeys(); !slices.Equal(got, []BehaviorID{"qm_duanyue", "qm_poxian"}) {
		t.Fatalf("SkillKeys = %v", got)
	}
	if got := r.EffectKeys(); !slices.Equal(got, []HandlerID{"qm_sha_node1"}) {
		t.Fatalf("EffectKeys = %v", got)
	}
}

// An empty key is the generic behaviour: it never resolves to a module.
func TestRegistryEmptyKeyIsGeneric(t *testing.T) {
	r := NewRegistry()
	if _, ok := r.Skill(""); ok {
		t.Fatal(`Skill("") resolved`)
	}
	if _, ok := r.Effect(""); ok {
		t.Fatal(`Effect("") resolved`)
	}
	if _, ok := r.Skill("unknown"); ok {
		t.Fatal("unknown key resolved")
	}
}

func TestRegistryRejectsBadRegistrations(t *testing.T) {
	r := NewRegistry()
	if err := r.RegisterSkill("k", BaseSkill{}); err != nil {
		t.Fatalf("first registration: %v", err)
	}
	if err := r.RegisterEffect("k", BaseEffect{}); err != nil {
		t.Fatalf("skill and effect keys are separate namespaces: %v", err)
	}
	cases := map[string]error{
		"duplicate skill":  r.RegisterSkill("k", BaseSkill{}),
		"duplicate effect": r.RegisterEffect("k", BaseEffect{}),
		"empty skill key":  r.RegisterSkill("", BaseSkill{}),
		"empty effect key": r.RegisterEffect("", BaseEffect{}),
		"nil skill":        r.RegisterSkill("n", nil),
		"nil effect":       r.RegisterEffect("n", nil),
	}
	for name, err := range cases {
		if err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	if b, _ := r.Skill("k"); b != (BaseSkill{}) {
		t.Fatal("a rejected duplicate replaced the first registration")
	}
}

func TestRejection(t *testing.T) {
	err := Reject(RejectConditionUnmet, "target has no 破绽")
	r, ok := RejectionOf(err)
	if !ok || r.Reason != RejectConditionUnmet {
		t.Fatalf("RejectionOf = %v, %v", r, ok)
	}
	if _, ok := RejectionOf(errors.New("other")); ok {
		t.Fatal("plain error read as rejection")
	}
}
