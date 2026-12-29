package cast_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
)

// P2-A05: the trigger source registry (02_requirements/05 §8.1). Every
// effects row with a trigger event or a handler is a registered source
// whose interval is its declared icd_ms, or trigger.default_icd_ms when
// it declares none; the table is in effect ID order.
func TestTriggerSourceRegistry(t *testing.T) {
	bk := book(t)
	p := formal.b.Combat.Params.Triggers
	srcs := bk.TriggerSources()
	if len(srcs) == 0 || !slices.IsSortedFunc(srcs, func(a, b cast.TriggerSource) int {
		return compareStr(a.Effect, b.Effect)
	}) {
		t.Fatalf("trigger sources %d, sorted %v", len(srcs), slices.IsSortedFunc(srcs, func(a, b cast.TriggerSource) int {
			return compareStr(a.Effect, b.Effect)
		}))
	}
	for _, r := range formal.snap.ActiveRows("skill/effects") {
		id := fmt.Sprint(r["id"])
		tr, _ := r["trigger"].(map[string]any)
		handler, _ := r["handler_id"].(string)
		event, _ := tr["event"].(string)
		src, ok := bk.TriggerSource(id)
		if event == "" && handler == "" {
			if ok {
				t.Errorf("%s registered without trigger or handler", id)
			}
			continue
		}
		icd, _ := tr["icd_ms"].(int64)
		want := cast.TriggerSource{Effect: id, Event: event, Interval: num.Millis(icd), Declared: icd > 0}
		want.Condition, _ = tr["condition"].(string)
		want.Counting, _ = tr["counting"].(bool)
		want.Self = tr["acts_on"] == "SELF" // ISS-379, ISS-380 columns
		if icd == 0 {
			want.Interval = p.DefaultICD
		}
		if !ok || src != want {
			t.Errorf("%s: source %+v (%v), want %+v", id, src, ok, want)
		}
	}
}

// Every 筑基 node passive row that triggers (a trigger event or a handler)
// is registered: its effects reach the kernel only through the trigger
// mechanism (05 §8.1; P2-A05).
func TestZhujiNodePassivesRegistered(t *testing.T) {
	bk := book(t)
	n := 0
	for _, m := range formal.snap.ActiveRows("skill/manuals") {
		nodes, _ := m["passive_nodes"].([]any)
		for _, x := range nodes {
			nm, _ := x.(map[string]any)
			if nm["realm_id"] != "zhuji" {
				continue
			}
			ids, _ := nm["effect_ids"].([]any)
			for _, v := range ids {
				d, ok := bk.Effect(fmt.Sprint(v))
				if !ok {
					t.Fatalf("node effect %v unknown", v)
				}
				if d.Trigger.Event == "" && d.Handler == "" {
					continue
				}
				n++
				if src, ok := bk.TriggerSource(d.ID); !ok || src.Interval <= 0 {
					t.Errorf("筑基 node %s not registered: %+v %v", d.ID, src, ok)
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no 筑基 node passive with a trigger or handler")
	}
}

// effectsOverlay adds rows to skill/effects.
type effectsOverlay struct {
	bind.Source
	rows []map[string]any
}

func (o effectsOverlay) ActiveRows(table string) []map[string]any {
	rows := o.Source.ActiveRows(table)
	if table == "skill/effects" {
		return append(slices.Clone(rows), o.rows...)
	}
	return rows
}

// A declared interval below trigger.min_icd_ms refuses the book.
func TestTriggerIntervalBelowFloorRefused(t *testing.T) {
	book(t)
	low := formal.b.Combat.Params.Triggers.MinICD - 1
	row := map[string]any{"id": "low_icd", "effect_id": "low_icd", "effect_kind": "TAG",
		"trigger": map[string]any{"event": "HIT", "icd_ms": int64(low)}}
	if _, err := cast.NewBook(effectsOverlay{Source: formal.snap, rows: []map[string]any{maps.Clone(row)}}, formal.b, formal.kit); err == nil {
		t.Fatalf("a trigger icd_ms %d below the floor was accepted", low)
	}
}

func compareStr(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
