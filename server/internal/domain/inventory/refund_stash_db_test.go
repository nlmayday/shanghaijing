package inventory_test

import (
	"slices"
	"strconv"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// 总指挥 2026-12-30：归营符退还并不进背包、也没有空格时不再 BAG_FULL 丢失，在同一事务里直接建进
// 待领取（奖励暂存，PENDING_CLAIM）：模板相同、数量 1、绑定照原符（不重置）、来源与测试标记照原符，
// 账本 CREATED（派生 request_id、根事件 compensation:<原请求>、原因列），事件来源 COMPENSATION；
// 回 SUCCESS，视图带背包与 PENDING_CLAIMS，并带一行 RewardGrant。不再发 asset.refund.failed。

// newStashEnv is newEnvWith on the formal templates with the reward stash
// wired as the refund's overflow (as the game server does).
func newStashEnv(t *testing.T) *env {
	t.Helper()
	snap := formalSnapshot(t)
	b := bind.Bind(snap)
	if !b.Econ.OK() || !b.Item.OK() {
		t.Fatal(b.Econ.Err, b.Item.Err)
	}
	rules, err := reward.BindRules(snap, b.Econ.Params, b.Item.Params)
	if err != nil {
		t.Fatal(err)
	}
	stash, err := reward.NewRefundStash(func() reward.Rules { return rules })
	if err != nil {
		t.Fatal(err)
	}
	return newEnvDeps(t, inventory.BindTemplates(snap), func(d *inventory.Deps) { d.Stash = stash })
}

// fullBagAfterUse uses the last talisman of a stack (binding and source
// as given) in a bag whose other nine slots hold materials, then fills the
// freed slot, so the refund finds neither a stack nor a free slot.
func (v *env) fullBagAfterUse(t *testing.T, binding, source string) {
	t.Helper()
	v.talisman(t, 1001, 0, 1, binding, source, false)
	for i := int64(1); i < 10; i++ {
		v.stack(t, 1001+i, bag, "BAG", int(i), "mat_ref_lq", 1)
	}
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	v.stack(t, 1100, bag, "BAG", 0, "mat_ref_lq", 1)
}

func TestRefundBagFullGoesToPendingClaims(t *testing.T) {
	v := newStashEnv(t)
	v.fullBagAfterUse(t, "CHARACTER", "TEST")
	first := v.refund(t, char, "rt1")
	wantResult(t, first, ok, none)
	q := `SELECT item_id FROM items WHERE template_id = $1 AND location = 'PENDING_CLAIM' AND amount = 1
		AND binding = 'CHARACTER' AND bound_owner_id = $2 AND source_class = 'TEST' AND test_marked
		AND root_event_id = 'compensation:rt1' AND owner_character_id = $2`
	item := v.int(t, q, talisman, char)
	claim := v.int(t, `SELECT pending_claim_id FROM pending_claims WHERE character_id = $1 AND state = 'AVAILABLE'
		AND entitlement_id IS NULL`, char)
	if got := v.int(t, `SELECT location_ref_id FROM items WHERE item_id = $1`, item); got != claim {
		t.Errorf("refunded talisman in entry %d, want %d", got, claim)
	}
	if n := v.int(t, `SELECT count(*) FROM item_events WHERE item_id = $1 AND event_type = 'CREATED'
		AND request_id = $2 AND root_event_id = 'compensation:rt1' AND business_type = 'ITEM_USE_REFUND'
		AND reason = 'RELOCATE_FAILED' AND amount_after = 1`, item, inventory.RefundRequestID("rt1")); n != 1 {
		t.Errorf("CREATED ledger rows of the stashed refund %d, want 1", n)
	}
	evs, refused := v.events.named("asset.instance.created")
	if len(refused) != 0 || len(evs) != 1 {
		t.Fatalf("created events %d (refused %v), want 1", len(evs), refused)
	}
	if f, _ := field(evs[0], "source_type"); f.Str != "COMPENSATION" {
		t.Errorf("created source_type %q, want COMPENSATION", f.Str)
	}
	if evs, _ := v.events.named("asset.refund.failed"); len(evs) != 0 {
		t.Errorf("%d asset.refund.failed events for a stashed refund, want none", len(evs))
	}
	wantStashedResult(t, first.Result, item, true)

	again := v.refund(t, char, "rt1")
	wantResult(t, again, ok, none)
	if !again.Replayed || again.Result.GetRootEventId() != first.Result.GetRootEventId() {
		t.Error("a repeated refund was not the stored result")
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = $1 AND location = 'PENDING_CLAIM'`, talisman); n != 1 {
		t.Errorf("stashed talismans %d after a resend, want 1", n)
	}
	if n := v.int(t, `SELECT count(*) FROM pending_claims WHERE character_id = $1`, char); n != 1 {
		t.Errorf("stash entries %d after a resend, want 1", n)
	}
}

// wantStashedResult: the result shows the bag and the stash with the new
// entry holding the item, and one grant line of the talisman.
func wantStashedResult(t *testing.T, res *pb.AssetCommandResult, item int64, bound bool) {
	t.Helper()
	v := res.GetViews()
	if !slices.Contains(v.GetKindsIncluded(), pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS) {
		t.Errorf("views kinds %v lack PENDING_CLAIMS", v.GetKindsIncluded())
	}
	if !slices.ContainsFunc(v.GetContainers(), func(c *pb.ContainerView) bool {
		return c.GetKind() == pb.ContainerKind_CONTAINER_KIND_BAG
	}) {
		t.Error("views lack the bag")
	}
	id := strconv.FormatInt(item, 10)
	if es := v.GetPendingClaims().GetEntries(); len(es) != 1 || !slices.Contains(es[0].GetItemIds(), id) {
		t.Errorf("stash entries %v, want one holding %s", es, id)
	}
	if !slices.ContainsFunc(v.GetStacks(), func(s *pb.StackView) bool { return s.GetStackId() == id }) {
		t.Errorf("views lack the stashed stack %s", id)
	}
	g := res.GetGrants()
	if len(g) != 1 || g[0].GetRefId() != talisman || g[0].GetAmount() != 1 || g[0].GetBound() != bound ||
		g[0].GetNameKey() == "" {
		t.Errorf("grants %v, want one talisman line (bound %v)", g, bound)
	}
}

// 不绑定的符退进待领取仍不绑定（绑定照原符，不改成绑定）。
func TestRefundStashedKeepsUnbound(t *testing.T) {
	v := newStashEnv(t)
	v.fullBagAfterUse(t, "UNBOUND", "NATURAL")
	res := v.refund(t, char, "rt1")
	wantResult(t, res, ok, none)
	item := v.int(t, `SELECT item_id FROM items WHERE template_id = $1 AND location = 'PENDING_CLAIM'
		AND binding = 'UNBOUND' AND bound_owner_id IS NULL AND source_class = 'NATURAL' AND NOT test_marked`, talisman)
	wantStashedResult(t, res.Result, item, false)
}

// 背包有空格时照旧放回背包，不建待领取条目，结果不带 PENDING_CLAIMS 和发放行。
func TestRefundWithRoomUnchangedWithStash(t *testing.T) {
	v := newStashEnv(t)
	v.talisman(t, 1001, 0, 1, "CHARACTER", "TEST", false)
	wantResult(t, v.run(t, use("rt1", 1001, 1)), ok, none)
	res := v.refund(t, char, "rt1")
	wantResult(t, res, ok, none)
	if n := v.int(t, `SELECT count(*) FROM items WHERE template_id = $1 AND location = 'BAG' AND amount = 1
		AND binding = 'CHARACTER'`, talisman); n != 1 {
		t.Errorf("talismans back in the bag %d, want 1", n)
	}
	if n := v.int(t, `SELECT count(*) FROM pending_claims`); n != 0 {
		t.Errorf("stash entries %d, want none", n)
	}
	if slices.Contains(res.Result.GetViews().GetKindsIncluded(), pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS) ||
		len(res.Result.GetGrants()) != 0 {
		t.Error("a refund into the bag answered like a stashed one")
	}
}

// 暂存已满（AVAILABLE 达容量）时照暂存的规则排队：新条目 DELIVERING（15 §9.2），实例照样在待领取，
// 不丢；结果里的暂存视图 queued_count 为 1。
func TestRefundStashFullQueues(t *testing.T) {
	v := newStashEnv(t)
	v.fullBagAfterUse(t, "CHARACTER", "TEST")
	for i := int64(1); i <= stashCapacity(t); i++ {
		v.exec(t, `INSERT INTO pending_claims (pending_claim_id, character_id, seq, state, source_name_key, grants,
			created_at, updated_at) VALUES ($1, $2, $3, 'AVAILABLE', 'loc.q', '[]', $4, $4)`, 7000+i, char, i, t0)
	}
	res := v.refund(t, char, "rt1")
	wantResult(t, res, ok, none)
	if n := v.int(t, `SELECT count(*) FROM pending_claims p JOIN items i ON i.location_ref_id = p.pending_claim_id
		WHERE p.state = 'DELIVERING' AND i.location = 'PENDING_CLAIM' AND i.template_id = $1`, talisman); n != 1 {
		t.Errorf("queued entries with the talisman %d, want 1", n)
	}
	if q := res.Result.GetViews().GetPendingClaims().GetQueuedCount(); q != 1 {
		t.Errorf("queued count %d, want 1", q)
	}
}

// stashCapacity is the formal reward stash capacity.
func stashCapacity(t *testing.T) int64 {
	t.Helper()
	snap := formalSnapshot(t)
	b := bind.Bind(snap)
	rules, err := reward.BindRules(snap, b.Econ.Params, b.Item.Params)
	if err != nil {
		t.Fatal(err)
	}
	return int64(rules.Capacity())
}
