package main

import "testing"

// The hunt-and-loot script finds its camp services in the configuration
// (P2-D11): on w01 the warehouse and buyback NPC and the cheapest shop.
func TestLootDataW01(t *testing.T) {
	e, snap := w01Env(t)
	d, err := bindLootData(snap.TableRows, e.nv.m)
	if err != nil {
		t.Fatal(err)
	}
	if d.camp.npc != "npc_qh_06" || d.shop.npc != "npc_qh_03" || d.shopID != "svc_qh_03_shop" {
		t.Fatalf("camp %+v shop %+v %q", d.camp, d.shop, d.shopID)
	}
	if d.lowQuality != "fan" || d.stoneWallet == "" {
		t.Fatalf("quality %q wallet %q", d.lowQuality, d.stoneWallet)
	}
	if d.camp.reachMm <= 0 || d.camp.reachMm >= 3000 || (d.camp.pos.X == 0 && d.camp.pos.Y == 0) {
		t.Fatalf("camp reach %d pos %v", d.camp.reachMm, d.camp.pos)
	}
}

// The standard player's kill rate comes from the configuration.
func TestEnvKillsPerHour(t *testing.T) {
	e, _ := w01Env(t)
	if e.killsPerHour <= 0 {
		t.Fatalf("kills per hour %d", e.killsPerHour)
	}
}

// Tutorial-only spawn groups give no loot: the loot script skips them.
func TestEnvLootlessTemplates(t *testing.T) {
	e, _ := w01Env(t)
	if !e.lootless["m101_tut"] || e.lootless["m101"] {
		t.Fatalf("lootless %v", e.lootless)
	}
}
