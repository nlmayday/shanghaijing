package forgetest

import "testing"

// The loaded parameters pass forge's own validation.
func TestLoadValidates(t *testing.T) {
	p := Load(t, "../..")
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(p.Nodes) != 20 || len(p.Realms) != 5 || len(p.Craft.Recipes) == 0 {
		t.Errorf("nodes %d realms %d recipes %d", len(p.Nodes), len(p.Realms), len(p.Craft.Recipes))
	}
}
