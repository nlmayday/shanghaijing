package main

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	prefs "github.com/nlmayday/shanghaijing/server/internal/domain/settings"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
)

// Account settings and the hotbar layout (P2-B16): SETTINGS_WRITE and
// HOTBAR_WRITE, and the SETTINGS and HOTBAR kinds of the asset view.
// (The package is imported as prefs: settings is the process environment
// here.)

// registerPrefs binds ux/settings and ux/hotbar and registers both
// handlers; the deps are kept for the view.
func registerPrefs(reg *tx.Registry, p *prepared) (prefs.Deps, error) {
	rules, err := prefs.BindRules(p.snap)
	if err != nil {
		return prefs.Deps{}, err
	}
	d := prefs.Deps{Rules: rules}
	return d, prefs.Register(reg, d)
}

// assetViews is the asset view reader with the settings kinds and the
// reward stash (PENDING_CLAIMS, P2-B14) added.
func assetViews(pool *pgxpool.Pool, d prefs.Deps, rewards reward.Rules) *reward.Views {
	return reward.NewViews(prefs.NewViews(assetview.New(pool), pool, d), pool, func() reward.Rules { return rewards })
}
