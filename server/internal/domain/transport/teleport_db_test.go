package transport_test

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/domain/transport"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

const (
	success  = pb.AssetResult_ASSET_RESULT_SUCCESS
	rejected = pb.AssetResult_ASSET_RESULT_REJECTED
)

// expectUnchanged checks that nothing of a refused teleport stayed: the
// balance, the stored map and no relocation row.
func (v *env) expectUnchanged(t *testing.T, balance int64) {
	t.Helper()
	if got := v.balance(t); got != balance {
		t.Errorf("balance %d, want %d", got, balance)
	}
	if st := v.state(t); st.Map != "city" || st.PosXMM != 100 {
		t.Errorf("state %+v, want still in the city", st)
	}
	if n := v.count(t, `SELECT count(*) FROM character_relocations WHERE character_id = $1`, char); n != 0 {
		t.Errorf("relocation rows %d, want 0", n)
	}
	if n := v.count(t, `SELECT count(*) FROM wallet_entries WHERE business_type = 'TELEPORT'`); n != 0 {
		t.Errorf("teleport wallet entries %d, want 0", n)
	}
	if evs := v.events.named(transport.EventTripCompleted); len(evs) != 0 {
		t.Errorf("%d trip events for a refused teleport, want 0", len(evs))
	}
}

// expectTrip checks the one transport.trip.completed of a committed
// teleport (ISS-280④): its fields, and that the registry accepts it.
func (v *env) expectTrip(t *testing.T, req, route, from, to string, fee int64, risk string) {
	t.Helper()
	evs := v.events.named(transport.EventTripCompleted)
	if len(evs) != 1 {
		t.Fatalf("%d trip events, want 1", len(evs))
	}
	ev := evs[0]
	want := map[string]any{"route_id": route, "from_map": from, "to_map": to, "fee": fee, "risk_id": risk, "request_id": req}
	for k, w := range want {
		f, ok := field(ev, k)
		if !ok || (f.Str != w && f.Int != w) {
			t.Errorf("field %s = %+v (%v), want %v", k, f, ok, w)
		}
	}
	if _, ok := field(ev, "compensated"); ok {
		t.Errorf("compensated set on a forward trip")
	}
	if ev.RequestID != req || ev.Character != char || len(v.events.refused) != 0 {
		t.Errorf("event envelope %+v, registry refusals %v", ev, v.events.refused)
	}
}

// NS-05: a destination whose camp waystone the character has not
// activated is refused before any fee.
func TestTeleportNotDiscovered(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	res := v.run(t, teleport("t1", "to_kunlun", 200), nil)
	if res.GetResult() != rejected || res.GetErrorCode() != pb.ErrorCode_ERROR_CODE_TELEPORT_NOT_DISCOVERED {
		t.Fatalf("result %v %v, want REJECTED TELEPORT_NOT_DISCOVERED", res.GetResult(), res.GetErrorCode())
	}
	v.expectUnchanged(t, 1000)
}

// NS-06: the fee and the character's map and landing point commit in one
// transaction; the landing is the route's spawn point on the destination.
func TestTeleportCommitsFeeAndPosition(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	v.activate(t, "lm_kunlun", "w05")
	res := v.run(t, teleport("t1", "to_kunlun", 200), nil)
	if res.GetResult() != success {
		t.Fatalf("result %v %v, want SUCCESS", res.GetResult(), res.GetErrorCode())
	}
	if got := v.balance(t); got != 800 {
		t.Errorf("balance %d, want 1000 − ceil(50×√16) = 800", got)
	}
	if st := v.state(t); st.Map != "w05" || st.PosXMM != 7000 || st.PosYMM != 8000 || st.HP != 900 {
		t.Errorf("state %+v, want w05 at the spawn point (7000, 8000)", st)
	}
	if n := v.count(t, `SELECT count(*) FROM character_relocations WHERE character_id = $1 AND request_id = 't1'
		AND reason = 'TELEPORT' AND from_map_id = 'city' AND to_map_id = 'w05'`, char); n != 1 {
		t.Errorf("relocation rows %d, want 1", n)
	}
	// ISS-280③: the fee is a SINK / SERVICE_FEE entry.
	if n := v.count(t, `SELECT count(*) FROM wallet_entries WHERE business_type = 'TELEPORT' AND business_id = 't1'
		AND direction = 'DEBIT' AND amount = 200 AND request_id = 't1' AND source_class = 'SINK'
		AND sink_subclass = 'SERVICE_FEE'`); n != 1 {
		t.Errorf("teleport SINK/SERVICE_FEE debit entries %d, want 1", n)
	}
	v.expectTrip(t, "t1", "to_kunlun", "city", "w05", 200, "field")
	ws := res.GetViews().GetWallets()
	if len(ws) != 1 || ws[0].GetCurrencyId() != stone || ws[0].GetBalance() != 800 {
		t.Errorf("result wallet views %v, want spirit_stone 800", ws)
	}
	// P2-B11b: the fee is the result's cost line (currencies row name key
	// and currency_id).
	want := &pb.RewardGrant{NameKey: "loc.eco.currency.spirit_stone", RefId: "SPIRIT_STONE", Amount: 200}
	if cs := res.GetCosts(); len(cs) != 1 || !proto.Equal(cs[0], want) {
		t.Errorf("costs %v, want %v", cs, want)
	}
	// P2-C12b: the fee's ledger row is the result's wallet entry.
	if es := res.GetViews().GetWalletEntries(); len(es) != 1 || es[0].GetAmount() != 200 ||
		es[0].GetReason() != pb.WalletEntryReason_WALLET_ENTRY_REASON_TELEPORT_FEE ||
		es[0].GetDirection() != pb.WalletDirection_WALLET_DIRECTION_LOSS || es[0].GetBalanceAfter() != 800 {
		t.Errorf("wallet_entries %v, want the 200 teleport fee", es)
	}
}

// NS-13: from any camp back to the city the fee is ceil(50 × 1) = 50,
// whatever the region or the character's realm.
func TestTeleportBackToCityFixedLowestFee(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		from  port.MapID
		route string
	}{{"w01", "qq_city"}, {"w05", "kl_city"}} {
		v := newEnv(t, 500)
		v.place(t, c.from)
		res := v.run(t, teleport("t-"+c.route, c.route, 50), nil)
		if res.GetResult() != success || v.balance(t) != 450 {
			t.Errorf("%s: %v %v balance %d, want SUCCESS and 450", c.route, res.GetResult(), res.GetErrorCode(), v.balance(t))
		}
		// 山海城默认可达: no waystone was activated.
		if st := v.state(t); st.Map != "city" || st.PosXMM != 3000 {
			t.Errorf("%s: state %+v, want the city spawn point", c.route, st)
		}
	}
}

// A balance short of the fee, counting the other in-flight commands'
// reservations, is refused and changes nothing.
func TestTeleportInsufficientFunds(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 150)
	v.activate(t, "lm_kunlun", "w05")
	res := v.run(t, teleport("t1", "to_kunlun", 200), nil)
	if res.GetResult() != rejected || res.GetErrorCode() != pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT {
		t.Fatalf("result %v %v, want REJECTED WALLET_INSUFFICIENT", res.GetResult(), res.GetErrorCode())
	}
	v.expectUnchanged(t, 150)
	v.fund(t, 100) // 250 now, 60 held by another command
	res = v.run(t, teleport("t2", "to_kunlun", 200), map[string]int64{stone: 60})
	if res.GetErrorCode() != pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT {
		t.Errorf("reserved: %v %v, want WALLET_INSUFFICIENT", res.GetResult(), res.GetErrorCode())
	}
	v.expectUnchanged(t, 250)
}

// A stale confirmation (price or currency not the server's) is refused.
func TestTeleportPriceChanged(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	v.activate(t, "lm_qingqiu", "w01")
	other := teleport("t2", "to_qingqiu", 50)
	other.GetTeleport().CurrencyId = "xuan_jade"
	for _, c := range []*pb.AssetCommand{teleport("t1", "to_qingqiu", 49), other} {
		res := v.run(t, c, nil)
		if res.GetResult() != rejected || res.GetErrorCode() != pb.ErrorCode_ERROR_CODE_TELEPORT_PRICE_CHANGED {
			t.Errorf("%s: %v %v, want REJECTED TELEPORT_PRICE_CHANGED", c.GetRequestId(), res.GetResult(), res.GetErrorCode())
		}
	}
	v.expectUnchanged(t, 1000)
}

// A transaction that fails at the commit charges nothing and moves
// nothing; the client may retry.
func TestTeleportFailedTransactionChargesNothing(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	v.activate(t, "lm_kunlun", "w05")
	v.failAt = true
	res := v.run(t, teleport("t1", "to_kunlun", 200), nil)
	if res.GetResult() == success {
		t.Fatalf("result SUCCESS on a failed commit")
	}
	v.expectUnchanged(t, 1000)
	v.failAt = false
	if res := v.run(t, teleport("t1", "to_kunlun", 200), nil); res.GetResult() != success {
		t.Errorf("retry after the failure: %v %v", res.GetResult(), res.GetErrorCode())
	}
}

// After a success the same request_id returns the same destination and
// charges nothing more.
func TestTeleportRetryIdempotent(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	v.activate(t, "lm_kunlun", "w05")
	first := v.run(t, teleport("t1", "to_kunlun", 200), nil)
	again := v.run(t, teleport("t1", "to_kunlun", 200), nil)
	if first.GetResult() != success || again.GetResult() != success {
		t.Fatalf("results %v, %v", first.GetResult(), again.GetResult())
	}
	if v.balance(t) != 800 {
		t.Errorf("balance %d after a retry, want 800", v.balance(t))
	}
	if n := v.count(t, `SELECT count(*) FROM wallet_entries WHERE business_type = 'TELEPORT'`); n != 1 {
		t.Errorf("teleport entries %d, want 1", n)
	}
	if st := v.state(t); st.Map != "w05" {
		t.Errorf("state %+v, want w05", st)
	}
	if evs := v.events.named(transport.EventTripCompleted); len(evs) != 1 {
		t.Errorf("%d trip events after a replay, want 1", len(evs))
	}
}

// An unknown route is a malformed command.
func TestTeleportUnknownRoute(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	res := v.run(t, teleport("t1", "nowhere", 50), nil)
	if res.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_FINAL || res.GetErrorCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Errorf("result %v %v, want FAILED_FINAL INVALID_ARGUMENT", res.GetResult(), res.GetErrorCode())
	}
	v.expectUnchanged(t, 1000)
}

// ISS-281: the server lists every route_ids candidate and only marks the
// undiscovered ones; whether to show them is the client's choice.
func TestDestinationsKeepUndiscoveredRoutes(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	got, err := transport.NewLister(v.routes, v.f.Pool).Destinations(context.Background(), char, "svc_city_tp")
	if err != nil || len(got) != 2 {
		t.Fatalf("destinations %v %v, want both routes with nothing activated", got, err)
	}
	for i, want := range []string{"to_kunlun", "to_qingqiu"} {
		d := got[i]
		if d.GetDestinationId() != want || d.GetDiscovered() ||
			d.GetBlockReason() != pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NOT_DISCOVERED {
			t.Errorf("entry %d = %v, want %s listed undiscovered", i, d, want)
		}
	}
}

// TestDestinations: the destination list of a transport service lists the routes its route_ids
// name, in that order (ISS-280⑤; never every route leaving the map), with
// the server's fee, currency, region, risk and discovery.
func TestDestinations(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 0)
	l := transport.NewLister(v.routes, v.f.Pool)
	ctx := context.Background()
	if only, err := l.Destinations(ctx, char, "svc_city_kunlun"); err != nil || len(only) != 1 ||
		only[0].GetDestinationId() != "to_kunlun" {
		t.Errorf("service with one route: %v %v, want only to_kunlun", only, err)
	}
	if _, err := l.Destinations(ctx, char, "svc_none"); err == nil {
		t.Error("unknown transport service listed")
	}
	got, err := l.Destinations(ctx, char, "svc_city_tp")
	if err != nil || len(got) != 2 {
		t.Fatalf("destinations %v %v", got, err)
	}
	kl := got[0]
	if kl.GetDestinationId() != "to_kunlun" || kl.GetNameKey() != "loc.npc.route.to_kunlun" || kl.GetRegionId() != "kunlun" ||
		kl.GetDiscovered() || kl.GetCost() != 200 || kl.GetCurrencyId() != stone || kl.GetRiskId() != "field" ||
		kl.GetBlockReason() != pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NOT_DISCOVERED {
		t.Errorf("to_kunlun undiscovered: %v", kl)
	}
	v.activate(t, "lm_kunlun", "w05")
	got, err = l.Destinations(ctx, char, "svc_city_tp")
	if err != nil || !got[0].GetDiscovered() || got[0].GetBlockReason() != pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NONE ||
		got[1].GetDestinationId() != "to_qingqiu" || got[1].GetCost() != 50 || got[1].GetDiscovered() {
		t.Errorf("after activation: %v %v", got, err)
	}
	back, err := l.Destinations(ctx, char, "svc_kl_tp")
	if err != nil || len(back) != 1 || !back[0].GetDiscovered() || back[0].GetCost() != 50 || back[0].GetRiskId() != "safe" {
		t.Errorf("from w05: %v %v", back, err)
	}
}

// DEC-173 程鹤传送：目的地未开放的路线（npc/transport.open: false，占位开关）在扣费前拒绝，回
// TELEPORT_NOT_OPEN，余额、位置不变；目的地列表照列这条路线，标 NOT_OPEN（先于未发现）。
func TestTeleportRouteNotOpen(t *testing.T) {
	t.Parallel()
	v := newEnv(t, 1000)
	res := v.run(t, teleport("t1", "shut_qingqiu", 50), nil)
	if res.GetResult() != rejected || res.GetErrorCode() != pb.ErrorCode_ERROR_CODE_TELEPORT_NOT_OPEN {
		t.Fatalf("result %v %v, want REJECTED TELEPORT_NOT_OPEN", res.GetResult(), res.GetErrorCode())
	}
	v.expectUnchanged(t, 1000)
	got, err := transport.NewLister(v.routes, v.f.Pool).Destinations(context.Background(), char, "svc_city_shut")
	if err != nil || len(got) != 2 {
		t.Fatalf("destinations %v %v", got, err)
	}
	if got[0].GetDestinationId() != "shut_qingqiu" || got[0].GetBlockReason() != pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NOT_OPEN {
		t.Errorf("closed route listed as %v, want NOT_OPEN", got[0])
	}
	if got[1].GetBlockReason() != pb.TeleportBlockReason_TELEPORT_BLOCK_REASON_NOT_DISCOVERED {
		t.Errorf("open undiscovered route listed as %v", got[1])
	}
}
