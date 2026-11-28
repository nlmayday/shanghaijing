package forge

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// loadExtra handles forge.txt keys of later tasks.
func loadExtra(t *testing.T, p *Params, r []string) {
	t.Helper()
	switch r[0] {
	case "inherit_retention":
		for _, f := range r[1:] {
			p.Inherit.Retention = append(p.Inherit.Retention, num.BPS(atoi(t, f)))
		}
	case "inherit_op_base":
		p.Inherit.OpBase = atoi(t, r[1])
	case "inherit_op_ref_attack":
		p.Inherit.OpRefAttack = atoi(t, r[1])
	case "inherit_op_gold":
		p.Inherit.OpGold = atoi(t, r[1])
	case "inherit_op_min":
		p.Inherit.OpMin = atoi(t, r[1])
	default:
		loadCraft(t, p, r)
	}
}

// loadCraft handles forge.txt keys of P0-B09.
func loadCraft(t *testing.T, _ *Params, r []string) {
	t.Helper()
	t.Fatalf("forge.txt: unknown key %s", r[0])
}
