package assets

import (
	"errors"
	"slices"
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

const (
	charA = port.CharacterID(11)
	connA = port.ConnID("c-1")
	connB = port.ConnID("c-2")
)

// fakeKernel records requests; tests answer them by calling the done funcs.
type fakeKernel struct {
	mu    sync.Mutex
	subs  []call
	views []call
	busy  error
}

type call struct {
	req  port.AssetRequest
	done func(port.AssetReply)
}

func (k *fakeKernel) SubmitAsset(req port.AssetRequest, done func(port.AssetReply)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.busy != nil {
		return k.busy
	}
	k.subs = append(k.subs, call{req, done})
	return nil
}

func (k *fakeKernel) LoadAssetView(req port.AssetRequest, done func(port.AssetReply)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.busy != nil {
		return k.busy
	}
	k.views = append(k.views, call{req, done})
	return nil
}

func (k *fakeKernel) sub(i int) call {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.subs[i]
}

type fakeDownlink struct {
	mu  sync.Mutex
	out map[port.ConnID][]*pb.Envelope
}

func (d *fakeDownlink) Send(c port.ConnID, o port.Outbound) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.out[c] = append(d.out[c], o.Envelope)
	return nil
}

func (d *fakeDownlink) Disconnect(port.ConnID, pb.ErrorCode, string) {}

// take returns and forgets what conn received.
func (d *fakeDownlink) take(c port.ConnID) []*pb.Envelope {
	d.mu.Lock()
	defer d.mu.Unlock()
	got := d.out[c]
	delete(d.out, c)
	return got
}

type fx struct {
	g *Gate
	k *fakeKernel
	d *fakeDownlink
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{k: &fakeKernel{}, d: &fakeDownlink{out: map[port.ConnID][]*pb.Envelope{}}}
	g, err := New(Config{Kernel: f.k, Downlink: f.d})
	if err != nil {
		t.Fatal(err)
	}
	f.g = g
	return f
}

func assetCmd(req string, op pb.AssetOperation, targets ...string) *port.Command {
	c := &pb.AssetCommand{RequestId: req, Operation: op, TargetIds: targets}
	return &port.Command{Character: charA, Conn: connA, Envelope: &pb.Envelope{RequestId: req,
		Payload: &pb.Envelope_AssetCommand{AssetCommand: c}}}
}

func buy(req string, price int64) *port.Command {
	c := assetCmd(req, pb.AssetOperation_ASSET_OPERATION_SHOP_BUY)
	c.Envelope.GetAssetCommand().Body = &pb.AssetCommand_ShopBuy{ShopBuy: &pb.ShopBuy{ShopId: "s", OfferId: "o",
		Quantity: 1, ExpectedPrice: price, CurrencyId: "spirit_stone"}}
	return c
}

func query(req string) *port.Command {
	return &port.Command{Character: charA, Conn: connA, Envelope: &pb.Envelope{RequestId: "q-" + req,
		Payload: &pb.Envelope_AssetResultQuery{AssetResultQuery: &pb.AssetResultQuery{RequestId: req}}}}
}

func viewReq(conn port.ConnID) *port.Command {
	return &port.Command{Character: charA, Conn: conn, Envelope: &pb.Envelope{RequestId: "v-1",
		Payload: &pb.Envelope_AssetViewRequest{AssetViewRequest: &pb.AssetViewRequest{}}}}
}

func result(req string, r pb.AssetResult, code pb.ErrorCode) port.AssetReply {
	res := &pb.AssetCommandResult{RequestId: req, Result: r, ErrorCode: code}
	if r != pb.AssetResult_ASSET_RESULT_UNKNOWN {
		res.Views = &pb.AssetViewSync{PendingCleared: []string{req}}
	}
	return port.AssetReply{Result: res}
}

const (
	opMove = pb.AssetOperation_ASSET_OPERATION_ITEM_MOVE
	ok     = pb.AssetResult_ASSET_RESULT_SUCCESS
)

// P2-B04 测试先行：循环受理命令后立即返回“处理中”，事务在循环外提交，结果投回循环.
func TestAcceptRepliesPendingAtOnceAndResultComesBackOnTheLoop(t *testing.T) {
	f := newFx(t)
	if !f.g.Handle(7, assetCmd("r-1", opMove, "101")) {
		t.Fatal("asset command not handled")
	}
	got := f.d.take(connA)
	if len(got) != 1 || got[0].GetRequestId() != "r-1" || got[0].GetServerTick() != 7 {
		t.Fatalf("accept reply %v", got)
	}
	v := got[0].GetAssetViewSync()
	if v == nil || v.GetFull() || len(v.GetPending()) != 1 || v.GetPending()[0].GetRequestId() != "r-1" ||
		!slices.Equal(v.GetPending()[0].GetTargetIds(), []string{"101"}) || v.GetPending()[0].GetOperation() != opMove {
		t.Fatalf("pending reply %v", v)
	}
	if len(f.k.subs) != 1 || f.k.sub(0).req.Command.GetRequestId() != "r-1" || f.k.sub(0).req.Tick != 7 {
		t.Fatalf("kernel got %+v", f.k.subs)
	}
	f.k.sub(0).done(result("r-1", ok, 0)) // on a kernel goroutine in production
	if len(f.d.take(connA)) != 0 {
		t.Fatal("result sent off the loop")
	}
	f.g.Drain(8)
	got = f.d.take(connA)
	if len(got) != 1 || got[0].GetAssetCommandResult().GetResult() != ok || got[0].GetRequestId() != "r-1" {
		t.Fatalf("result %v", got)
	}
	if f.g.PendingCount(charA) != 0 {
		t.Errorf("pending left after SUCCESS")
	}
}

// P2-B10：回购在飞行期间预留回购价；回购命令带币种，未填时按灵石（ShopBuyback.currency_id）。
func TestBuybackReservesItsPrice(t *testing.T) {
	cases := []struct {
		b        *pb.ShopBuyback
		currency string
		amount   int64
	}{
		{&pb.ShopBuyback{BuybackEntryId: "9", ExpectedPrice: 30, CurrencyId: "spirit_stone"}, "spirit_stone", 30},
		{&pb.ShopBuyback{BuybackEntryId: "9", ExpectedPrice: 30}, "spirit_stone", 30},
		{&pb.ShopBuyback{BuybackEntryId: "9"}, "", 0},
	}
	for _, c := range cases {
		cur, n := debit(&pb.AssetCommand{Body: &pb.AssetCommand_ShopBuyback{ShopBuyback: c.b}})
		if cur != c.currency || n != c.amount {
			t.Errorf("%v: debit %q %d, want %q %d", c.b, cur, n, c.currency, c.amount)
		}
	}
}

// P2-B04 测试先行：数据库明确拒绝：循环清除待处理标记与预留，返回 REJECTED 或 FAILED_FINAL.
func TestRejectionClearsPendingAndReservation(t *testing.T) {
	for _, r := range []pb.AssetResult{pb.AssetResult_ASSET_RESULT_REJECTED, pb.AssetResult_ASSET_RESULT_FAILED_FINAL} {
		f := newFx(t)
		f.g.Handle(1, buy("b-1", 40))
		f.g.Handle(1, assetCmd("m-1", opMove, "101"))
		if res := f.g.Reserved(charA); res["spirit_stone"] != 40 {
			t.Fatalf("reserved %v", res)
		}
		f.k.sub(0).done(result("b-1", r, pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT))
		f.k.sub(1).done(result("m-1", r, pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION))
		f.g.Drain(2)
		if f.g.PendingCount(charA) != 0 || len(f.g.Reserved(charA)) != 0 {
			t.Errorf("%s: pending %d reserved %v", r, f.g.PendingCount(charA), f.g.Reserved(charA))
		}
		f.d.take(connA)
		f.g.Handle(3, assetCmd("m-2", opMove, "101"))
		if got := f.d.take(connA); len(got) != 1 || got[0].GetAssetViewSync() == nil {
			t.Errorf("%s: target still blocked after the rejection: %v", r, got)
		}
	}
}

// P2-B04 测试先行：数据库超时：循环保持待处理，按 request_id 查询后再定；仍未知时返回 UNKNOWN.
func TestUnknownKeepsPendingUntilAQueryFindsTheResult(t *testing.T) {
	f := newFx(t)
	f.g.Handle(1, assetCmd("r-1", opMove, "101"))
	f.k.sub(0).done(result("r-1", pb.AssetResult_ASSET_RESULT_UNKNOWN, pb.ErrorCode_ERROR_CODE_TIMEOUT))
	f.g.Drain(2)
	got := f.d.take(connA)
	if len(got) != 2 || got[1].GetAssetCommandResult().GetResult() != pb.AssetResult_ASSET_RESULT_UNKNOWN {
		t.Fatalf("unknown result %v", got)
	}
	if f.g.PendingCount(charA) != 1 {
		t.Fatal("UNKNOWN cleared the pending mark")
	}
	f.g.Handle(3, assetCmd("r-2", opMove, "101"))
	if s := f.k.sub(1); s.req.Refused != pb.ErrorCode_ERROR_CODE_ASSET_PENDING {
		t.Fatalf("target of an unknown command reused: %+v", s.req)
	}
	f.g.Handle(4, query("r-1"))
	q := f.k.sub(2)
	if q.req.Query.GetRequestId() != "r-1" {
		t.Fatalf("query not forwarded: %+v", q.req)
	}
	q.done(port.AssetReply{QueryReply: &pb.AssetResultQueryReply{RequestId: "r-1",
		Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND, Result: result("r-1", ok, 0).Result}})
	f.g.Drain(5)
	if got := f.d.take(connA); len(got) != 1 || got[0].GetAssetResultQueryReply().GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND {
		t.Fatalf("query reply %v", got)
	}
	if f.g.PendingCount(charA) != 0 {
		t.Error("pending kept after the query found the result")
	}
}

// An UNKNOWN command the database never committed (NOT_FOUND once the
// kernel finished it) is no longer pending: the mark is cleared explicitly.
func TestUnknownNotFoundClearsPending(t *testing.T) {
	f := newFx(t)
	f.g.Handle(1, assetCmd("r-1", opMove, "101"))
	f.k.sub(0).done(result("r-1", pb.AssetResult_ASSET_RESULT_UNKNOWN, pb.ErrorCode_ERROR_CODE_TIMEOUT))
	f.g.Drain(2)
	f.d.take(connA)
	f.g.Handle(3, query("r-1"))
	f.k.sub(1).done(port.AssetReply{QueryReply: &pb.AssetResultQueryReply{RequestId: "r-1",
		Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND, ErrorCode: pb.ErrorCode_ERROR_CODE_ASSET_REQUEST_UNKNOWN}})
	f.g.Drain(4)
	got := f.d.take(connA)
	if f.g.PendingCount(charA) != 0 || len(got) != 2 || !slices.Contains(got[1].GetAssetViewSync().GetPendingCleared(), "r-1") {
		t.Errorf("pending %d, sent %v", f.g.PendingCount(charA), got)
	}
}

// P2-B04 测试先行：待处理期间被标记的实例不能被别的命令使用；被预留的余额不能被别的命令动用.
func TestMarkedTargetsAndReservedAmountsAreHeld(t *testing.T) {
	f := newFx(t)
	f.g.Handle(1, assetCmd("m-1", opMove, "101", "102"))
	f.g.Handle(1, buy("b-1", 40))
	f.d.take(connA)
	f.g.Handle(2, assetCmd("m-2", opMove, "102"))
	if s := f.k.sub(2); s.req.Refused != pb.ErrorCode_ERROR_CODE_ASSET_PENDING || s.req.Command.GetRequestId() != "m-2" {
		t.Fatalf("second command on a marked instance: %+v", s.req)
	}
	f.k.sub(2).done(result("m-2", pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_ASSET_PENDING))
	f.g.Drain(2)
	got := f.d.take(connA)
	if len(got) != 1 || got[0].GetAssetCommandResult().GetErrorCode() != pb.ErrorCode_ERROR_CODE_ASSET_PENDING ||
		!slices.Contains(got[0].GetAssetCommandResult().GetViews().GetPendingCleared(), "m-2") {
		t.Fatalf("refusal of a marked instance: %v", got)
	}
	if f.g.PendingCount(charA) != 2 {
		t.Errorf("refusal changed the other commands' marks: %d pending", f.g.PendingCount(charA))
	}
	f.g.Handle(3, buy("b-2", 25))
	if n := len(f.k.subs); n != 4 {
		t.Fatalf("kernel got %d requests, want 4", n)
	}
	if res := f.k.sub(3).req.Reserved; res["spirit_stone"] != 40 {
		t.Errorf("second debit carries reserved %v, want the first's 40", res)
	}
	if res := f.g.Reserved(charA); res["spirit_stone"] != 65 {
		t.Errorf("reserved %v, want 65", res)
	}
}

// A repeated request_id while it is pending answers the pending state
// again, without a second submission (§1.1 命令投递).
func TestRepeatedPendingRequestIsNotResubmitted(t *testing.T) {
	f := newFx(t)
	f.g.Handle(1, assetCmd("r-1", opMove, "101"))
	f.g.Handle(2, assetCmd("r-1", opMove, "101"))
	if len(f.k.subs) != 1 {
		t.Fatalf("resubmitted: %d", len(f.k.subs))
	}
	if got := f.d.take(connA); len(got) != 2 || len(got[1].GetAssetViewSync().GetPending()) != 1 {
		t.Errorf("repeat answer %v", got)
	}
}

// P2-B04 测试先行：数据库不可用：资产命令明确失败（提交队列满或数据库失败都有终态结果），循环不阻塞.
func TestKernelUnavailableFailsTheCommandExplicitly(t *testing.T) {
	f := newFx(t)
	f.k.busy = port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_BUSY, "commit queue full")
	f.g.Handle(1, buy("b-1", 10))
	got := f.d.take(connA)
	r := got[0].GetAssetCommandResult()
	if len(got) != 1 || r.GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_RETRYABLE || r.GetErrorCode() != pb.ErrorCode_ERROR_CODE_WORLD_BUSY ||
		!slices.Contains(r.GetViews().GetPendingCleared(), "b-1") {
		t.Fatalf("busy kernel: %v", got)
	}
	if f.g.PendingCount(charA) != 0 || len(f.g.Reserved(charA)) != 0 {
		t.Error("refused command left a mark or a reservation")
	}
}

// P2-B04 测试先行：重连：客户端拿到完整资产视图与所有仍在处理中的命令列表（FR-NET-002）.
func TestViewCarriesEveryPendingCommand(t *testing.T) {
	f := newFx(t)
	f.g.Handle(1, assetCmd("m-1", opMove, "101"))
	f.g.Handle(1, buy("b-1", 40))
	f.g.Handle(2, viewReq(connB)) // the reconnected connection
	if len(f.k.views) != 1 {
		t.Fatal("view not loaded from the kernel")
	}
	f.k.views[0].done(port.AssetReply{View: &pb.AssetViewSync{Full: true,
		KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS, pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS},
		Stacks:        []*pb.StackView{{StackId: "101"}, {StackId: "103"}},
		Wallets:       []*pb.WalletView{{CurrencyId: "spirit_stone", Balance: 100}}}})
	f.g.Drain(3)
	got := f.d.take(connB)
	if len(got) != 1 || got[0].GetRequestId() != "v-1" {
		t.Fatalf("view reply %v", got)
	}
	v := got[0].GetAssetViewSync()
	var ids []string
	for _, p := range v.GetPending() {
		ids = append(ids, p.GetRequestId())
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"b-1", "m-1"}) || !slices.Contains(v.GetKindsIncluded(), pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_MARKS) {
		t.Errorf("pending marks %v kinds %v", ids, v.GetKindsIncluded())
	}
	if v.GetStacks()[0].GetPendingRequestId() != "m-1" || v.GetStacks()[1].GetPendingRequestId() != "" ||
		v.GetWallets()[0].GetReserved() != 40 {
		t.Errorf("overlay: stacks %v wallets %v", v.GetStacks(), v.GetWallets())
	}
	// Results now go to the new connection.
	f.k.sub(0).done(result("m-1", ok, 0))
	f.g.Drain(4)
	if len(f.d.take(connB)) != 1 {
		t.Error("result not sent to the current connection")
	}
}

// P2-B04 测试先行：资产事务提交前杀掉循环：重启后待处理全部作废（新循环没有标记），视图从数据库加载.
func TestForgetDropsPendingAndLateRepliesAreHarmless(t *testing.T) {
	f := newFx(t)
	f.g.Handle(1, assetCmd("r-1", opMove, "101"))
	f.d.take(connA)
	f.g.Forget(charA)
	if f.g.PendingCount(charA) != 0 {
		t.Fatal("pending kept for a character that left")
	}
	f.k.sub(0).done(result("r-1", ok, 0))
	f.g.Drain(2)
	if got := f.d.take(connA); len(got) != 0 {
		t.Errorf("reply sent to a character that left: %v", got)
	}
}

// 前端联调缺陷：发命令后立刻断线、重连进图、查询、按原 request_id 重发，必须收到终态。
// The resend after the reconnect is a new submission on the new loop state
// (the kernel answers it with the stored result), and its answer goes to
// the new connection.
func TestResendAfterReconnectGetsATerminalResult(t *testing.T) {
	f := newFx(t)
	f.g.Handle(1, assetCmd("r-1", opMove, "101"))
	f.d.take(connA)
	f.g.Forget(charA) // the connection dropped: the character left the map
	f.k.sub(0).done(result("r-1", pb.AssetResult_ASSET_RESULT_FAILED_FINAL, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED))
	f.g.Drain(2)
	f.g.Track(charA, connB) // reconnected and entered again
	q := query("r-1")
	q.Conn = connB
	f.g.Handle(3, q)
	f.k.sub(1).done(port.AssetReply{QueryReply: &pb.AssetResultQueryReply{RequestId: "r-1",
		Status: pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND, Result: result("r-1", pb.AssetResult_ASSET_RESULT_FAILED_FINAL,
			pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED).Result}})
	f.g.Drain(4)
	if got := f.d.take(connB); len(got) != 1 || got[0].GetAssetResultQueryReply().GetStatus() != pb.AssetQueryStatus_ASSET_QUERY_STATUS_FOUND {
		t.Fatalf("query after the reconnect: %v", got)
	}
	resend := assetCmd("r-1", opMove, "101")
	resend.Conn = connB
	f.g.Handle(5, resend)
	if len(f.k.subs) != 3 || f.k.sub(2).req.Command.GetRequestId() != "r-1" {
		t.Fatalf("resend not submitted: %d requests", len(f.k.subs))
	}
	f.k.sub(2).done(result("r-1", pb.AssetResult_ASSET_RESULT_FAILED_FINAL, pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED))
	f.g.Drain(6)
	got := f.d.take(connB)
	if len(got) != 2 || got[1].GetAssetCommandResult().GetErrorCode() != pb.ErrorCode_ERROR_CODE_NOT_IMPLEMENTED {
		t.Errorf("resend answer %v, want the pending view then the terminal result", got)
	}
}

// P2-B04 测试先行：视图刷新通知（被动入账）让循环重读视图并推送增量；通知丢失不影响事实，
// 下一次命令照常交给内核按数据库执行.
func TestRefreshReloadsTheViewAndCommandsNeedNoCache(t *testing.T) {
	f := newFx(t)
	f.g.Handle(1, viewReq(connA))
	f.k.views[0].done(port.AssetReply{View: &pb.AssetViewSync{Full: true}})
	f.g.Drain(1)
	f.d.take(connA)
	f.g.Refresh(charA, []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS})
	if len(f.k.views) != 2 || !slices.Equal(f.k.views[1].req.View.GetKinds(), []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}) {
		t.Fatalf("refresh did not reload: %+v", f.k.views)
	}
	f.k.views[1].done(port.AssetReply{View: &pb.AssetViewSync{Full: true, Wallets: []*pb.WalletView{{CurrencyId: "spirit_stone", Balance: 7}},
		KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}}})
	f.g.Drain(2)
	if got := f.d.take(connA); len(got) != 1 || got[0].GetRequestId() != "" || got[0].GetAssetViewSync().GetWallets()[0].GetBalance() != 7 {
		t.Fatalf("refresh push %v", got)
	}
	// A lost notice: the next command still goes to the kernel (the loop
	// keeps no balance cache to go stale).
	f.g.Handle(3, buy("b-1", 1_000_000))
	if len(f.k.subs) != 1 {
		t.Error("command refused on the loop's view instead of the database")
	}
}

// P2-C12b: a refresh with ledger rows (a kill credit, a delivered quest
// reward) pushes the reloaded view and then an incremental sync carrying
// the rows; a failed reload still pushes the rows (they are committed).
func TestRefreshPushesWalletEntries(t *testing.T) {
	f := newFx(t)
	f.g.Handle(1, viewReq(connA))
	f.k.views[0].done(port.AssetReply{View: &pb.AssetViewSync{Full: true}})
	f.g.Drain(1)
	f.d.take(connA)
	rows := []*pb.WalletEntryView{{EntryId: 5, Amount: 3}, {EntryId: 6, Amount: 4}}
	f.g.Refresh(charA, []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}, rows...)
	f.k.views[1].done(port.AssetReply{View: &pb.AssetViewSync{Full: true,
		KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}}})
	f.g.Drain(2)
	got := f.d.take(connA)
	if len(got) != 2 || !got[0].GetAssetViewSync().GetFull() || len(got[0].GetAssetViewSync().GetWalletEntries()) != 0 {
		t.Fatalf("refresh push %v, want the full view then the rows", got)
	}
	es := got[1].GetAssetViewSync()
	if es.GetFull() || len(es.GetWalletEntries()) != 2 || es.GetWalletEntries()[0].GetEntryId() != 5 ||
		es.GetWalletEntries()[1].GetEntryId() != 6 {
		t.Fatalf("rows push %v", es)
	}
	f.g.Refresh(charA, []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}, rows[0])
	f.k.views[2].done(port.AssetReply{Err: errors.New("db down")})
	f.g.Drain(3)
	if got := f.d.take(connA); len(got) != 1 || len(got[0].GetAssetViewSync().GetWalletEntries()) != 1 {
		t.Fatalf("failed reload pushed %v, want the row alone", got)
	}
	f.g.Refresh(charA, nil)
	f.k.views[3].done(port.AssetReply{View: &pb.AssetViewSync{Full: true}})
	f.g.Drain(4)
	if got := f.d.take(connA); len(got) != 1 {
		t.Fatalf("refresh without rows pushed %v", got)
	}
}

// Pickup requests go the same way, as operation PICKUP over the drop IDs.
func TestPickupRequestIsAnAssetCommand(t *testing.T) {
	f := newFx(t)
	f.g.Handle(1, &port.Command{Character: charA, Conn: connA, Envelope: &pb.Envelope{RequestId: "p-1",
		Payload: &pb.Envelope_PickupRequest{PickupRequest: &pb.PickupRequest{DropIds: []string{"9", "8", "9"}}}}})
	if len(f.k.subs) != 1 {
		t.Fatal("pickup not submitted")
	}
	c := f.k.sub(0).req.Command
	if c.GetOperation() != pb.AssetOperation_ASSET_OPERATION_PICKUP || c.GetRequestId() != "p-1" ||
		!slices.Equal(c.GetTargetIds(), []string{"9", "8"}) {
		t.Errorf("pickup command %v", c)
	}
}

func TestMalformedCommandsAreRefused(t *testing.T) {
	f := newFx(t)
	c := assetCmd("r-1", opMove, "101")
	c.Envelope.RequestId = "other"
	f.g.Handle(1, c)
	got := f.d.take(connA)
	if len(got) != 1 || got[0].GetAssetCommandResult().GetResult() != pb.AssetResult_ASSET_RESULT_FAILED_FINAL ||
		got[0].GetAssetCommandResult().GetErrorCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || len(f.k.subs) != 0 {
		t.Errorf("request_id mismatch: %v", got)
	}
	if f.g.Handle(1, &port.Command{Character: charA, Envelope: &pb.Envelope{Payload: &pb.Envelope_MoveStop{}}}) {
		t.Error("move handled as an asset payload")
	}
}

// ISS-306⑤: a command handed to the kernel carries the configured npc_id
// the scene resolves for the NPC it names (business events report it).
func TestSubmitCarriesResolvedNPC(t *testing.T) {
	f := newFx(t)
	f.g.SetNPCOf(func(c port.CharacterID, ac *pb.AssetCommand) string {
		if c == charA && ac.GetRequestId() == "r-1" {
			return "npc_qh_smith"
		}
		return ""
	})
	f.g.Handle(1, assetCmd("r-1", opMove, "101"))
	if len(f.k.subs) != 1 || f.k.sub(0).req.NPC != "npc_qh_smith" {
		t.Fatalf("kernel got %+v", f.k.subs)
	}
}

// World state preconditions (the P2-S04 table, A line) refuse before any
// mark is set. The refusal goes to the kernel to be stored, and the loop
// answers what the kernel returns: the stored rejection, or the result the
// request already had (05_technology/02 §2 重复提交返回原结果).
func TestPrecheckRefusesBeforeMarking(t *testing.T) {
	f := newFx(t)
	f.g.cfg.Precheck = func(port.CharacterID, *pb.AssetCommand) pb.ErrorCode {
		return pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE
	}
	f.g.Handle(1, assetCmd("r-1", opMove, "101"))
	if got := f.d.take(connA); len(got) != 0 || f.g.PendingCount(charA) != 0 {
		t.Fatalf("refusal answered before the kernel stored it: %v (pending %d)", got, f.g.PendingCount(charA))
	}
	if len(f.k.subs) != 1 || f.k.sub(0).req.Refused != pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE ||
		f.k.sub(0).req.Command.GetRequestId() != "r-1" {
		t.Fatalf("kernel got %+v", f.k.subs)
	}
	f.k.sub(0).done(result("r-1", pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE))
	f.g.Drain(2)
	got := f.d.take(connA)
	if len(got) != 1 || got[0].GetAssetCommandResult().GetErrorCode() != pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE {
		t.Errorf("stored refusal not relayed: %v", got)
	}
	f.k.busy = port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_BUSY, "commit queue full")
	f.g.Handle(3, assetCmd("r-2", opMove, "101"))
	got = f.d.take(connA)
	if len(got) != 1 || got[0].GetAssetCommandResult().GetErrorCode() != pb.ErrorCode_ERROR_CODE_WORLD_NPC_OUT_OF_RANGE {
		t.Errorf("refusal with a busy kernel: %v", got)
	}
}

// 总指挥 2026-12-27：full 与 kinds_included 的组合语义钉死。服务端经循环发出的每条
// full = true 同步，kinds_included 都非空（客户端把空列表当“全部种类”整份替换，钱包会清零）；
// 只带账本行的推送一律 full = false。内核即便回了 full = true 且种类为空的视图，循环也补上
// PENDING_MARKS，所以客户端只替换待处理标记，不动钱包与容器。
func TestFullSyncNeverHasEmptyKindsIncluded(t *testing.T) {
	f := newFx(t)
	f.g.Handle(1, viewReq(connA))
	f.k.views[0].done(port.AssetReply{View: &pb.AssetViewSync{Full: true}})
	f.g.Drain(1)
	rows := []*pb.WalletEntryView{{EntryId: 9, Amount: 2}}
	f.g.Refresh(charA, []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_BUYBACK}, rows...)
	f.k.views[1].done(port.AssetReply{View: &pb.AssetViewSync{Full: true}})
	f.g.Drain(2)
	f.g.Refresh(charA, []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}, rows...)
	f.k.views[2].done(port.AssetReply{Err: errors.New("db down")})
	f.g.Drain(3)
	got := f.d.take(connA)
	if len(got) == 0 {
		t.Fatal("no pushes")
	}
	for i, e := range got {
		v := e.GetAssetViewSync()
		if v == nil {
			continue
		}
		if v.GetFull() && len(v.GetKindsIncluded()) == 0 {
			t.Errorf("push %d: full = true with empty kinds_included: %v", i, v)
		}
		if len(v.GetWalletEntries()) > 0 && v.GetFull() {
			t.Errorf("push %d: ledger rows in a full sync: %v", i, v)
		}
		if !v.GetFull() && len(v.GetKindsIncluded()) > 0 {
			t.Errorf("push %d: kinds_included on an incremental sync: %v", i, v)
		}
	}
}
