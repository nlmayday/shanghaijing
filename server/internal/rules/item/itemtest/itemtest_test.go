package itemtest

import "testing"

// The loaded parameters pass item's own validation, so other packages'
// tests start from the same data item's tests use.
func TestLoadValidates(t *testing.T) {
	p := Load(t, "../..")
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(p.Templates) != 55 || len(p.Sets) != 7 || len(p.Effects) == 0 {
		t.Errorf("templates %d sets %d effects %d", len(p.Templates), len(p.Sets), len(p.Effects))
	}
}
