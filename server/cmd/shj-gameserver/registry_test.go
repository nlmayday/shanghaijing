package main

import (
	"path/filepath"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
)

// The assembled registry holds every behaviour and handler key the formal
// configuration can reach in this phase (P1-F02 wires the check into
// start-up); an empty registry fails the same check.
func TestBehaviorsCoverCreatableClasses(t *testing.T) {
	data := filepath.Join("..", "..", "..", "data")
	snap, err := loadConfig(settings{configDir: filepath.Join(data, "config"), schemaDir: filepath.Join(data, "schema")})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := behaviors()
	if err != nil {
		t.Fatal(err)
	}
	if err := cast.CheckRegistryCreatable(snap, reg); err != nil {
		t.Fatalf("registry check: %v", err)
	}
	if err := cast.CheckRegistryCreatable(snap, api.NewRegistry()); err == nil {
		t.Fatal("an empty registry passed the check")
	}
}
