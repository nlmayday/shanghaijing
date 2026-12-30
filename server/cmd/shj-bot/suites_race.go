package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// The race (ITEM-001) and reconnect suites of shj-bot assets (P2-D11).

// Suite tuning (test-tool values).
const (
	followMm        = 3000             // the second racer stays this close to the first
	raceMarginMs    = 500              // fire this long after the drop's protection ends
	writeWait       = 2 * time.Second  // the dropped command must reach the socket within this
	queryTries      = 10               // result queries after reconnecting
	queryGap        = time.Second      // between two queries that found no final result
	pickupTimeout   = 15 * time.Second // both racers' answers
	errSuiteDropMsg = "suite: connection dropped after the command"
	// The race loser told ASSET_PENDING retries with a new request_id
	// (ISS-409): at most raceRetries times, waiting raceBackoff before each.
	raceRetries   = 6
	raceRetryBase = 200 * time.Millisecond
	raceRetryMax  = 2 * time.Second
)

// raceBackoff is the wait before retry i (0-based): raceRetryBase doubling
// up to raceRetryMax.
func raceBackoff(i int) time.Duration {
	d := raceRetryBase
	for range i {
		if d >= raceRetryMax/2 {
			return raceRetryMax
		}
		d *= 2
	}
	return d
}

// runPair handles both actors' frames and calls st every think step.
func runPair(ctx context.Context, a, b *actor, timeout time.Duration, st step) error {
	t := time.NewTicker(thinkEvery)
	defer t.Stop()
	end := time.Now().Add(timeout)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-a.s.c.in:
			a.s.handle(m)
		case m := <-b.s.c.in:
			b.s.handle(m)
		case <-a.s.c.closed:
			return fmt.Errorf("%s %w: %v", a.s.acct.Name, errConnClosed, a.s.c.closeErr())
		case <-b.s.c.closed:
			return fmt.Errorf("%s %w: %v", b.s.acct.Name, errConnClosed, b.s.c.closeErr())
		case now := <-t.C:
			if st(now) {
				return nil
			}
			if now.After(end) {
				return fmt.Errorf("timeout after %v", timeout)
			}
		}
	}
}

// ---- ITEM-001

func (se *suiteEnv) suiteRace(ctx context.Context) []caseOut {
	a, err := se.open(ctx)
	if err != nil {
		return []caseOut{failed("setup", err)}
	}
	defer a.s.closeConn()
	b, err := se.open(ctx)
	if err != nil {
		return []caseOut{failed("setup", err)}
	}
	defer b.s.closeConn()
	var out []caseOut
	for i := 1; i <= se.f.rounds && ctx.Err() == nil; i++ {
		out = append(out, se.raceRound(ctx, fmt.Sprintf("round %d", i), a, b))
	}
	return out
}

// raceRound: a hunts with b at its heels until a drop of a's lies where
// both see it; both walk onto it, wait out the protection and pick it up
// in the same instant.
func (se *suiteEnv) raceRound(ctx context.Context, name string, a, b *actor) caseOut {
	lb := newLootBot(a, time.Hour)
	lb.noCamp, lb.noPickup = true, true
	var d *pb.GroundDrop
	err := runPair(ctx, a, b, se.f.farm, func(now time.Time) bool {
		if d = a.c.ownDrop(a.s.st.pos); d != nil && b.c.drops[d.GetDropId()] != nil && pickable(d, a.s.serverNowMs()) {
			return true
		}
		lb.think(a.s, now)
		b.goNear(a.s.st.pos, followMm, now)
		return false
	})
	if err != nil {
		return failed(name, fmt.Errorf("没等到两人都看得见的掉落：%w", err))
	}
	pos, reach := toPt(d.GetPosition()), max(a.c.pickupMm-pickupMarginMm, pickupMarginMm)
	fireAt := d.GetProtectedUntilUnixMs() + raceMarginMs
	err = runPair(ctx, a, b, time.Minute, func(now time.Time) bool {
		nearA, nearB := a.goNear(pos, reach, now), b.goNear(pos, reach, now)
		return nearA && nearB && a.s.serverNowMs() >= fireAt
	})
	if err != nil {
		return failed(name, fmt.Errorf("两人走到掉落上：%w", err))
	}
	return se.fire(ctx, name, a, b, d)
}

func (se *suiteEnv) fire(ctx context.Context, name string, a, b *actor, d *pb.GroundDrop) caseOut {
	ha, hb := a.holdings(), b.holdings()
	ra := a.s.sendPickup(d.GetDropId()).GetRequestId()
	rb := b.s.sendPickup(d.GetDropId()).GetRequestId()
	err := runPair(ctx, a, b, pickupTimeout, func(time.Time) bool { return len(a.results[ra]) > 0 && len(b.results[rb]) > 0 })
	if err != nil {
		return failed(name, fmt.Errorf("拾取结果：%w", err))
	}
	out := []raceOutcome{{Bot: a.s.acct.Name, Item: dropResult(a.results[ra][0], d.GetDropId())},
		{Bot: b.s.acct.Name, Item: dropResult(b.results[rb][0], d.GetDropId())}}
	for i, x := range []*actor{a, b} {
		if pendingLoss(out[i].Item) {
			if out[i].Retries, err = retryPending(ctx, a, b, x, d.GetDropId()); err != nil {
				return failed(name, fmt.Errorf("%s 收到 ASSET_PENDING 后重试：%w", out[i].Bot, err))
			}
		}
	}
	for _, x := range []*actor{a, b} {
		if err := x.loadViews(ctx); err != nil {
			return failed(name, err)
		}
	}
	amount := max(d.GetAmount(), 1)
	holders := 0
	for _, g := range []int64{a.holdings().minus(ha).items, b.holdings().minus(hb).items} {
		if g == amount {
			holders++
		}
	}
	return caseOut{Name: name, Verdict: judgeRace(out, holders),
		Detail: fmt.Sprintf("掉落 %s：%s %s；%s %s", d.GetTemplateId(), out[0].Bot, raceText(out[0]), out[1].Bot, raceText(out[1]))}
}

// retryPending picks drop up again for x, who was told the other pick was
// in flight (ASSET_PENDING): a new request_id each time, raceBackoff
// before each, until an answer other than ASSET_PENDING or raceRetries
// tries (ISS-409; the client retries ASSET_PENDING silently).
func retryPending(ctx context.Context, a, b, x *actor, drop string) ([]*pb.PickupItemResult, error) {
	var got []*pb.PickupItemResult
	for i := range raceRetries {
		wait := raceBackoff(i)
		until := time.Now().Add(wait)
		if err := runPair(ctx, a, b, wait+2*thinkEvery, func(now time.Time) bool { return !now.Before(until) }); err != nil {
			return got, err
		}
		rid := x.s.sendPickup(drop).GetRequestId()
		if err := runPair(ctx, a, b, pickupTimeout, func(time.Time) bool { return len(x.results[rid]) > 0 }); err != nil {
			return got, err
		}
		it := dropResult(x.results[rid][0], drop)
		got = append(got, it)
		if !pendingLoss(it) {
			break
		}
	}
	return got, nil
}

// raceText is a bot's first answer and, after ASSET_PENDING, its retries.
func raceText(o raceOutcome) string {
	s := outcomeText(o.Item)
	if len(o.Retries) > 0 {
		s += fmt.Sprintf("，重试 %d 次后 %s", len(o.Retries), outcomeText(o.Retries[len(o.Retries)-1]))
	}
	return s
}

// dropResult is the drop's entry of a pickup result (the whole result's
// outcome when the server answered without entries).
func dropResult(r *pb.AssetCommandResult, drop string) *pb.PickupItemResult {
	for _, p := range r.GetPickups() {
		if p.GetDropId() == drop {
			return p
		}
	}
	return &pb.PickupItemResult{DropId: drop, Result: r.GetResult(), ErrorCode: r.GetErrorCode()}
}

func outcomeText(p *pb.PickupItemResult) string {
	return p.GetResult().String() + " " + codeName(p.GetErrorCode())
}

// ---- drop right after the send, reconnect, query

func (se *suiteEnv) suiteReconnect(ctx context.Context) []caseOut {
	a, err := se.open(ctx)
	if err != nil {
		return []caseOut{failed("setup", err)}
	}
	defer a.s.closeConn()
	dep := se.reconnectDeposit(ctx, a)
	return []caseOut{dep, se.reconnectWithdraw(ctx, a), se.reconnectBuy(ctx, a)}
}

// effect tells, from the holdings before and after, whether the command
// took effect, and whether nothing changed.
type effect func(before, after holdings) (applied, unchanged bool)

func locEffect(id string, to pb.ItemLocation) effect {
	return func(b, a holdings) (bool, bool) {
		return a.loc[id] == to, a.loc[id] == b.loc[id] && a.wallet == b.wallet && a.bag == b.bag
	}
}

// dropCase sends cmd, drops the connection as soon as the command is on
// the wire, reconnects, queries until the result is definite (resending
// the same request_id if the server never got it) and checks the assets.
func (se *suiteEnv) dropCase(ctx context.Context, a *actor, name string, cmd *pb.AssetCommand, eff effect) caseOut {
	if err := a.loadViews(ctx); err != nil {
		return failed(name, err)
	}
	before := a.holdings()
	env := a.s.sendAsset(cmd)
	rid, seq := env.GetRequestId(), a.s.lastAssetSeq
	for deadline := time.Now().Add(writeWait); a.s.c.written.Load() < seq && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	a.s.c.fail(errors.New(errSuiteDropMsg))
	// The new connection lives on ctx: a context cancelled when this case
	// returns would close it (reconnect's tries are bounded by config).
	if err := reconnect(ctx, se.e, a.s); err != nil {
		return failed(name, fmt.Errorf("重连：%w", err))
	}
	rec, err := se.settle(ctx, a, env, rid)
	if err != nil {
		return failed(name, err)
	}
	if err := a.loadViews(ctx); err != nil {
		return failed(name, err)
	}
	applied, unchanged := eff(before, a.holdings())
	final := rec.finalResult()
	rec.StateMatches = final != nil && ((final.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS && applied) ||
		(final.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS && unchanged))
	detail := "结果悬空"
	if final != nil {
		detail = fmt.Sprintf("查询 %d 次，最终 %s %s，重发 %v", len(rec.Queries), final.GetResult(), codeName(final.GetErrorCode()), rec.Resent != nil)
	}
	return caseOut{Name: name, Verdict: judgeReconnect(rec), Detail: detail}
}

// settle queries rid until a final result or "never received"; the
// latter is answered by resending the same envelope.
func (se *suiteEnv) settle(ctx context.Context, a *actor, env *pb.Envelope, rid string) (reconnectRecord, error) {
	var rec reconnectRecord
	for i := 0; i < queryTries; i++ {
		q, err := a.query(ctx, rid)
		if err != nil {
			return rec, err
		}
		rec.Queries = append(rec.Queries, q)
		if q.GetStatus() == pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND || terminal(q.GetResult()) {
			break
		}
		if err := a.run(ctx, queryGap+time.Second, func(time.Time) bool { return false }); err != nil && !isTimeout(err) {
			return rec, err
		}
	}
	if rec.Queries[len(rec.Queries)-1].GetStatus() == pb.AssetQueryStatus_ASSET_QUERY_STATUS_NOT_FOUND {
		a.s.resend(env)
		r, err := a.awaitResult(ctx, rid, pickupTimeout)
		if err != nil {
			return rec, fmt.Errorf("重发：%w", err)
		}
		rec.Resent = r
	}
	return rec, nil
}

func isTimeout(err error) bool { return err != nil && strings.HasPrefix(err.Error(), "timeout") }

// storableItem is a bag piece the warehouse takes (farming for one).
func (se *suiteEnv) storableItem(ctx context.Context, a *actor) (itemRef, error) {
	pick := func() (itemRef, bool) {
		p := planCamp(a.c.items, a.c.stacks, se.e.loot.lowQuality)
		all := append(p.deposit, p.sell...)
		if len(all) == 0 {
			return itemRef{}, false
		}
		return all[0], true
	}
	if err := se.farmUntil(ctx, a, false, func() bool { _, ok := pick(); return ok }); err != nil {
		return itemRef{}, fmt.Errorf("背包里没有能存的东西：%w", err)
	}
	r, _ := pick()
	return r, nil
}

func (se *suiteEnv) reconnectDeposit(ctx context.Context, a *actor) caseOut {
	item, err := se.storableItem(ctx, a)
	if err != nil {
		return failed("deposit", err)
	}
	ent, err := se.walkTo(ctx, a, se.e.loot.camp)
	if err != nil {
		return failed("deposit", err)
	}
	item = refreshRef(a, item)
	cmd := depositCommand(pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE, []itemRef{item}, ent)
	return se.dropCase(ctx, a, "deposit", cmd, locEffect(item.id, pb.ItemLocation_ITEM_LOCATION_CHAR_WAREHOUSE))
}

func (se *suiteEnv) reconnectWithdraw(ctx context.Context, a *actor) caseOut {
	ent, err := se.walkTo(ctx, a, se.e.loot.camp)
	if err != nil {
		return failed("withdraw", err)
	}
	item, ok := warehouseItem(a)
	if !ok {
		return failed("withdraw", errors.New("角色仓库里没有东西可取"))
	}
	cmd := withdrawCommand(pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE, []itemRef{item}, ent)
	return se.dropCase(ctx, a, "withdraw", cmd, locEffect(item.id, pb.ItemLocation_ITEM_LOCATION_BAG))
}

func (se *suiteEnv) reconnectBuy(ctx context.Context, a *actor) caseOut {
	ent, err := se.walkTo(ctx, a, se.e.loot.shop)
	if err != nil {
		return failed("buy", err)
	}
	if err := se.openShop(ctx, a, ent); err != nil {
		return failed("buy", err)
	}
	balance, _ := a.c.wallet(se.e.loot.stoneWallet)
	offer := cheapestOffer(a.c.shop, balance)
	if offer == nil {
		return failed("buy", fmt.Errorf("买不起任何商品（可用灵石 %d）", balance))
	}
	price := offer.GetUnitPrice()
	eff := func(b, af holdings) (bool, bool) {
		return af.wallet == b.wallet-price && af.bag == b.bag+1, af.wallet == b.wallet && af.bag == b.bag
	}
	return se.dropCase(ctx, a, "buy", buyCommand(se.e.loot.shopID, offer, 1, ent), eff)
}

// refreshRef takes the item's current version from the cache.
func refreshRef(a *actor, r itemRef) itemRef {
	if it, ok := a.c.items[r.id]; ok {
		r.version = it.GetVersion()
	}
	if st, ok := a.c.stacks[r.id]; ok {
		r.version, r.amount = st.GetVersion(), st.GetAmount()
	}
	return r
}

// warehouseItem is the character warehouse's item with the lowest ID.
func warehouseItem(a *actor) (itemRef, bool) {
	var best itemRef
	found := false
	consider := func(id string, amount int64, version uint64) {
		if !found || id < best.id {
			best, found = itemRef{id: id, amount: amount, version: version}, true
		}
	}
	for id, it := range a.c.items {
		if it.GetLocation() == pb.ItemLocation_ITEM_LOCATION_CHAR_WAREHOUSE && it.GetPendingRequestId() == "" {
			consider(id, 1, it.GetVersion())
		}
	}
	for id, st := range a.c.stacks {
		if st.GetLocation() == pb.ItemLocation_ITEM_LOCATION_CHAR_WAREHOUSE && st.GetPendingRequestId() == "" {
			consider(id, st.GetAmount(), st.GetVersion())
		}
	}
	return best, found
}
