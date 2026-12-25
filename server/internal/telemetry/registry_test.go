package telemetry

import (
	"strings"
	"testing"
)

func mustRegistry(t *testing.T) *Registry {
	t.Helper()
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	return r
}

// TestP1D10RegisteredEvents: the P1 events of every producer line are
// registered (account sessions, character creation, world sessions,
// combat, UI, network, security, back-office).
func TestP1D10RegisteredEvents(t *testing.T) {
	r := mustRegistry(t)
	want := []string{
		"account.session.authenticated", "character.creation.started", "character.creation.completed",
		"world.session.entered", "world.session.ended",
		"combat.skill.cast_submitted", "combat.skill.resolved", "combat.counter.performed", "combat.effect.applied",
		"combat.damage.applied", "combat.session.started", "combat.session.ended", "combat.telegraph.visible",
		"ui.screen.opened", "ui.screen.loaded", "ui.action.submitted", "ui.action.resulted", "ui.error.presented",
		"client.network.changed", "client.performance.sampled",
		"security.movement.rejected", "security.rate.limited", "security.cheat.signal",
		"ops.action.executed",
		"asset.instance.locked", "asset.instance.unlocked",
		"asset.instance.created", "asset.instance.moved", "asset.instance.destroyed",
		"asset.instance.equipped",
		"combat.heal.applied",
		"asset.refund.failed",
		"transport.trip.completed", "npc.store.purchase.completed",
		"npc.store.sale.completed", "npc.store.buyback.completed",
		"asset.instance.merged_in", "wallet.entry.posted",
		"loot.instance.picked", "progress.cultivation.changed", "progress.node.reached",
		"quest.instance.accepted", "quest.objective.progressed", "quest.instance.completed",
		"quest.instance.abandoned", "quest.reward.claimed", "quest.reward.version_fallback",
		"loot.roll.started", "loot.roll.resolved",
		"ui.confirm.decided", "ui.flow.progressed",
		"asset.instance.inspected", "navigation.route.result", "dialogue.line.presented",
		"loot.instance.spawned",
		"accessibility.setting.changed",
		"tutorial.step.started", "tutorial.step.completed", "tutorial.step.skipped",
	}
	for _, n := range want {
		if _, ok := r.Lookup(n); !ok {
			t.Errorf("event %s not registered", n)
		}
	}
	if got := len(r.Names()); got != len(want) {
		t.Errorf("Names() = %d events, want %d", got, len(want))
	}
	if r.Version() < 1 {
		t.Errorf("registry version %d", r.Version())
	}
}

// producerShapes are the events other lines already emit, with their exact
// field sets (P1-A04⑥, P1-B08②, DEC-2026-130①, B05, C03, C04).
func producerShapes() []Event {
	char := int64(7)
	nowMs := testNow.UnixMilli()
	mv := Event{Name: "security.movement.rejected", Class: ClassAudit, OccurredUnixMs: nowMs, ServerTick: 3, Character: char,
		Fields: []Field{String("reason", "SPEED"), String("from_pos", "1,2"), String("to_pos", "3,4"),
			String("allowed_m", "1.000"), String("actual_m", "2.500"), Int("dt_ms", 50), String("map_id", "w01")}}
	speed := Event{Name: "security.cheat.signal", Class: ClassAudit, OccurredUnixMs: nowMs, ServerTick: 3, Character: char,
		Fields: []Field{String("signal_types", "SPEED"), Int("model_version", 1), String("action", "OBSERVE"), String("map_id", "w01")}}
	lag := Event{Name: "security.cheat.signal", Class: ClassAudit, OccurredUnixMs: nowMs, ServerTick: 3, Character: char,
		Fields: []Field{String("signal_types", "LAG_COMP"), Int("rewind_ms", 120), Int("model_version", 1),
			String("action", "OBSERVE"), String("map_id", "w01")}}
	rate := Event{Name: "security.cheat.signal", Class: ClassAudit, OccurredUnixMs: nowMs, Character: char, Account: 2,
		Fields: []Field{String("signal_types", "RATE"), Int("model_version", 1), String("action", "DISCONNECT")}}
	limited := Event{Name: "security.rate.limited", Class: ClassAudit, OccurredUnixMs: nowMs, Character: char, Account: 2,
		Fields: []Field{String("command_class", "MOVE"), Int("window_count", 4), Int("limit", 30), String("action", "DROP")}}
	auth := Event{Name: "account.session.authenticated", OccurredUnixMs: nowMs, Account: 2,
		Fields: []Field{String("auth_method", "PASSWORD"), Bool("new_account", false), String("risk_result", "ALLOW")}}
	created := Event{Name: "character.creation.completed", OccurredUnixMs: nowMs, Account: 2, Character: char,
		Fields: []Field{String("class_id", "sword"), String("name_result", "PASS")}}
	started := Event{Name: "character.creation.started", OccurredUnixMs: nowMs, Account: 2,
		Fields: []Field{String("entry", "roster"), String("platform", "web"), String("client_event_id", "ce-1")}}
	loaded := Event{Name: "ui.screen.loaded", OccurredUnixMs: nowMs, Account: 2,
		Fields: []Field{String("screen_id", "SCR-LOGIN"), Int("load_ms", 120), String("state", "ready"), String("cache", "none")}}
	// P1-A09 (world/scene/cast.go): monsters cast too, so resolved has no
	// character subject; the producer's Class is not what decides.
	submitted := Event{Name: "combat.skill.cast_submitted", Class: ClassTelemetry, OccurredUnixMs: nowMs, ServerTick: 3, Character: char,
		Fields: []Field{String("skill_id", "jx_s1"), Int("cast_seq", 1), Int("resource_before", 100), String("target_type", "ENEMY")}}
	resolved := Event{Name: "combat.skill.resolved", Class: ClassTelemetry, OccurredUnixMs: nowMs, ServerTick: 3,
		Fields: []Field{String("skill_id", "jx_s1"), Int("cast_seq", 1), Int("hit_count", 0), Bool("effective", true),
			String("interrupt_reason", "")}}
	// P1-A10: monster casts and dodges carry no character.
	monsterCast := Event{Name: "combat.skill.cast_submitted", OccurredUnixMs: nowMs, ServerTick: 3,
		Fields: []Field{String("skill_id", "m_bite"), Int("cast_seq", 2), Int("resource_before", 0), String("target_type", "ENEMY")}}
	counter := Event{Name: "combat.counter.performed", Class: ClassTelemetry, OccurredUnixMs: nowMs, ServerTick: 3,
		Fields: []Field{Int("telegraph_root_id", 99), String("counter_type", "DODGE"), Bool("success", true), Int("entity_id", 5)}}
	return []Event{mv, speed, lag, rate, limited, auth, created, started, loaded, submitted, resolved, monsterCast, counter}
}

// P2-B05 锁定与解锁埋点（ISS-265）：BUSINESS，服务端产生、角色主体；unlocked 多带解锁冷却的绝对到期时刻，
// locked 不带。
func TestP2B05LockEvents(t *testing.T) {
	r := mustRegistry(t)
	nowMs := testNow.UnixMilli()
	common := []Field{String("instance_id", "1001"), String("location", "BAG"), Int("quantity", 5),
		String("request_id", "l1"), Int("state_version", 1)}
	locked := Event{Name: "asset.instance.locked", Class: ClassBusiness, OccurredUnixMs: nowMs, Character: 7, Account: 2,
		RequestID: "l1", Fields: common}
	unlocked := Event{Name: "asset.instance.unlocked", Class: ClassBusiness, OccurredUnixMs: nowMs, Character: 7, Account: 2,
		RequestID: "u1", Fields: append(append([]Field(nil), common...), Int("unlock_cooldown_until", nowMs+30000))}
	for _, ev := range []Event{locked, unlocked} {
		if err := r.Validate(&ev); err != nil {
			t.Errorf("%s: %v", ev.Name, err)
		}
		if spec, ok := r.Lookup(ev.Name); !ok || spec.Class != ClassBusiness {
			t.Errorf("%s not registered as BUSINESS", ev.Name)
		}
	}
	locked.Fields = append(locked.Fields, Int("unlock_cooldown_until", nowMs))
	if err := r.Validate(&locked); err == nil {
		t.Error("locked with unlock_cooldown_until accepted")
	}
	unlocked.Fields = unlocked.Fields[:len(unlocked.Fields)-1]
	if err := r.Validate(&unlocked); err == nil {
		t.Error("unlocked without unlock_cooldown_until accepted")
	}
}

// P2-B05 实例原语埋点（ISS-265 附注；06_data/03 §5）：字段与 asset/instance/ledger.go 的
// emitCreated、emitMoved、emitDestroyed 逐一对应。系统事务（奖励发放、GM）没有角色，
// 所以主体是 none：带角色与不带角色都要收。
func TestP2B05InstanceEvents(t *testing.T) {
	r := mustRegistry(t)
	nowMs := testNow.UnixMilli()
	created := Event{Name: "asset.instance.created", Class: ClassBusiness, OccurredUnixMs: nowMs, Character: 7, Account: 2,
		RequestID: "c1", Fields: []Field{String("instance_id", "1001"), String("template", "eq_sword_01"),
			String("quality", ""), String("binding", "UNBOUND"), String("lineage", ""), String("source_ref", "root-1"),
			String("source_type", "MONSTER"), String("map_id", ""), Bool("vein_tax_right", false)}}
	moved := Event{Name: "asset.instance.moved", Class: ClassBusiness, OccurredUnixMs: nowMs, Character: 7, Account: 2,
		RequestID: "m1", Fields: []Field{String("instance_id", "1001"), String("from_location", "BAG"),
			String("to_location", "CHAR_WAREHOUSE"), Int("quantity", 3), String("owner_before", "char:7"),
			String("owner_after", "char:7")}}
	destroyed := Event{Name: "asset.instance.destroyed", Class: ClassBusiness, OccurredUnixMs: nowMs, Character: 7, Account: 2,
		RequestID: "d1", Fields: []Field{String("instance_id", "1001"), String("reason", "ITEM_DISCARD"),
			String("outputs", ""), String("case_id", "")}}
	system := created
	system.Character, system.Account = 0, 0
	for _, ev := range []Event{created, moved, destroyed, system} {
		if err := r.Validate(&ev); err != nil {
			t.Errorf("%s: %v", ev.Name, err)
		}
		if spec, ok := r.Lookup(ev.Name); !ok || spec.Class != ClassBusiness {
			t.Errorf("%s not registered as BUSINESS", ev.Name)
		}
	}
	destroyed.Fields = destroyed.Fields[:2]
	if err := r.Validate(&destroyed); err == nil {
		t.Error("destroyed without outputs and case_id accepted")
	}
}

// ISS-278 并入埋点：往已有堆叠加数量时发 BUSINESS 事件 asset.instance.merged_in，字段与
// asset/instance/ledger.go 的 emitMergedIn 逐一对应；去重键 request_id + instance_id + 并入后的
// 实例版本（state_version）。系统事务没有角色，主体是 none。缺任何一个字段都被拒。
func TestISS278MergedInEvent(t *testing.T) {
	r := mustRegistry(t)
	ev := Event{Name: "asset.instance.merged_in", Class: ClassBusiness, OccurredUnixMs: testNow.UnixMilli(),
		Character: 7, Account: 2, RequestID: "refund:ab", Fields: []Field{String("instance_id", "1001"),
			String("template", "item_return_talisman"), Int("quantity", 1), String("source_type", "COMPENSATION"),
			String("source_ref", "compensation:rt1"), String("request_id", "refund:ab"), Int("state_version", 2)}}
	system := ev
	system.Character, system.Account = 0, 0
	for _, e := range []Event{ev, system} {
		if err := r.Validate(&e); err != nil {
			t.Errorf("merged_in: %v", err)
		}
	}
	if spec, ok := r.Lookup(ev.Name); !ok || spec.Class != ClassBusiness {
		t.Fatal("asset.instance.merged_in not registered as BUSINESS")
	}
	for i := range ev.Fields {
		short := ev
		short.Fields = append(append([]Field(nil), ev.Fields[:i]...), ev.Fields[i+1:]...)
		if err := r.Validate(&short); err == nil {
			t.Errorf("merged_in without %s accepted", ev.Fields[i].Key)
		}
	}
}

// P2-A03 治疗埋点（06_data/03 §4）：字段与 world/scene/heal.go 的 healed 逐一对应；
// 吸血没有效果行，effect_id 为空串；怪物也会治疗与吸血，主体是 none。
func TestP2A03HealEvent(t *testing.T) {
	r := mustRegistry(t)
	ev := Event{Name: "combat.heal.applied", Class: ClassDomain, OccurredUnixMs: testNow.UnixMilli(), ServerTick: 3,
		Fields: []Field{String("effect_id", "potion_hp_regen"), Int("source_entity", 1), Int("target_entity", 2),
			Int("raw", 166), Int("effective", 100), Int("overheal", 66), Int("budget_clipped", 0), String("map_id", "w01")}}
	if err := r.Validate(&ev); err != nil {
		t.Fatalf("heal: %v", err)
	}
	if spec, ok := r.Lookup(ev.Name); !ok || spec.Class != ClassDomain {
		t.Fatalf("combat.heal.applied not registered as DOMAIN")
	}
	ev.Fields = ev.Fields[3:7]
	if err := r.Validate(&ev); err != nil {
		t.Fatalf("heal with the catalogue's four fields only: %v", err)
	}
	ev.Fields = ev.Fields[:3]
	if err := r.Validate(&ev); err == nil {
		t.Fatal("heal without budget_clipped accepted")
	}
}

// P2-B09c（总指挥 2026-12-15，ISS-308；待设计复核 ISS-282）：突破扣减分录也发
// progress.cultivation.changed，source 为 BREAKTHROUGH，amount 为负；字段与 domain/realm 的
// cultivationEvent 逐一对应。不在枚举里的来源照旧被拒。
func TestP2B09cCultivationSources(t *testing.T) {
	r := mustRegistry(t)
	ev := func(source string, amount int64) Event {
		return Event{Name: "progress.cultivation.changed", Class: ClassBusiness, OccurredUnixMs: testNow.UnixMilli(),
			Character: 7, Account: 2, RequestID: "b1", Fields: []Field{Int("amount", amount), Int("base_amount", 0),
				Int("before", 3500), Int("after", 3500+amount), String("source", source), String("budget_id", ""),
				Int("node_before", 4), Int("node_after", 5)}}
	}
	for _, source := range []string{"KILL", "QUEST", "BREAKTHROUGH"} {
		e := ev(source, -3500)
		if err := r.Validate(&e); err != nil {
			t.Errorf("source %s: %v", source, err)
		}
	}
	bad := ev("SINK", -3500)
	if got := ReasonOf(r.Validate(&bad)); got != ReasonFields {
		t.Errorf("source SINK: reason %q, want fields", got)
	}
}

func TestP1D10ProducerShapesPass(t *testing.T) {
	r := mustRegistry(t)
	for _, ev := range producerShapes() {
		if err := r.Validate(&ev); err != nil {
			t.Errorf("%s %v: %v", ev.Name, ev.Fields[0], err)
		}
	}
}

func TestP1D10ValidateRefusals(t *testing.T) {
	r := mustRegistry(t)
	base := producerShapes()[0] // security.movement.rejected, world, character
	cases := []struct {
		name   string
		mutate func(e *Event)
		want   Reason
	}{
		{"unregistered name", func(e *Event) { e.Name = "security.movement.teleported" }, ReasonUnregistered},
		{"missing required field", func(e *Event) { e.Fields = e.Fields[1:] }, ReasonFields},
		{"extra field", func(e *Event) { e.Fields = append(e.Fields, String("speed", "9")) }, ReasonFields},
		{"duplicate field", func(e *Event) { e.Fields = append(e.Fields, String("map_id", "w02")) }, ReasonFields},
		{"wrong kind", func(e *Event) { e.Fields[5] = String("dt_ms", "50") }, ReasonFields},
		{"enum value", func(e *Event) { e.Fields[0] = String("reason", "BUDGET") }, ReasonFields},
		{"world event without tick", func(e *Event) { e.ServerTick = 0 }, ReasonTick},
		{"character event without character", func(e *Event) { e.Character = 0 }, ReasonSubject},
		{"schema version differs", func(e *Event) { e.SchemaVersion = 9 }, ReasonFields},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ev := base
			ev.Fields = append([]Field(nil), base.Fields...)
			c.mutate(&ev)
			if got := ReasonOf(r.Validate(&ev)); got != c.want {
				t.Fatalf("reason %q, want %q", got, c.want)
			}
		})
	}
	acct := producerShapes()[5]
	acct.Account = 0
	if got := ReasonOf(r.Validate(&acct)); got != ReasonSubject {
		t.Errorf("account event without account: reason %q, want subject", got)
	}
}

func TestP1D10LoadRegistryChecks(t *testing.T) {
	head := "registry_version: 1\nevents:\n"
	ev := func(name, fields string) string {
		return "  - name: " + name + "\n    type: DOMAIN\n    schema_version: 1\n    producer: service\n    subject: none\n    fields:\n" + fields
	}
	ok := ev("a.b.done", "      x: {kind: int}\n")
	if _, err := LoadRegistry([]byte(head + ok)); err != nil {
		t.Fatalf("valid registry refused: %v", err)
	}
	bad := map[string]string{
		"password field":   ev("a.b.done", "      password: {kind: string}\n"),
		"token field":      ev("a.b.done", "      session_token: {kind: string}\n"),
		"real name field":  ev("a.b.done", "      real_name: {kind: string}\n"),
		"chat text field":  ev("a.b.done", "      chat_text: {kind: string}\n"),
		"duplicate event":  ok + ok,
		"bad name":         ev("Login", "      x: {kind: int}\n"),
		"two-part name":    ev("a.done", "      x: {kind: int}\n"),
		"unknown kind":     ev("a.b.done", "      x: {kind: blob}\n"),
		"enum on int":      ev("a.b.done", "      x: {kind: int, enum: [A]}\n"),
		"unknown type":     strings.Replace(ok, "DOMAIN", "METRIC", 1),
		"unknown producer": strings.Replace(ok, "service", "robot", 1),
		"unknown subject":  strings.Replace(ok, "subject: none", "subject: guild", 1),
		"no version":       strings.Replace(ok, "schema_version: 1", "schema_version: 0", 1),
		"unknown key":      strings.Replace(ok, "type: DOMAIN", "type: DOMAIN\n    owner: d", 1),
	}
	for name, body := range bad {
		if _, err := LoadRegistry([]byte(head + body)); err == nil {
			t.Errorf("%s: registry accepted", name)
		}
	}
}

func TestP1D10FieldsFromMap(t *testing.T) {
	fs, err := FieldsFromMap(map[string]any{"b": true, "a": "x", "n": 3, "m": int64(4), "f": 0.5, "z": nil})
	if err != nil {
		t.Fatal(err)
	}
	want := []Field{String("a", "x"), Bool("b", true), Float("f", 0.5), Int("m", 4), Int("n", 3)}
	if len(fs) != len(want) {
		t.Fatalf("got %v, want %v", fs, want)
	}
	for i := range want {
		if fs[i] != want[i] {
			t.Errorf("field %d = %+v, want %+v", i, fs[i], want[i])
		}
	}
	if _, err := FieldsFromMap(map[string]any{"x": []int{1}}); err == nil {
		t.Error("slice value accepted")
	}
}
