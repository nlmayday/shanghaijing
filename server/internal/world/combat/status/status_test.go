package status_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/status"
)

const (
	srcA = status.EntityID(7)
	srcB = status.EntityID(8)
)

// inst is an instance of status from src applied at for dur (0: no
// expiry), compared by HIGHEST rules with value.
func inst(st, effect string, src status.EntityID, at, dur num.Millis, value int64) status.Instance {
	x := status.Instance{Effect: effect, Status: st, Source: src, Skill: "test_skill", Stacks: 1, Value: value, AppliedAt: at}
	if dur > 0 {
		x.ExpiresAt = at + dur
	}
	return x
}

// add applies x and fails the test on an error.
func add(t *testing.T, c *status.Container, p combat.Params, x status.Instance) (int, int) {
	t.Helper()
	b, a, err := c.Add(p, x, nil)
	if err != nil {
		t.Fatalf("add %s: %v", x.Status, err)
	}
	return b, a
}

// durationOf is the duration_ms of the first effects row applying a status
// of category cat (0 when no row does).
func durationOf(t *testing.T, p combat.Params, cat combat.StatusCategory) (string, num.Millis) {
	snap, _ := load(t)
	for _, r := range snap.ActiveRows("skill/effects") {
		st := str(r["status_id"])
		if st == "" || i64(r["duration_ms"]) <= 0 {
			continue
		}
		if d, err := combat.LookupStatus(p, st); err == nil && d.Category == cat {
			return st, num.Millis(i64(r["duration_ms"]))
		}
	}
	return "", 0
}

// One status of each dictionary category: the container keeps the source
// entity, source skill, creation event, layers and absolute expiry, and
// the dictionary row (category, stack rule, death and map-change handling)
// is the one configured in skill/status.
func TestDictionaryOnePerCategory(t *testing.T) {
	snap, p := load(t)
	rows := map[string]map[string]any{}
	for _, r := range snap.ActiveRows("skill/status") {
		rows[str(r["status_id"])] = r
	}
	for _, cat := range combat.AllCategories() {
		st, dur := durationOf(t, p, cat)
		if st == "" {
			i := slices.IndexFunc(p.Control.Statuses, func(d combat.StatusDef) bool { return d.Category == cat })
			if i < 0 {
				t.Fatalf("no dictionary row of category %s", cat)
			}
			st, dur = p.Control.Statuses[i].ID, 1500
		}
		def, err := combat.LookupStatus(p, st)
		if err != nil {
			t.Fatal(err)
		}
		row := rows[st]
		dm, _ := row["death_map_change"].(map[string]any)
		if string(def.Category) != str(row["category"]) || string(def.Stack) != str(row["stack_rule"]) ||
			def.KeepOnDeath != (str(dm["on_death"]) == "KEEP") || def.KeepOnMapChange != (str(dm["on_map_change"]) == "KEEP") {
			t.Fatalf("%s: bound row %+v differs from config %v", st, def, row)
		}
		var c status.Container
		x := inst(st, st, srcA, 10_000, dur, 0)
		x.Created = 42
		if _, after, err := c.Add(p, x, nil); err != nil || after != 1 {
			t.Fatalf("%s: add after=%d err=%v", st, after, err)
		}
		got := c.Effects[0]
		if got.Source != srcA || got.Skill != "test_skill" || got.Created != 42 || got.Stacks != 1 ||
			got.ExpiresAt-got.AppliedAt != dur || got.ExpiresAt != 10_000+dur {
			t.Fatalf("%s (%s): instance %+v, want source %d, duration %d", st, cat, got, srcA, dur)
		}
	}
}

// 同组取最高: slow and anti-heal keep the highest magnitude whatever the
// source (05 §7.0.1, stack_rule HIGHEST).
func TestStackHighestInGroup(t *testing.T) {
	p := params(t)
	for _, st := range []string{"slow", "anti_heal"} {
		var c status.Container
		add(t, &c, p, inst(st, st+"_a", srcA, 0, 5000, 3000))
		add(t, &c, p, inst(st, st+"_b", srcB, 100, 5000, 2000))
		if len(c.Effects) != 1 || c.Effects[0].Source != srcA || c.Effects[0].Value != 3000 {
			t.Fatalf("%s: weaker one replaced the stronger: %+v", st, c.Effects)
		}
		add(t, &c, p, inst(st, st+"_b", srcB, 200, 5000, 4000))
		if len(c.Effects) != 1 || c.Effects[0].Source != srcB || c.Effects[0].Value != 4000 || c.Effects[0].ExpiresAt != 5200 {
			t.Fatalf("%s: stronger one did not replace: %+v", st, c.Effects)
		}
	}
}

// dot is a damage-over-time instance of status from src: ticks every
// second for dur.
func dot(st string, src status.EntityID, at, dur num.Millis) status.Instance {
	x := inst(st, st, src, at, dur, 0)
	x.Periodic = true
	x.Dot = combat.NewDot(string(rune('0'+src)), st, attr.Snapshot{}, 1000, 0, at, dur, 1000)
	return x
}

// 同源刷新不补跳: a same-source DOT refresh moves the expiry and keeps the
// schedule and the ticks landed; another source is its own group (05 §8,
// DEC-2026-084).
func TestStackSameSourceRefreshKeepsTicks(t *testing.T) {
	p := params(t)
	for _, st := range []string{"poison_dot", "snake_venom"} {
		var c status.Container
		var due status.Due
		add(t, &c, p, dot(st, srcA, 0, 3000))
		c.Update(1500, &due)
		if len(due.Dots) != 1 || c.Effects[0].Ticked != 1 {
			t.Fatalf("%s: ticks due %d ticked %d, want 1", st, len(due.Dots), c.Effects[0].Ticked)
		}
		add(t, &c, p, dot(st, srcA, 1500, 3000))
		x := c.Effects[0]
		if len(c.Effects) != 1 || x.Ticked != 1 || x.AppliedAt != 0 || x.Dot.AppliedAt != 0 || x.Dot.ExpiresAt != 4500 || x.ExpiresAt != 4500 {
			t.Fatalf("%s: refresh %+v, want schedule from 0, one tick landed, expiry 4500", st, x)
		}
		c.Update(4500, &due)
		if len(due.Dots) != 3 || len(c.Effects) != 0 {
			t.Fatalf("%s: %d more ticks (want 3: no extra tick), %d left", st, len(due.Dots), len(c.Effects))
		}
		add(t, &c, p, dot(st, srcA, 5000, 3000))
		add(t, &c, p, dot(st, srcB, 5000, 3000))
		if st == "poison_dot" && len(c.Effects) != 2 {
			t.Fatalf("poison_dot: another source must be its own group: %+v", c.Effects)
		}
	}
}

// 同名同源刷新、同名异源取最高: the same buff from its source refreshes, from
// another source it replaces only when higher; a different buff coexists.
func TestStackBuffSameNameSameSource(t *testing.T) {
	p := params(t)
	var c status.Container
	add(t, &c, p, inst("buff_stat", "jin_shen", srcA, 0, 5000, 1000))
	add(t, &c, p, inst("buff_stat", "jin_shen", srcA, 1000, 5000, 500))
	if len(c.Effects) != 1 || c.Effects[0].Value != 500 || c.Effects[0].ExpiresAt != 6000 {
		t.Fatalf("same source must refresh: %+v", c.Effects)
	}
	add(t, &c, p, inst("buff_stat", "jin_shen", srcB, 2000, 5000, 400))
	if len(c.Effects) != 1 || c.Effects[0].Source != srcA {
		t.Fatalf("weaker other source replaced: %+v", c.Effects)
	}
	add(t, &c, p, inst("buff_stat", "jin_shen", srcB, 2000, 5000, 800))
	if len(c.Effects) != 1 || c.Effects[0].Source != srcB || c.Effects[0].Value != 800 {
		t.Fatalf("stronger other source kept out: %+v", c.Effects)
	}
	add(t, &c, p, inst("buff_stat", "bu_dong", srcA, 2000, 5000, 100))
	if len(c.Effects) != 2 {
		t.Fatalf("a different buff must coexist: %+v", c.Effects)
	}
}

// 按层数与持续时间: a school resource adds layers up to max_stacks and
// refreshes; each source keeps its own layers.
func TestStackLayers(t *testing.T) {
	p := params(t)
	def, _ := combat.LookupStatus(p, "sword_qi")
	var c status.Container
	for i := 1; i <= def.MaxStacks+1; i++ {
		_, after := add(t, &c, p, inst("sword_qi", "sword_qi", srcA, num.Millis(i*100), 8000, 0))
		if after != min(i, def.MaxStacks) {
			t.Fatalf("layer %d: after %d (max %d)", i, after, def.MaxStacks)
		}
	}
	if len(c.Effects) != 1 || c.Effects[0].ExpiresAt != num.Millis((def.MaxStacks+1)*100)+8000 {
		t.Fatalf("layers not refreshed: %+v", c.Effects)
	}
	before, after := add(t, &c, p, inst("sword_qi", "sword_qi", srcB, 0, 8000, 0))
	if before != 0 || after != 1 || c.Stacks("sword_qi", srcA) != def.MaxStacks || c.Stacks("sword_qi", 0) != def.MaxStacks+1 {
		t.Fatalf("another source: before %d after %d", before, after)
	}
}

// Expiry: an instance ends when its absolute expiry is reached and is
// reported (handler instances then get OnExpire); no expiry never ends by
// time; shields expire too. A timed handler instance reports its ticks.
func TestExpiry(t *testing.T) {
	p := params(t)
	var c status.Container
	add(t, &c, p, inst("slow", "slow", srcA, 0, 2000, 3000))
	add(t, &c, p, inst("flaw", "flaw", srcA, 0, 0, 0))
	h := inst("", "regen", srcA, 0, 3000, 0)
	h.Handler, h.Interval = "regen", 1000
	add(t, &c, p, h)
	c.Shields = []combat.Shield{{ID: "s", Kind: "k", Remaining: 10, ExpiresAt: 2000}}
	var due status.Due
	if c.Update(1999, &due) || len(due.Ended) != 0 || len(due.Handlers) != 1 {
		t.Fatalf("before expiry: ended %d handler ticks %d", len(due.Ended), len(due.Handlers))
	}
	if !c.Update(2000, &due) || len(due.Ended) != 1 || due.Ended[0].Status != "slow" || len(c.Shields) != 0 {
		t.Fatalf("at expiry: ended %+v shields %+v", due.Ended, c.Shields)
	}
	c.Update(5000, &due)
	if len(due.Handlers) != 1 || due.Handlers[0].K != 3 || len(due.Ended) != 1 || due.Ended[0].Handler != "regen" {
		t.Fatalf("handler: ticks %+v ended %+v", due.Handlers, due.Ended)
	}
	if len(c.Effects) != 1 || c.Effects[0].Status != "flaw" {
		t.Fatalf("no-expiry instance must stay: %+v", c.Effects)
	}
}

// Death clears by each status's on_death; out of combat clears the statuses
// whose end rules hold OUT_OF_COMBAT (the school resources).
func TestDeathAndOutOfCombat(t *testing.T) {
	p := withRow(params(t), combat.StatusDef{ID: "keep_test", Category: combat.CategoryInstanceMechanic,
		Stack: combat.StackScript, Dispel: combat.DispelNone, EndRules: []combat.EndRule{combat.EndMechanicEnd},
		KeepOnDeath: true, KeepOnMapChange: true})
	var c status.Container
	add(t, &c, p, inst("slow", "slow", srcA, 0, 2000, 3000))
	add(t, &c, p, inst("keep_test", "keep_test", srcA, 0, 9000, 0))
	add(t, &c, p, inst("", "passive", srcA, 0, 0, 0))
	c.Shields = []combat.Shield{{ID: "s", Kind: "k", Remaining: 10}}
	ended := c.ClearOnDeath(p, nil)
	if len(ended) != 2 || len(c.Effects) != 1 || c.Effects[0].Status != "keep_test" || len(c.Shields) != 0 {
		t.Fatalf("death: ended %+v kept %+v shields %+v", ended, c.Effects, c.Shields)
	}
	c.Reset()
	add(t, &c, p, inst("flaw", "flaw", srcA, 0, 0, 0))
	add(t, &c, p, inst("sword_qi", "sword_qi", srcB, 0, 0, 0))
	add(t, &c, p, inst("slow", "slow", srcA, 0, 2000, 3000))
	if ended := c.EndBy(p, combat.EndOutOfCombat, srcB, nil); len(ended) != 1 || ended[0].Status != "sword_qi" {
		t.Fatalf("out of combat of source B: %+v", ended)
	}
	if ended := c.EndBy(p, combat.EndOutOfCombat, 0, nil); len(ended) != 1 || ended[0].Status != "flaw" {
		t.Fatalf("out of combat: %+v", ended)
	}
	if len(c.Effects) != 1 || c.Effects[0].Status != "slow" {
		t.Fatalf("slow must stay out of combat: %+v", c.Effects)
	}
}

// Map change and leaving the world: statuses whose on_map_change is REMOVE
// end, KEEP ones are exported with their absolute expiry; entering again
// restores the unexpired ones with their remaining time and drops the
// expired ones.
func TestMapChangeSaveRestore(t *testing.T) {
	p := withRow(params(t), combat.StatusDef{ID: "keep_test", Category: combat.CategoryBuffStat,
		Stack: combat.StackRefreshElseHigh, Dispel: combat.DispelNone, EndRules: []combat.EndRule{combat.EndExpire},
		KeepOnMapChange: true})
	const holder = status.EntityID(3)
	var c status.Container
	add(t, &c, p, inst("slow", "slow", srcA, 0, 2000, 3000))
	add(t, &c, p, inst("keep_test", "long", holder, 0, 60_000, 500))
	add(t, &c, p, inst("keep_test", "short", srcA, 0, 10_000, 200))
	saved := c.Export(p, holder, nil)
	if len(saved) != 2 || saved[0].ExpiresAt != 60_000 || !saved[0].FromSelf || saved[1].FromSelf {
		t.Fatalf("export %+v, want both keep_test with absolute expiries", saved)
	}
	ended := c.ClearOnMapChange(p, nil)
	if len(ended) != 1 || ended[0].Status != "slow" || len(c.Effects) != 2 {
		t.Fatalf("map change: ended %+v kept %+v", ended, c.Effects)
	}
	var back status.Container
	const newID = status.EntityID(11)
	next := back.Restore(saved, 30_000, newID, 100)
	if len(back.Effects) != 1 || back.Effects[0].Effect != "long" || back.Effects[0].ExpiresAt != 60_000 ||
		back.Effects[0].Source != newID || back.Effects[0].Value != 500 || back.Effects[0].Created != 101 || next != 101 {
		t.Fatalf("restore %+v next %d, want only the unexpired one, 30 s left", back.Effects, next)
	}
}

// An unregistered status ID is refused.
func TestUnknownStatusRefused(t *testing.T) {
	var c status.Container
	if _, _, err := c.Add(params(t), inst("no_such_status", "x", srcA, 0, 1000, 0), nil); err == nil {
		t.Fatal("unregistered status accepted")
	}
}

// twenty is a container with 20 statuses, none due before 1 000 000.
func twenty(tb testing.TB) status.Container {
	p := params(tb)
	var c status.Container
	ids := []string{"slow", "anti_heal", "mark", "super_armor", "flaw", "sword_qi", "counter", "steadfast", "vitality", "synergy"}
	for i := range 20 {
		x := inst(ids[i%len(ids)], ids[i%len(ids)], status.EntityID(100+i), 0, 1_000_000, int64(i))
		x.Created = uint64(i + 1)
		x.Status = ids[i%len(ids)]
		if _, _, err := c.Add(p, x, nil); err != nil {
			tb.Fatal(err)
		}
	}
	for len(c.Effects) < 20 { // HIGHEST rows merge: top up with handler instances
		h := inst("", "h", srcA, 0, 1_000_000, 0)
		h.Handler, h.Interval = "h", 2_000_000
		c.Effects = append(c.Effects, h)
	}
	return c
}

func TestStatusTickDoesNotAllocate(t *testing.T) {
	c := twenty(t)
	var due status.Due
	at := num.Millis(1000)
	if n := testing.AllocsPerRun(100, func() { at++; c.Update(at, &due) }); n != 0 {
		t.Fatalf("Update allocates %.1f times", n)
	}
}

// BenchmarkStatusTick: one entity with 20 statuses, one update (P2-A01
// done criterion: at most 2 µs).
func BenchmarkStatusTick(b *testing.B) {
	c := twenty(b)
	var due status.Due
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		c.Update(num.Millis(1000+i%500_000), &due)
	}
}
