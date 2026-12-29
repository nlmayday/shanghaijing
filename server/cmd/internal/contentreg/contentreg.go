// Package contentreg assembles the content registry (P1-S06, P1-A17): each
// content package exports Register(*api.Registry) error and is listed here
// as it lands. shj-gameserver runs the world on it; shj-cfg check verifies
// the configuration's behaviour and handler keys against it.
package contentreg

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/content/skill/baicao"
	"github.com/nlmayday/shanghaijing/server/internal/content/skill/qingming"
	"github.com/nlmayday/shanghaijing/server/internal/content/skill/wanling"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
)

// packages are the content packages' Register functions.
var packages = []func(*api.Registry) error{
	qingming.Register, // P1-F02 剑修
	wanling.Register,  // P2-F04 御兽
	baicao.Register,   // P2-F03 丹修
}

// New returns a registry holding every content module.
func New() (*api.Registry, error) {
	reg := api.NewRegistry()
	for _, register := range packages {
		if err := register(reg); err != nil {
			return nil, fmt.Errorf("content registry: %w", err)
		}
	}
	return reg, nil
}
