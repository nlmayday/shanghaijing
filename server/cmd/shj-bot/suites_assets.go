package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// shj-bot assets (P2-D11 测试先行): the asset suites against the dev host.
//
//	dup        TX-001: purchase, sale, equip and pickup, each sent many times
//	           under one request_id; it must take effect once and every
//	           answer must be the original result
//	race       ITEM-001: two bots pick the same drop in the same instant;
//	           exactly one gets it
//	reconnect  an asset command, the connection dropped right after it is
//	           written, a reconnect and a result query: the result is definite
//
// Verdicts are suite_judge.go's; the output JSON carries every case.

// Replay pacing: the gateway's total uplink bucket is net.ws_max_msgs_per_s
// with an equal burst (60 on the dev host), so the replays go out as a burst
// below it and the rest under the refill rate. Test-tool values.
const (
	replayBurst = 40
	replayGap   = 25 * time.Millisecond
	settleWait  = time.Second     // stand still after walking up to an NPC
	shopTries   = 5               // shop view requests
	shopWait    = 3 * time.Second // per shop view request
)

type assetsFlags struct {
	common
	suite           string
	replays, rounds int
	farm, total     time.Duration
	outFile         string
	verbose         bool
}

func parseAssets(args []string, errOut io.Writer, getenv func(string) string) (assetsFlags, error) {
	var f assetsFlags
	fs := flag.NewFlagSet("assets", flag.ContinueOnError)
	fs.SetOutput(errOut)
	f.bind(fs, getenv)
	fs.StringVar(&f.suite, "suite", "all", "套件：dup、race、reconnect 或 all")
	fs.IntVar(&f.replays, "replays", 100, "dup：同一 request_id 的提交次数（TX-001 为 100）")
	fs.IntVar(&f.rounds, "rounds", 3, "race：抢拾取轮数")
	fs.DurationVar(&f.farm, "farm", 4*time.Minute, "等一件掉落（或一件可卖、可穿的装备）的最长时间")
	fs.DurationVar(&f.total, "timeout", 9*time.Minute, "整个命令的时限（开发机实跑每次不超过 10 分钟）")
	fs.StringVar(&f.outFile, "out", "", "结果 JSON（默认标准输出）")
	fs.BoolVar(&f.verbose, "v", false, "调试日志")
	if err := fs.Parse(args); err != nil {
		return f, err
	}
	if err := f.check(); err != nil {
		return f, err
	}
	switch f.suite {
	case "dup", "race", "reconnect", "all":
	default:
		return f, errors.New("-suite 只能是 dup、race、reconnect 或 all")
	}
	if f.replays < 2 || f.rounds < 1 {
		return f, errors.New("-replays 至少 2，-rounds 至少 1")
	}
	return f, nil
}

// caseOut is one case of a suite.
type caseOut struct {
	Name    string      `json:"name"`
	Verdict caseVerdict `json:"verdict"`
	Detail  string      `json:"detail,omitempty"`
}

type suiteOut struct {
	Pass  bool      `json:"pass"`
	Cases []caseOut `json:"cases"`
}

type assetsOutput struct {
	StartedAt   string              `json:"started_at"`
	ServerBuild string              `json:"server_build"`
	ConfigHash  string              `json:"config_hash"`
	Suites      map[string]suiteOut `json:"suites"`
	Total       summary             `json:"total"`
}

// suiteEnv is what the suites share.
type suiteEnv struct {
	f     assetsFlags
	e     *env
	pool  *pool
	accts []poolAccount
	next  int
	log   *slog.Logger
	stats []*stats
}

func cmdAssets(args []string, out, errOut io.Writer, getenv func(string) string) int {
	f, err := parseAssets(args, errOut, getenv)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	level := slog.LevelInfo
	if f.verbose {
		level = slog.LevelDebug
	}
	se, err := newSuiteEnv(f, slog.New(slog.NewTextHandler(errOut, &slog.HandlerOptions{Level: level})))
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, f.total)
	defer cancel()
	o := se.runSuites(ctx)
	if err := writeJSON(f.outFile, out, o); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	for name, s := range o.Suites {
		if !s.Pass {
			fmt.Fprintf(errOut, "套件 %s 未通过\n", name)
			return 1
		}
	}
	return 0
}

func newSuiteEnv(f assetsFlags, log *slog.Logger) (*suiteEnv, error) {
	e, err := loadEnv(f.data, f.mapID)
	if err != nil {
		return nil, err
	}
	if e.loot == nil {
		return nil, fmt.Errorf("地图 %s 没有营地（仓库加回购的 NPC）", f.mapID)
	}
	p, err := loadPool(f.accounts)
	if err != nil {
		return nil, err
	}
	accts := p.take(4, nil)
	if len(accts) < 4 {
		return nil, fmt.Errorf("%w：要 4 个，池里 %d 个", errNoAccounts, len(accts))
	}
	return &suiteEnv{f: f, e: e, pool: p, accts: accts, log: log}, nil
}

func (se *suiteEnv) runSuites(ctx context.Context) assetsOutput {
	h := fetchHealth(ctx, se.f.base)
	o := assetsOutput{StartedAt: time.Now().UTC().Format(time.RFC3339), ServerBuild: h.Build, ConfigHash: h.ConfigHash, Suites: map[string]suiteOut{}}
	run := map[string]func(context.Context) []caseOut{"dup": se.suiteDup, "race": se.suiteRace, "reconnect": se.suiteReconnect}
	for _, name := range []string{"dup", "race", "reconnect"} {
		if se.f.suite != "all" && se.f.suite != name {
			continue
		}
		cases := run[name](ctx)
		s := suiteOut{Pass: len(cases) > 0, Cases: cases}
		for _, c := range cases {
			s.Pass = s.Pass && c.Verdict.Pass
		}
		o.Suites[name] = s
		se.log.Info("套件", "suite", name, "pass", s.Pass)
	}
	total := newStats()
	for _, st := range se.stats {
		total.merge(st)
	}
	o.Total = total.summary()
	return o
}

// open logs the next account in and enters the world with its asset views.
func (se *suiteEnv) open(ctx context.Context) (*actor, error) {
	acct := se.accts[se.next%len(se.accts)]
	se.next++
	st := newStats()
	se.stats = append(se.stats, st)
	cfg := sessionConfig{base: se.f.base, build: se.f.build, seed: uint64(se.next)*2654435761 + 1}
	s := newSession(cfg, acct, st)
	a := newActor(se.e, se.e.loot, s, se.log)
	if err := setup(ctx, s, cfg.seed); err != nil {
		return nil, fmt.Errorf("%s 进入世界：%w", acct.Name, err)
	}
	if err := a.loadViews(ctx); err != nil {
		s.closeConn()
		return nil, fmt.Errorf("%s 资产视图：%w", acct.Name, err)
	}
	return a, nil
}

func failed(name string, err error) caseOut {
	v := caseVerdict{}
	v.fail("%v", err)
	return caseOut{Name: name, Verdict: v.done()}
}

// ---- TX-001

func (se *suiteEnv) suiteDup(ctx context.Context) []caseOut {
	a, err := se.open(ctx)
	if err != nil {
		return []caseOut{failed("setup", err)}
	}
	defer a.s.closeConn()
	return []caseOut{se.dupPickup(ctx, a), se.dupEquip(ctx, a), se.dupSell(ctx, a), se.dupBuy(ctx, a)}
}

// replay sends the command send makes, then the same envelope again up to
// se.f.replays times in all, collects every answer, queries the result and
// measures the change.
func (se *suiteEnv) replay(ctx context.Context, a *actor, send func() *pb.Envelope) (replayRecord, error) {
	if err := a.loadViews(ctx); err != nil {
		return replayRecord{}, err
	}
	before := a.holdings()
	env := send()
	rid := env.GetRequestId()
	sent, n := 1, 0
	var last, nextAt time.Time
	err := a.run(ctx, 45*time.Second, func(now time.Time) bool {
		for sent < se.f.replays && sent < replayBurst {
			a.s.resend(env)
			sent++
		}
		if sent < se.f.replays && !now.Before(nextAt) {
			a.s.resend(env)
			sent, nextAt = sent+1, now.Add(replayGap)
		}
		if got := len(a.results[rid]); got != n {
			n, last = got, now
		}
		return sent >= se.f.replays && n > 0 && now.Sub(last) > answerQuiet
	})
	if err != nil {
		return replayRecord{}, fmt.Errorf("重放 %d/%d 次、%d 个结果：%w", sent, se.f.replays, n, err)
	}
	q, err := a.query(ctx, rid)
	if err != nil {
		return replayRecord{}, err
	}
	if err := a.loadViews(ctx); err != nil {
		return replayRecord{}, err
	}
	return replayRecord{Sent: sent, Answers: a.results[rid], Query: q, Delta: a.holdings().minus(before)}, nil
}

func (se *suiteEnv) dupCase(name string, r replayRecord, err error, detail string) caseOut {
	if err != nil {
		return failed(name, err)
	}
	return caseOut{Name: name, Verdict: judgeReplay(r), Detail: fmt.Sprintf("%s；提交 %d 次，结果 %d 个", detail, r.Sent, len(r.Answers))}
}

// farmUntil hunts (picking drops up unless noPickup) until found holds.
func (se *suiteEnv) farmUntil(ctx context.Context, a *actor, noPickup bool, found func() bool) error {
	lb := newLootBot(a, time.Hour)
	lb.noCamp, lb.noPickup = true, noPickup
	return a.run(ctx, se.f.farm, func(now time.Time) bool {
		if found() {
			return true
		}
		lb.think(a.s, now)
		return false
	})
}

// walkTo walks to within reach of an NPC and returns its entity.
func (se *suiteEnv) walkTo(ctx context.Context, a *actor, st lootStand) (uint64, error) {
	var ent uint64
	err := a.run(ctx, 2*time.Minute, func(now time.Time) bool {
		e, pos := a.npcAt(st)
		ent = e
		return a.goNear(pos, st.reachMm, now) && ent != 0 && !a.c.inCombatAt(a.s.serverNowMs())
	})
	if err != nil {
		return 0, fmt.Errorf("走到 %s：%w", st.npc, err)
	}
	a.br.mv.halt(a.s)
	if err := a.run(ctx, settleWait, func(time.Time) bool { return false }); err != nil && !isTimeout(err) {
		return 0, err
	}
	return ent, nil
}

// openShop asks for the shop view until it comes (an NPC_OUT_OF_RANGE
// right after walking up is retried).
func (se *suiteEnv) openShop(ctx context.Context, a *actor, ent uint64) error {
	for i := 0; i < shopTries; i++ {
		a.c.shop = nil
		a.s.c.send(&pb.Envelope{RequestId: requestID(), Payload: &pb.Envelope_ShopViewRequest{
			ShopViewRequest: &pb.ShopViewRequest{ShopId: se.e.loot.shopID, NpcEntityId: ent}}})
		err := a.run(ctx, shopWait, func(time.Time) bool { return a.c.shop != nil })
		if err == nil {
			return nil
		}
		if !isTimeout(err) {
			return fmt.Errorf("商店视图：%w", err)
		}
	}
	return fmt.Errorf("商店视图：%d 次请求都没有回应", shopTries)
}

func (se *suiteEnv) dupPickup(ctx context.Context, a *actor) caseOut {
	var drop *pb.GroundDrop
	err := se.farmUntil(ctx, a, true, func() bool {
		drop = a.c.ownDrop(a.s.st.pos)
		return drop != nil && pickable(drop, a.s.serverNowMs())
	})
	if err != nil {
		return failed("pickup", fmt.Errorf("没等到自己的掉落：%w", err))
	}
	reach := max(a.c.pickupMm-pickupMarginMm, pickupMarginMm)
	if err := a.run(ctx, time.Minute, func(now time.Time) bool { return a.goNear(toPt(drop.GetPosition()), reach, now) }); err != nil {
		return failed("pickup", err)
	}
	r, err := se.replay(ctx, a, func() *pb.Envelope { return a.s.sendPickup(drop.GetDropId()) })
	r.Want = assetDelta{items: max(drop.GetAmount(), 1)}
	return se.dupCase("pickup", r, err, "掉落 "+drop.GetTemplateId())
}

func (se *suiteEnv) dupEquip(ctx context.Context, a *actor) caseOut {
	if err := se.farmUntil(ctx, a, false, func() bool { return a.wearable() != nil }); err != nil {
		return failed("equip", fmt.Errorf("背包里没有可穿进空位的装备：%w", err))
	}
	if _, err := se.walkTo(ctx, a, se.e.loot.camp); err != nil { // out of combat, by the camp
		return failed("equip", err)
	}
	it := a.wearable()
	if it == nil {
		return failed("equip", errors.New("可穿的装备没了"))
	}
	r, err := se.replay(ctx, a, func() *pb.Envelope { return a.s.sendAsset(equipCommand(it)) })
	r.Want = assetDelta{items: -1}
	c := se.dupCase("equip", r, err, "穿戴 "+it.GetTemplateId())
	if err == nil && a.c.items[it.GetInstanceId()].GetLocation() != pb.ItemLocation_ITEM_LOCATION_EQUIPPED {
		c.Verdict.fail("重放后装备不在穿戴位：%s", a.c.items[it.GetInstanceId()].GetLocation())
		c.Verdict = c.Verdict.done()
	}
	return c
}

func (se *suiteEnv) dupSell(ctx context.Context, a *actor) caseOut {
	if err := se.farmUntil(ctx, a, false, func() bool { return len(saleItem(a)) > 0 }); err != nil {
		return failed("sell", fmt.Errorf("背包里没有可卖的装备：%w", err))
	}
	ent, err := se.walkTo(ctx, a, se.e.loot.camp)
	if err != nil {
		return failed("sell", err)
	}
	item := saleItem(a)
	if len(item) == 0 {
		return failed("sell", errors.New("可卖的装备没了"))
	}
	a.preview = nil
	am, _, _ := amounts(item)
	a.s.c.send(&pb.Envelope{RequestId: requestID(), Payload: &pb.Envelope_ShopSellPreviewRequest{
		ShopSellPreviewRequest: &pb.ShopSellPreviewRequest{Items: am, NpcEntityId: ent}}})
	if err := a.run(ctx, 15*time.Second, func(time.Time) bool { return a.preview != nil }); err != nil {
		return failed("sell", fmt.Errorf("出售预览：%w", err))
	}
	p := a.preview
	if !p.GetSellable() {
		return failed("sell", fmt.Errorf("预览说不能卖：%v", p.GetLines()))
	}
	r, err := se.replay(ctx, a, func() *pb.Envelope { return a.s.sendAsset(sellCommand(item, p.GetTotal(), p.GetEvictCount(), ent)) })
	r.Want = assetDelta{wallet: p.GetTotal(), items: -1}
	return se.dupCase("sell", r, err, fmt.Sprintf("出售 1 件，预览总价 %d", p.GetTotal()))
}

func (se *suiteEnv) dupBuy(ctx context.Context, a *actor) caseOut {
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
	r, err := se.replay(ctx, a, func() *pb.Envelope { return a.s.sendAsset(buyCommand(se.e.loot.shopID, offer, 1, ent)) })
	r.Want = assetDelta{wallet: -offer.GetUnitPrice(), items: 1}
	return se.dupCase("buy", r, err, fmt.Sprintf("购买 %s ×1，单价 %d", offer.GetOfferId(), offer.GetUnitPrice()))
}

// cheapestOffer is the cheapest available offer the balance pays for.
func cheapestOffer(v *pb.ShopView, balance int64) *pb.ShopOffer {
	if v.GetPurchaseBlockedReason() != pb.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return nil
	}
	var best *pb.ShopOffer
	for _, o := range v.GetOffers() {
		if !o.GetAvailable() || o.GetMaxQuantity() < 1 || o.GetUnitPrice() > balance {
			continue
		}
		if best == nil || o.GetUnitPrice() < best.GetUnitPrice() {
			best = o
		}
	}
	return best
}

// saleItem is the bag's sellable piece with the lowest ID, of any quality
// (nil if none).
func saleItem(a *actor) []itemRef {
	var best *pb.ItemInstanceView
	for _, it := range a.c.items {
		if it.GetLocation() != pb.ItemLocation_ITEM_LOCATION_BAG || it.GetPendingRequestId() != "" || !sellable(it, it.GetQualityId()) {
			continue
		}
		if best == nil || it.GetInstanceId() < best.GetInstanceId() {
			best = it
		}
	}
	if best == nil {
		return nil
	}
	return []itemRef{{id: best.GetInstanceId(), amount: 1, version: best.GetVersion()}}
}
