package death_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// The formal respawn rules restore 50% (PK-RESPAWN-RULES-V1 restore_bps).
func TestRulesFromFormal(t *testing.T) {
	data := filepath.Join("..", "..", "..", "..", "data")
	reg, err := schema.Load(filepath.Join(data, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))}).Load(filepath.Join(data, "config"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := death.RulesFrom(snap)
	if err != nil {
		t.Fatal(err)
	}
	if r.Restore != 5000 {
		t.Fatalf("restore %d bps", r.Restore)
	}
}

// The state names and moves of 05_technology/02 §11.
func TestLegal(t *testing.T) {
	path := []entity.LifeState{entity.LifeAlive, entity.LifeDyingLocked, entity.LifeDeathComputed, entity.LifeDeathCommitted,
		entity.LifeRespawnable, entity.LifeAlive}
	for i := 1; i < len(path); i++ {
		if !death.Legal(path[i-1], path[i]) {
			t.Fatalf("%d → %d not legal", path[i-1], path[i])
		}
	}
	if death.Legal(entity.LifeAlive, entity.LifeRespawnable) || death.Legal(entity.LifeRespawnable, entity.LifeDyingLocked) {
		t.Fatal("shortcut accepted")
	}
}

// A death locks once; a player settles to RESPAWNABLE, a monster to
// DEATH_COMMITTED; only a RESPAWNABLE entity respawns, with half HP and MP.
func TestLockSettleRespawn(t *testing.T) {
	pl := &entity.Entity{Kind: entity.Player, Alive: true}
	if !death.Lock(pl, 7, 3, 1000) || pl.Alive || pl.Life != entity.LifeDyingLocked || pl.Death.Killer != 7 || pl.Death.Root != 3 {
		t.Fatalf("lock %+v", pl)
	}
	if death.Lock(pl, 8, 4, 1000) || pl.Death.Killer != 7 {
		t.Fatal("second lethal hit locked again")
	}
	if err := death.Respawn(death.Rules{Restore: 5000}, pl, 1000, 90); err == nil {
		t.Fatal("respawned while dying")
	}
	if err := death.Settle(pl, 1050, "loc.k"); err != nil || pl.Life != entity.LifeRespawnable || pl.Death.RespawnableAt != 1050 || pl.Death.PointKey != "loc.k" {
		t.Fatalf("settle %v %+v", err, pl)
	}
	if err := death.Respawn(death.Rules{Restore: 5000}, pl, 1001, 90); err != nil || !pl.Alive || pl.Life != entity.LifeAlive ||
		pl.Combat.HP != 500 || pl.Combat.MP != 45 || pl.Death != (entity.Death{}) {
		t.Fatalf("respawn %v %+v", err, pl)
	}
	// ISS-305②: a respawned player starts out of combat — no session, no
	// latest combat event, no regeneration carried over from before.
	pl2 := &entity.Entity{Kind: entity.Player, Alive: true}
	pl2.Combat.State = entity.CombatState{Active: true, Session: 9, Since: 100, Last: 900}
	pl2.Combat.LastCombat, pl2.Combat.HPCarry, pl2.Combat.HPRegenAcc, pl2.Combat.HPRegenOn = 900, 77, 400, true
	death.Lock(pl2, 7, 3, 1000)
	_ = death.Settle(pl2, 1000, "")
	if err := death.Respawn(death.Rules{Restore: 5000}, pl2, 1000, 90); err != nil {
		t.Fatal(err)
	}
	if c := pl2.Combat; c.State != (entity.CombatState{}) || c.LastCombat != 0 || c.HPCarry != 0 || c.HPRegenAcc != 0 || c.HPRegenOn {
		t.Fatalf("respawned combat state %+v last %d carry %d acc %d on %v", c.State, c.LastCombat, c.HPCarry, c.HPRegenAcc, c.HPRegenOn)
	}
	mob := &entity.Entity{Kind: entity.Monster, Alive: true}
	death.Lock(mob, 1, 1, 0)
	if err := death.Settle(mob, 0, ""); err != nil || mob.Life != entity.LifeDeathCommitted {
		t.Fatalf("monster settle %v %+v", err, mob.Life)
	}
	if err := death.Respawn(death.Rules{Restore: 5000}, mob, 1, 1); err == nil {
		t.Fatal("monster respawned")
	}
}
