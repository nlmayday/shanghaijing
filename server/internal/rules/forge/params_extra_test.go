package forge

import "testing"

// loadExtra handles forge.txt keys of later tasks.
func loadExtra(t *testing.T, p *Params, r []string) {
	t.Helper()
	t.Fatalf("forge.txt: unknown key %s", r[0])
}
