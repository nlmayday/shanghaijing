package loot_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// One transaction creates every instance on the ground with its owner and
// expiries, the owner's spirit stone and cultivation entries and the audit.
func TestSettleCommitsTheWholePlan(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	res := v.settle(t, plan(1000, charA))
	if res.Replayed || res.PlanMismatch || res.DeathEvent != 1000 || res.CommittedAtUnixMs != t0.UnixMilli() {
		t.Fatalf("result %+v", res)
	}
	want := []lootplan.DropStatus{{DropID: equipDrop(1000), ItemID: equipItem(1000), State: lootplan.StateProtected},
		{DropID: matDrop(1000), ItemID: matItem(1000), State: lootplan.StateProtected}}
	if len(res.Drops) != 2 || res.Drops[0] != want[0] || res.Drops[1] != want[1] {
		t.Fatalf("drops %+v, want %+v", res.Drops, want)
	}
	for _, d := range []int64{equipDrop(1000), matDrop(1000)} {
		if n := v.int(t, `SELECT count(*) FROM items i JOIN ground_drops g ON g.item_id = i.item_id
			WHERE g.drop_id = $1 AND i.location = 'GROUND' AND i.location_ref_id = $1 AND i.owner_character_id IS NULL
			AND g.owner_kind = 'CHARACTER' AND g.owner_character_id = $2 AND g.protected_until = $3 AND g.expires_at = $4
			AND g.map_instance = 'qingqiu#1' AND g.monster_entity_id = 77`, d, charA, t0.Add(protect), t0.Add(ttl)); n != 1 {
			t.Errorf("drop %d not on the ground as planned", d)
		}
	}
	if b := v.int(t, `SELECT balance FROM wallets WHERE wallet_id = $1`, walletA); b != 5 {
		t.Errorf("balance %d, want 5", b)
	}
	if n := v.int(t, `SELECT count(*) FROM wallet_entries WHERE wallet_id = $1 AND source_class = 'NATURAL'
		AND business_type = 'KILL_SETTLEMENT' AND business_id = '1000' AND leg = 'char:11:kill' AND amount = 5`, walletA); n != 1 {
		t.Errorf("spirit stone entry missing")
	}
	if n := v.int(t, `SELECT count(*) FROM cultivation_entries WHERE character_id = $1 AND amount = 10 AND before = 0
		AND after = 10 AND business_id = '1000' AND leg = 'char:11:kill' AND source_class = 'NATURAL'`, charA); n != 1 {
		t.Errorf("cultivation entry missing")
	}
	if c := v.int(t, `SELECT cultivation FROM character_progress WHERE character_id = $1`, charA); c != 10 {
		t.Errorf("cultivation %d, want 10", c)
	}
	if n := v.int(t, `SELECT count(*) FROM kill_loot_audit WHERE death_event_id = '1000'`); n != 4 {
		t.Errorf("audit rows %d, want 4", n)
	}
	if len(v.hook.calls) != 1 || v.hook.calls[0].DeathEvent != "1000" || v.hook.calls[0].MonsterID != "mon_fox" ||
		v.hook.calls[0].Rewardless {
		t.Errorf("kill hook calls %+v", v.hook.calls)
	}
	// The hook's events go out after the commit, as the hook made them.
	if evs := v.events.named(hookEvent); len(evs) != 1 || evs[0].Account != acctA {
		t.Errorf("hook events %+v", evs)
	}
}

// P2-C12b: the settlement result carries each recipient's spirit stone
// ledger row as a wallet entry (reason KILL, the monster template as
// counterparty); a replay reads the same rows back from the ledger.
func TestSettleResultCarriesWalletEntries(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	p := plan(1010, charA)
	res := v.settle(t, p)
	id := v.int(t, `SELECT entry_id FROM wallet_entries WHERE business_type = 'KILL_SETTLEMENT' AND business_id = '1010'`)
	check := func(what string, r lootplan.SettleResult) {
		t.Helper()
		if len(r.Wallet) != 1 {
			t.Fatalf("%s wallet %+v, want one credit", what, r.Wallet)
		}
		w := r.Wallet[0]
		e := w.Entry
		if w.CharacterID != charA || e.GetEntryId() != id || e.GetAmount() != 5 || e.GetBalanceAfter() != 5 ||
			e.GetReason() != pb.WalletEntryReason_WALLET_ENTRY_REASON_KILL || e.GetCounterpartyRef() != "mon_fox" ||
			e.GetDirection() != pb.WalletDirection_WALLET_DIRECTION_GAIN || e.GetSourceClass() != pb.SourceClass_SOURCE_CLASS_NATURAL ||
			e.GetCurrencyId() != stone || e.GetCreatedAtUnixMs() != t0.UnixMilli() {
			t.Fatalf("%s wallet credit %d %v (ledger row %d)", what, w.CharacterID, e, id)
		}
	}
	check("settled", res)
	again := v.settle(t, p)
	if !again.Replayed {
		t.Fatal("second settle not replayed")
	}
	check("replayed", again)
	if got := res.WalletOf(charA); len(got) != 1 || got[0].GetEntryId() != id {
		t.Errorf("WalletOf(%d) = %v", charA, got)
	}
	if got := res.WalletOf(charA + 1); len(got) != 0 {
		t.Errorf("WalletOf another character = %v", got)
	}
}

// CORE-003 traceability: source type, map and event, original owner, rule
// version and random branch of each instance can be queried; the vendor
// liability accrued at generation is stored with the instance (ISS-292);
// the audit restores the draw path by death event ID.
func TestSettledInstancesAreTraceable(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, plan(1001, charA))
	got := v.str(t, `SELECT i.source_class || '|' || i.source_map_id || '|' || i.source_region || '|' || i.source_event_id
		|| '|' || i.source_monster_template_id || '|' || i.root_event_id || '|' || e.rule_version || '|' || e.seed_branch
		|| '|' || e.vendor_liability || '|' || coalesce(e.original_owner_id::text, '-')
		FROM items i JOIN equipment_instances e ON e.item_id = i.item_id WHERE i.item_id = $1`, equipItem(1001))
	if want := "NATURAL|qingqiu|outer|1001|mon_fox|drop:1001|item-v1|gen:77|12|-"; got != want {
		t.Errorf("trace %q, want %q", got, want)
	}
	if s := v.str(t, `SELECT source_class FROM items WHERE item_id = $1`, matItem(1001)); s != "NATURAL" {
		t.Errorf("material source %q", s)
	}
	path := v.str(t, `SELECT string_agg(draw_seq || ':' || roll_kind || ':' || coalesce(result_item_id::text, '-') || ':' ||
		coalesce(ground_drop_id::text, '-') || ':' || (roll_path->>'PoolID'), ',' ORDER BY draw_seq)
		FROM kill_loot_audit WHERE death_event_id = '1001'`)
	want := "1000:EQUIPMENT:10015:10011:p_field,100000:SOUL:-:-:soul_roll,200000:MATERIAL:10016:10012:material_roll," +
		"300000:SPIRIT_STONE:-:-:spirit_stone_base"
	if path != want {
		t.Errorf("audit path %q, want %q", path, want)
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE root_event_id = 'drop:1001' AND event_type = 'CREATED'`); n != 2 {
		t.Errorf("created ledger rows %d", n)
	}
}

// A death without an owner drops PUBLIC loot without protection.
func TestSettleWithoutOwnerIsPublic(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	res := v.settle(t, plan(1002, 0))
	if res.Drops[0].State != lootplan.StatePublic {
		t.Fatalf("state %s", res.Drops[0].State)
	}
	if n := v.int(t, `SELECT count(*) FROM ground_drops WHERE protected_until IS NULL AND owner_kind = 'NONE'`); n != 2 {
		t.Errorf("public drops %d", n)
	}
}

// CORE-003: the same death submitted 100 times settles once and every
// answer carries the same drops; a resend with another plan is flagged and
// the first plan stays.
func TestSettleSameDeathHundredTimesOnce(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	p := plan(1003, charA)
	results := make([]lootplan.SettleResult, 100)
	errs := make([]error, 100)
	var wg sync.WaitGroup
	for i := range 100 {
		wg.Go(func() { results[i], errs[i] = v.svc.SettleKill(context.Background(), p) })
	}
	wg.Wait()
	replayed := 0
	for i, r := range results {
		if errs[i] != nil {
			t.Fatalf("submission %d: %v", i, errs[i])
		}
		if r.Replayed {
			replayed++
		}
		if r.PlanMismatch || len(r.Drops) != 2 || r.Drops[0] != results[0].Drops[0] || r.CommittedAtUnixMs != t0.UnixMilli() {
			t.Fatalf("submission %d: %+v", i, r)
		}
	}
	if replayed != 99 {
		t.Errorf("replayed %d, want 99", replayed)
	}
	if b := v.int(t, `SELECT balance FROM wallets WHERE wallet_id = $1`, walletA); b != 5 {
		t.Errorf("balance %d, want 5", b)
	}
	if c := v.counts(t); c[0] != 1 || c[1] != 2 || c[3] != 1 || c[4] != 1 || c[5] != 4 {
		t.Errorf("rows %v", c)
	}
	other := p
	other.Grants = []lootplan.Grant{{CharacterID: charA, CurrencyID: stone, SpiritStone: 500, Cultivation: 10}}
	other = withHash(other)
	r := v.settle(t, other)
	if !r.Replayed || !r.PlanMismatch {
		t.Errorf("different plan: %+v", r)
	}
	if b := v.int(t, `SELECT balance FROM wallets WHERE wallet_id = $1`, walletA); b != 5 {
		t.Errorf("balance after mismatch %d, want 5", b)
	}
	if n := len(v.events.named("wallet.entry.posted")); n != 1 {
		t.Errorf("wallet events %d, want 1", n)
	}
}

// A plan the configuration does not allow is refused whole: nothing is
// written, and the refusal is definite (*Refusal).
func TestSettleRefusesInvalidPlan(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	cases := []struct {
		name string
		mut  func(p *lootplan.Plan)
	}{
		{"unknown equipment template", func(p *lootplan.Plan) { p.Drops[0].Item.TemplateID = "eq_none" }},
		{"slot of another template", func(p *lootplan.Plan) { p.Drops[0].Equipment.SlotID = "ring" }},
		{"unknown material template", func(p *lootplan.Plan) { p.Drops[1].Item.TemplateID = "mat_none" }},
		{"grade outside the source pool", func(p *lootplan.Plan) { p.Drops[0].Equipment.QualityID = "xian" }},
		{"unknown grade", func(p *lootplan.Plan) { p.Drops[0].Equipment.QualityID = "zzz" }},
		{"missing source class", func(p *lootplan.Plan) { p.Drops[0].Item.Source.Class = "" }},
		{"not a natural drop", func(p *lootplan.Plan) { p.Drops[1].Item.Source.Class = "GM" }},
		{"source of another map", func(p *lootplan.Plan) { p.Drops[0].Item.Source.MapID = "heishui" }},
		{"source of another monster", func(p *lootplan.Plan) { p.Drops[1].Item.Source.MonsterTemplateID = "mon_x" }},
		{"unknown currency", func(p *lootplan.Plan) { p.Grants[0].CurrencyID = "gold" }},
		{"soul drop", func(p *lootplan.Plan) { p.Drops[0].Kind, p.Drops[0].DrawSeq = lootplan.RollSoul, lootplan.SeqSoul }},
		{"hash of another plan", func(p *lootplan.Plan) { p.PlanHash = "x" }},
	}
	for i, c := range cases {
		p := plan(uint64(2000+i), charA)
		c.mut(&p)
		if c.name != "hash of another plan" {
			p = withHash(p)
		}
		_, err := v.svc.SettleKill(context.Background(), p)
		var r *loot.Refusal
		if !errors.As(err, &r) || r.Code != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Errorf("%s: err %v, want INVALID_ARGUMENT refusal", c.name, err)
		}
	}
	if c := v.counts(t); c != [7]int64{} {
		t.Errorf("rows written by refused plans: %v", c)
	}
	if len(v.hook.calls) != 0 {
		t.Errorf("kill hook ran for refused plans")
	}
}

// A transaction that fails mid-way leaves no instance, entry or audit; the
// resend then commits once.
func TestSettleFailedCommitLeavesNothing(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	p := plan(1004, charA)
	v.failTx = true
	_, err := v.svc.SettleKill(context.Background(), p)
	var r *loot.Refusal
	if err == nil || errors.As(err, &r) {
		t.Fatalf("failed commit: %v, want an unknown-outcome error", err)
	}
	if c := v.counts(t); c != [7]int64{} {
		t.Fatalf("rows after failed commit: %v", c)
	}
	if b := v.int(t, `SELECT balance FROM wallets WHERE wallet_id = $1`, walletA); b != 0 {
		t.Fatalf("balance %d", b)
	}
	if n := len(v.events.named("asset.instance.created")); n != 0 {
		t.Fatalf("events before commit: %d", n)
	}
	v.hook.fail = errors.New("hook down")
	if _, err := v.svc.SettleKill(context.Background(), p); err == nil {
		t.Fatal("hook failure did not fail the settlement")
	}
	if c := v.counts(t); c != [7]int64{} {
		t.Fatalf("rows after hook failure: %v", c)
	}
	v.failTx, v.hook.fail = false, nil
	if res := v.settle(t, p); res.Replayed {
		t.Fatal("resend after failure replayed")
	}
	if b := v.int(t, `SELECT balance FROM wallets WHERE wallet_id = $1`, walletA); b != 5 {
		t.Fatalf("balance %d", b)
	}
}

// Events after the commit: one created per instance (source type NATURAL),
// the wallet entry, and progress.cultivation.changed; all registered.
func TestSettleEvents(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, plan(1005, charA))
	created := v.events.named("asset.instance.created")
	if len(created) != 2 {
		t.Fatalf("created events %d", len(created))
	}
	if f, _ := field(created[0], "source_type"); f.Str != "NATURAL" {
		t.Errorf("source_type %q", f.Str)
	}
	cult := v.events.named("progress.cultivation.changed")
	if len(cult) != 1 || cult[0].Character != charA {
		t.Fatalf("cultivation events %+v", cult)
	}
	for k, want := range map[string]int64{"amount": 10, "base_amount": 10, "before": 0, "after": 10} {
		if f, _ := field(cult[0], k); f.Int != want {
			t.Errorf("%s = %d, want %d", k, f.Int, want)
		}
	}
	if f, _ := field(cult[0], "source"); f.Str != "KILL" {
		t.Errorf("source %q", f.Str)
	}
	if errs := v.events.refusals(); len(errs) != 0 {
		t.Errorf("events refused by the registry: %v", errs)
	}
	_ = instance.LocGround
}
