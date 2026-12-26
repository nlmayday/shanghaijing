package reward_test

import (
	"context"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/domain/reward"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// claimID is the only open stash entry of c.
func (v *env) claimID(t *testing.T, c int64) int64 {
	t.Helper()
	return v.int(t, `SELECT pending_claim_id FROM pending_claims WHERE character_id = $1 AND state <> 'CLAIMED'
		ORDER BY seq DESC LIMIT 1`, c)
}

// With a full bag, the reward goes to the stash: nothing on the ground,
// nothing lost (BASE-B04, CORE-004). Spirit stone and cultivation are not
// items and arrive anyway.
func TestSubmitFullBagGoesToStash(t *testing.T) {
	v := newEnv(t, 4)
	v.fillBag(t, char, bag, 0, 4)
	v.completable(t, char, 500, "q_pot", "rb_pot")
	ok(t, v.submit(t, char, "s1", "q_pot"))
	id := v.claimID(t, char)
	if n := v.int(t, `SELECT count(*) FROM pending_claims WHERE pending_claim_id = $1 AND state = 'AVAILABLE'
		AND source_name_key = 'loc.quest.reward.rb_pot' AND expires_at IS NULL`, id); n != 1 {
		t.Fatalf("stash entry %d not AVAILABLE", id)
	}
	if got := v.int(t, `SELECT coalesce(sum(amount), 0) FROM items WHERE location = 'PENDING_CLAIM'
		AND location_ref_id = $1 AND template_id = $2 AND owner_character_id = $3`, id, potion, char); got != 3 {
		t.Errorf("%d potions in the stash entry", got)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE location = 'GROUND'`); n != 0 {
		t.Errorf("%d items on the ground", n)
	}
	if got := v.stone(t, char); got != pkg(t, "QR-L").SpiritStone {
		t.Errorf("spirit stone %d", got)
	}
}

// Claiming moves the entry's items into the bag once space is free; a
// repeat delivers nothing more.
func TestTakeMovesIntoBagOnce(t *testing.T) {
	v := newEnv(t, 4)
	v.fillBag(t, char, bag, 0, 4)
	v.completable(t, char, 500, "q_pot", "rb_pot")
	ok(t, v.submit(t, char, "s1", "q_pot"))
	id := v.claimID(t, char)
	want(t, v.take(t, char, "t0", id), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_BAG_FULL)
	v.exec(t, `UPDATE containers SET capacity = 6, version = version + 1 WHERE container_id = $1`, bag)
	ok(t, v.take(t, char, "t1", id))
	if got := v.pieces(t, char, potion, "BAG"); got != 3 {
		t.Errorf("%d potions in the bag", got)
	}
	if s := v.str(t, `SELECT state FROM pending_claims WHERE pending_claim_id = $1`, id); s != "CLAIMED" {
		t.Errorf("entry %s", s)
	}
	ok(t, v.take(t, char, "t1", id))
	want(t, v.take(t, char, "t2", id), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	if got := v.pieces(t, char, potion, "BAG"); got != 3 {
		t.Errorf("after repeats: %d potions in the bag", got)
	}
	if n := v.int(t, `SELECT count(*) FROM items WHERE location = 'PENDING_CLAIM'`); n != 0 {
		t.Errorf("%d items left in the stash", n)
	}
}

// seedClaims writes n AVAILABLE item-less entries of c (seq 1…n).
func (v *env) seedClaims(t *testing.T, c int64, n int) {
	t.Helper()
	for i := 1; i <= n; i++ {
		v.exec(t, `INSERT INTO pending_claims (pending_claim_id, character_id, seq, state, source_name_key, grants,
			created_at, updated_at) VALUES ($1, $2, $3, 'AVAILABLE', 'loc.x', '[]', $4, $4)`, int64(60_000+i), c, i, t0)
	}
}

// A full stash queues new entries as DELIVERING; they move up in order
// as entries are claimed (15 §9.1–§9.2).
func TestStashFullQueuesDelivering(t *testing.T) {
	v := newEnv(t, 4)
	v.fillBag(t, char, bag, 0, 4)
	capacity := v.rules.Capacity()
	v.seedClaims(t, char, capacity)
	v.completable(t, char, 500, "q_pot", "rb_pot")
	ok(t, v.submit(t, char, "s1", "q_pot"))
	v.completable(t, char, 501, "q_l2", "rb_pot")
	ok(t, v.submit(t, char, "s2", "q_l2"))
	if n := v.int(t, `SELECT count(*) FROM pending_claims WHERE state = 'DELIVERING'`); n != 2 {
		t.Fatalf("%d DELIVERING entries", n)
	}
	ok(t, v.take(t, char, "t1", 60_001))
	if n := v.int(t, `SELECT count(*) FROM pending_claims WHERE state = 'AVAILABLE'`); n != int64(capacity) {
		t.Errorf("%d AVAILABLE entries after one claim", n)
	}
	first := v.int(t, `SELECT min(seq) FROM pending_claims WHERE state = 'DELIVERING'`)
	if first != int64(capacity)+2 {
		t.Errorf("the later entry moved up first (DELIVERING seq %d)", first)
	}
}

// The PENDING_CLAIMS view lists the open entries with their items, the
// capacity and how many are queued.
func TestPendingClaimsView(t *testing.T) {
	v := newEnv(t, 4)
	v.fillBag(t, char, bag, 0, 4)
	v.completable(t, char, 500, "q_pot", "rb_pot")
	ok(t, v.submit(t, char, "s1", "q_pot"))
	views := reward.NewViews(assetview.New(v.f.Pool), v.f.Pool, v.deps.Rules)
	out, err := views.ReadView(context.Background(), char, acct, []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS})
	if err != nil {
		t.Fatal(err)
	}
	pc := out.GetPendingClaims()
	if pc.GetCapacity() != uint32(v.rules.Capacity()) || len(pc.GetEntries()) != 1 || pc.GetQueuedCount() != 0 {
		t.Fatalf("view %+v", pc)
	}
	e := pc.GetEntries()[0]
	if e.GetPendingClaimId() != strconv.FormatInt(v.claimID(t, char), 10) || len(e.GetItemIds()) != 1 ||
		len(e.GetGrants()) != 1 || e.GetGrants()[0].GetAmount() != 3 || e.GetExpiresAtUnixMs() != 0 {
		t.Errorf("entry %+v", e)
	}
	if len(out.GetItems())+len(out.GetStacks()) != 1 {
		t.Errorf("items %d stacks %d", len(out.GetItems()), len(out.GetStacks()))
	}
}

// 完成即交付 (总指挥 2026-12-15): the quest.instance.completed event of
// the progress commit that made a quest COMPLETABLE starts the submit at
// once, without anyone reading the quest log; the request ID comes from
// the instance, so a second trigger changes nothing.
func TestCompletionTriggersDelivery(t *testing.T) {
	v := newEnv(t, capBag)
	d, err := reward.NewDeliverer(reward.DelivererDeps{Pool: v.f.Pool, Executor: v.e, Quests: testQuests,
		Clock: clock.NewFake(t0), Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := d.Start(ctx)
	sink := d.Watch(v.events)
	v.completable(t, char, 500, "q_l", "rb_l")
	completed := telemetry.Event{Name: "quest.instance.completed", Class: telemetry.ClassBusiness,
		OccurredUnixMs: t0.UnixMilli(), Character: char, RequestID: "kill-1", RootEventID: "drop:d1:1",
		Fields: []telemetry.Field{telemetry.Int("quest_instance_id", 500), telemetry.String("quest_id", "q_l"),
			telemetry.Int("duration_ms", 1), telemetry.String("reward_bundle", "rb_l")}}
	for range 2 {
		if err := sink.Emit(completed); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	for v.str(t, `SELECT state FROM quest_instances WHERE quest_instance_id = 500`) != "COMPLETED" {
		if time.Now().After(deadline) {
			t.Fatal("completion did not deliver the reward")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	if got := v.cultivation(t, char); got != pkg(t, "QR-L").Cultivation {
		t.Errorf("cultivation %d", got)
	}
	if n := v.int(t, `SELECT count(*) FROM asset_requests WHERE request_id = $1`, reward.SubmitRequestID(500)); n != 1 {
		t.Errorf("%d submit requests under the instance's request ID", n)
	}
	if n := len(v.events.named("quest.instance.completed")); n != 2 {
		t.Errorf("the watched events were not passed on (%d)", n)
	}
}

// An automatic submit goes through no map's asset gate, so the deliverer
// hands each committed result to its hook (the world pushes the cultivation
// and refreshes the views from it); a stored result answered again, a
// refused submit and a quest with a submit NPC are not handed on.
func TestDelivererHandsCommittedResultsOn(t *testing.T) {
	v := newEnv(t, capBag)
	v.completable(t, char, 500, "q_l", "rb_l")
	v.completable(t, char, 501, "q_npc", "rb_s")
	d, err := reward.NewDeliverer(reward.DelivererDeps{Pool: v.f.Pool, Executor: v.e, Quests: testQuests,
		Clock: clock.NewFake(t0), Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	type handed struct {
		c   int64
		res *pb.AssetCommandResult
	}
	var got []handed
	d.OnCommitted(func(c int64, res *pb.AssetCommandResult) { got = append(got, handed{c, res}) })
	for range 2 {
		if err := d.Deliver(context.Background(), char, acct); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 1 || got[0].c != char || got[0].res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS ||
		got[0].res.GetRequestId() != reward.SubmitRequestID(500) || got[0].res.GetRootEventId() == "" {
		t.Fatalf("handed on %+v, want the one committed submit of instance 500", got)
	}
	var cult int64
	for _, g := range got[0].res.GetGrants() {
		if g.GetNameKey() == port.CultivationGrantKey {
			cult += g.GetAmount()
		}
	}
	if cult != pkg(t, "QR-L").Cultivation {
		t.Errorf("handed-on cultivation %d", cult)
	}
}

// Quests without a submit NPC are delivered on completion; quests with one
// wait for the player.
func TestDelivererSubmitsNPCLessQuests(t *testing.T) {
	v := newEnv(t, capBag)
	v.completable(t, char, 500, "q_l", "rb_l")
	v.completable(t, char, 501, "q_npc", "rb_s")
	d, err := reward.NewDeliverer(reward.DelivererDeps{Pool: v.f.Pool, Executor: v.e, Quests: testQuests,
		Clock: clock.NewFake(t0), Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Deliver(context.Background(), char, acct); err != nil {
		t.Fatal(err)
	}
	if err := d.Deliver(context.Background(), char, acct); err != nil {
		t.Fatal(err)
	}
	if s := v.str(t, `SELECT state FROM quest_instances WHERE quest_instance_id = 500`); s != "COMPLETED" {
		t.Errorf("NPC-less quest %s", s)
	}
	if s := v.str(t, `SELECT state FROM quest_instances WHERE quest_instance_id = 501`); s != "COMPLETABLE" {
		t.Errorf("NPC quest %s", s)
	}
	if got := v.cultivation(t, char); got != pkg(t, "QR-L").Cultivation {
		t.Errorf("cultivation %d", got)
	}
}

// Claim-all with an empty stash is a no-op success, not BAG_FULL: nothing
// was refused for lack of space (总指挥 2026-12-26; 05_technology/02 §邮件
// 与暂存只规定放不下的条目保留，空暂存没有可拒绝的条目).
func TestTakeAllOnEmptyStashSucceeds(t *testing.T) {
	v := newEnv(t, 4)
	r := v.take(t, char, "t-empty")
	want(t, r, pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if r.GetViews() == nil {
		t.Errorf("no views on the empty claim-all")
	}
	ok(t, v.take(t, char, "t-empty"))
}
