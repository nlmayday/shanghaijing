package gmgrant_test

import (
	"context"
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/eligibility"
	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

// TR-32 (test-range.md §3, P1-D16): the only assets a test range
// character can get are GM test grants (a range scene itself creates no
// asset, world TestRangeReachesNoAssetPort). Every granted instance is
// test-marked in the database, and each exit refuses it: the
// player-to-player entries (market list and buy, trade, mail) through
// asset/eligibility with the account mark read from accountdb, and a merge
// into a formal stack of the same template. The NPC sale of a test-marked
// instance is shop TestSellRefusals; a test-source credit into a formal
// wallet is wallet TestLedgerRejectionsLeaveNoTrace ("gm into live").

type grantedRow struct {
	id, version, amount int64
	template, source    string
	marked              bool
}

func (v *env) granted(t *testing.T) []grantedRow {
	t.Helper()
	rows, err := v.f.Pool.Query(context.Background(), `SELECT item_id, version, amount, template_id, source_class,
		test_marked FROM items WHERE owner_character_id = $1 AND source_class <> 'NATURAL' ORDER BY item_id`, char)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []grantedRow
	for rows.Next() {
		var r grantedRow
		if err := rows.Scan(&r.id, &r.version, &r.amount, &r.template, &r.source, &r.marked); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

var transferEntries = []eligibility.Entry{eligibility.EntryMarketList, eligibility.EntryMarketBuy,
	eligibility.EntryTradeOffer, eligibility.EntryMailAttachment}

// Every granted instance is TEST and test-marked; every player-to-player
// entry refuses it for the owner's test mark, and for the instance's own
// source even if the owner were judged a formal account; a counterparty of
// a test account is refused.
func TestTR32GrantedAssetsRefusedAtTransferEntries(t *testing.T) {
	v := newEnv(t, true, 20)
	want(t, v.grant(t, mixed("tr32")), pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	rows := v.granted(t)
	if len(rows) != 8 {
		t.Fatalf("%d granted instances, want 8", len(rows))
	}
	test, err := accountdb.New(v.f.Pool).IsTestAccount(context.Background(), acct)
	if err != nil || !test {
		t.Fatalf("account test mark %v %v", test, err)
	}
	for _, r := range rows {
		if r.source != "TEST" || !r.marked {
			t.Fatalf("instance %d: source %s marked %v", r.id, r.source, r.marked)
		}
		src := pb.SourceClass(pb.SourceClass_value["SOURCE_CLASS_"+r.source])
		for _, e := range transferEntries {
			if got := eligibility.Transfer(e, eligibility.Instance{OwnerIsTest: test, Source: src}); got != eligibility.ReasonTestAccount {
				t.Errorf("instance %d entry %d: %v, want TEST_ACCOUNT", r.id, e, got)
			}
			if got := eligibility.Transfer(e, eligibility.Instance{Source: src}); got != eligibility.ReasonTestAsset ||
				got.Code() != pb.ErrorCode_ERROR_CODE_TEST_ASSET {
				t.Errorf("instance %d entry %d with a formal owner: %v, want TEST_ASSET", r.id, e, got)
			}
		}
	}
	if eligibility.Counterparty(test, false) != eligibility.ReasonTestAccount {
		t.Error("a formal counterparty of a test account allowed")
	}
}

// A granted pile never merges into a formal pile of the same template:
// the stack primitive every merge uses refuses the different source class
// and both piles stay as they were.
func TestTR32GrantedStackNeverMergesIntoFormal(t *testing.T) {
	v := newEnv(t, true, 20)
	want(t, v.grant(t, &pb.GrantTestItemsRequest{CharacterId: "11", RequestId: "tr32-m",
		Stacks: []*pb.GrantStackSpec{{TemplateId: "mat_a", Amount: 5}}}), pb.AssetResult_ASSET_RESULT_SUCCESS,
		pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	v.natural(t, 9001, 19)
	rows := v.granted(t)
	if len(rows) != 1 || rows[0].template != "mat_a" {
		t.Fatalf("granted %+v", rows)
	}
	g := rows[0]
	ctx := context.Background()
	txn, err := v.f.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = txn.Rollback(ctx) }()
	op := &instance.Op{RequestID: "tr32-merge", RootEventID: "cmd:tr32-merge", BusinessType: "STACK_MERGE",
		BusinessID: "tr32-merge", ConfigHash: "cfg-1", Character: char, Account: acct, Now: t0, IDs: id.NewSequence(80000)}
	for _, c := range []struct {
		name               string
		src, srcV, dst, dV int64
	}{{"test into formal", g.id, g.version, 9001, 0}, {"formal into test", 9001, 0, g.id, g.version}} {
		if _, _, err := instance.Merge(ctx, itemdb.New(txn), op, c.src, c.srcV, c.dst, c.dV, 1, 999); !errors.Is(err, instance.ErrStackMismatch) {
			t.Errorf("%s: %v, want ErrStackMismatch", c.name, err)
		}
	}
	_ = txn.Rollback(ctx)
	if n := v.int(t, `SELECT amount FROM items WHERE item_id = 9001`); n != 1 {
		t.Errorf("formal pile %d", n)
	}
	if n := v.int(t, `SELECT amount FROM items WHERE item_id = $1 AND test_marked`, g.id); n != 5 {
		t.Errorf("granted pile %d", n)
	}
}
