package main

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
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

// assetViews is the asset view reader with the settings kinds added.
func assetViews(pool *pgxpool.Pool, d prefs.Deps) *prefs.Views {
	return prefs.NewViews(assetview.New(pool), pool, d)
}
