package telemetry

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// P2-D13: the registry holds every event the phase emits.

// The families the task names (06_data/03 §3–§9): statuses, heals, loot
// draws, instance create/move, pickup, equip, wallet entries, shop
// purchase/sale/buyback, cultivation and nodes, quests and rewards, tutorial,
// dialogue, navigation, confirm dialogs.
var p2d13Families = []string{
	"combat.effect.applied", "combat.heal.applied",
	"loot.roll.started", "loot.roll.resolved",
	"asset.instance.created", "asset.instance.moved", "loot.instance.picked", "asset.instance.equipped",
	"wallet.entry.posted",
	"npc.store.purchase.completed", "npc.store.sale.completed", "npc.store.buyback.completed",
	"progress.cultivation.changed", "progress.node.reached",
	"quest.instance.accepted", "quest.objective.progressed", "quest.instance.completed", "quest.reward.claimed",
	"tutorial.step.started", "tutorial.step.completed",
	"dialogue.line.presented", "navigation.route.result", "ui.confirm.decided",
}

func TestP2D13PhaseEventsRegistered(t *testing.T) {
	reg, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range p2d13Families {
		if _, ok := reg.events[name]; !ok {
			t.Errorf("event %s is not in events.yaml", name)
		}
	}
}

var eventLiteral = regexp.MustCompile(`"([a-z][a-z0-9_]*(?:\.[a-z][a-z0-9_]*){2,})"`)

// notEvents are dotted names under a registered family prefix that are alert
// log keys, not telemetry events (shj-reconcile writes alerts.log).
var notEvents = map[string]bool{"asset.reconcile.discrepancy": true, "asset.reconcile.failed": true}

// Every dotted name the server code emits under an event family prefix must
// be registered: the sink refuses an unregistered event, so a miss here is a
// silent loss in production.
func TestP2D13EmittedEventsAreRegistered(t *testing.T) {
	reg, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	prefixes := map[string]bool{}
	for name := range reg.events {
		prefixes[strings.SplitN(name, ".", 2)[0]] = true
	}
	root := filepath.Join("..", "..")
	var missing []string
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range eventLiteral.FindAllStringSubmatch(string(src), -1) {
			name := m[1]
			if prefixes[strings.SplitN(name, ".", 2)[0]] && !notEvents[name] {
				if _, ok := reg.events[name]; !ok {
					missing = append(missing, p+": "+name)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) > 0 {
		t.Fatalf("event names in code but not in events.yaml:\n%s", strings.Join(missing, "\n"))
	}
}
