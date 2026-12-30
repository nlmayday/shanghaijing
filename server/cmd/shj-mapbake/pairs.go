package main

import "github.com/nlmayday/shanghaijing/server/internal/gamedata/mapbake"

// gatePairIssues runs the cross-map exit pairing check (P2-D05;
// 03_content/10§2.1, §7 item 9) over the portals that leave a map in maps.
// Portals leaving other maps are skipped: a maps directory may hold only
// some maps (test fixtures); a portal into a missing map is still reported.
func gatePairIssues(maps map[string]*mapbake.Map, portals []mapbake.Portal) []mapbake.Issue {
	var own []mapbake.Portal
	for _, p := range portals {
		if _, ok := maps[p.MapID]; ok {
			own = append(own, p)
		}
	}
	return mapbake.CheckGatePairs(maps, own)
}
