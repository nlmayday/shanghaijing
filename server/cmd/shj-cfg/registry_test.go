package main

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// renamed sets skills.behavior_id of one row on top of a source.
type renamed struct {
	bind.Source
	skill, behavior string
}

func (r renamed) ActiveRows(table string) []map[string]any {
	rows := r.Source.ActiveRows(table)
	if table != "skill/skills" {
		return rows
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if row["id"] == r.skill {
			row = maps.Clone(row)
			row["behavior_id"] = r.behavior
		}
		out = append(out, row)
	}
	return out
}

// The formal configuration's reachable behaviour and handler keys are all
// registered (data-check passes the registry line); a key no content
// package registers is a blocking finding naming it (P1-F02 wiring of
// cast.CheckRegistryCreatable).
func TestRegistryFindings(t *testing.T) {
	data := filepath.Join("..", "..", "..", "data")
	a := app{clock: clock.NewFake(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))}
	_, snap, _, err := a.build(common{config: filepath.Join(data, "config"), schema: filepath.Join(data, "schema")})
	if err != nil {
		t.Fatal(err)
	}
	fs, err := registryFindings(snap)
	if err != nil || len(fs) != 0 {
		t.Fatalf("formal configuration: %v %+v", err, fs)
	}
	fs, err = registryFindings(renamed{Source: snap, skill: "qmj_a3", behavior: "qmj_unregistered"})
	if err != nil || len(fs) != 1 || !fs[0].Blocking || !strings.Contains(fs[0].Message, "qmj_unregistered") {
		t.Fatalf("unregistered key: %v %+v", err, fs)
	}
}
