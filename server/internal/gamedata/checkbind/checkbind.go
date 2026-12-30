// Package checkbind hands gamedata/bind's bindings to the configuration
// checks (gamedata/check.Binders). It sits apart from both packages so that
// neither imports the other: bind does not know about checks, and check does
// not know how a snapshot is bound.
package checkbind

import (
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/check"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ/arb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/loot"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Binders returns the check binders backed by gamedata/bind.
func Binders() check.Binders {
	return check.Binders{Forge: forgeBinding, Item: itemBinding, Loot: lootBinding, Skill: skillBinding}
}

// wait turns a binding that lacks configuration data into a check.WaitError.
func wait(err error) error {
	if errors.Is(err, bind.ErrMissingParam) {
		return &check.WaitError{Reason: err.Error()}
	}
	return err
}

func itemBinding(s *gamedata.Snapshot) (item.Params, error) {
	b := bind.Bind(s)
	return b.Item.Params, wait(b.Item.Err)
}

func lootBinding(s *gamedata.Snapshot) (loot.Params, error) {
	b := bind.Bind(s)
	return b.Loot.Params, wait(b.Loot.Err)
}

func skillBinding(s *gamedata.Snapshot) (check.SkillBinding, error) {
	p, err := bind.SkillUnvalidated(s)
	if err != nil {
		return check.SkillBinding{}, err
	}
	return check.SkillBinding{Params: p, Exceptions: bind.SkillExceptionsOf(s)}, nil
}

// forgeBinding binds production and takes the vendor price from econ. The
// vendor parameters are not in the configuration yet; without them the
// arbitrage graph has no sell edges, so the check waits.
func forgeBinding(s *gamedata.Snapshot) (check.ForgeBinding, error) {
	b := bind.Bind(s)
	if b.Forge.Err != nil {
		return check.ForgeBinding{}, wait(b.Forge.Err)
	}
	ep, _, err := bind.EconTrade(s)
	if err != nil {
		return check.ForgeBinding{}, err
	}
	if ep.Trade.Vendor.Base <= 0 {
		return check.ForgeBinding{}, &check.WaitError{Reason: "NPC 回收价参数（24§7.1：vendor.base、vendor.min、vendor.cap）未录入"}
	}
	vendor := func(w num.BPS, q num.RatioFP, realm build.RealmID) (int64, error) {
		v, err := econ.VendorPrice(ep, w, q, realm)
		if err != nil {
			return 0, fmt.Errorf("vendor price: %w", err)
		}
		return v, nil
	}
	// P2-D06: the shop and buyback edges of CFG-CHK-007 (24§3.2, §8.2).
	shops, err := newShopEdges(s)
	if err != nil {
		return check.ForgeBinding{}, err
	}
	extra := []arb.EdgeSource{shops, buybackEdges{price: econ.BuybackPrice}}
	return check.ForgeBinding{Params: b.Forge.Params, Vendor: vendor, Extra: extra}, nil
}
