package reward

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/domain/realm"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/questdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/rewarddb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// settle is one quest reward settlement inside the submit's transaction.
type settle struct {
	h     handler
	w     *tx.Work
	rules Rules
	in    questdb.Instance
	b     Bundle
	root  string
	test  bool
	st    *itemdb.Store
	op    *instance.Op
	ent   rewarddb.Entitlement

	granted   int64 // material pieces of the chapter this claim grants
	grants    []*pb.RewardGrant
	posted    []wallet.Posted
	assets    []int64
	cult      int64
	claim     int64             // stash entry, 0 for none
	otherOuts []telemetry.Event // realm events of the cultivation credit
}

func (h handler) newSettle(ctx context.Context, w *tx.Work, rules Rules, in questdb.Instance, b Bundle) (*settle, error) {
	test, err := h.d.Tests.IsTestAccount(ctx, w.Cmd.Account)
	if err != nil {
		return nil, fmt.Errorf("reward: test mark of %d: %w", w.Cmd.Account, err)
	}
	root := Settlement(in.ID)
	st := itemdb.New(w.Tx)
	op := &instance.Op{RequestID: w.Cmd.RequestID, RootEventID: root, BusinessType: businessType,
		BusinessID: strconv.FormatInt(in.ID, 10), ConfigHash: w.ConfigHash, Character: w.Cmd.Actor,
		Account: w.Cmd.Account, Now: w.Now, IDs: w.IDs, EventSourceType: SourceQuest}
	return &settle{h: h, w: w, rules: rules, in: in, b: b, root: root, test: test, st: st, op: op}, nil
}

// run creates and consumes the entitlement and grants the bundle.
func (s *settle) run(ctx context.Context) (tx.Outcome, error) {
	if err := s.entitlement(ctx); err != nil {
		return tx.Outcome{}, err
	}
	if err := s.awaiting(ctx); err != nil {
		return tx.Outcome{}, err
	}
	if err := s.cultivation(ctx); err != nil {
		return tx.Outcome{}, err
	}
	if err := s.stone(ctx); err != nil {
		return tx.Outcome{}, err
	}
	ps, err := s.pieces(ctx)
	if err != nil {
		return tx.Outcome{}, err
	}
	if err := s.deliver(ctx, ps); err != nil {
		var refused *refusal
		if errors.As(err, &refused) {
			return refused.out, nil
		}
		return tx.Outcome{}, err
	}
	if err := rewarddb.Consume(ctx, s.w.Tx, s.ent.ID, s.b.MaterialMilli, s.granted, s.w.Cmd.RequestID, s.w.Now); err != nil {
		return tx.Outcome{}, err
	}
	return s.finish(ctx)
}

// refusal carries a business refusal out of the delivery.
type refusal struct{ out tx.Outcome }

func (r *refusal) Error() string { return "reward: refused " + r.out.Code.String() }

// cultivation posts the bundle's cultivation through the realm credit path.
func (s *settle) cultivation(ctx context.Context) error {
	if s.b.Cultivation <= 0 {
		return nil
	}
	var account string
	if s.b.CultAccount != "" {
		account = s.b.CultAccount
	}
	p, err := s.h.d.Cultivator.Credit(ctx, s.w.Tx, realm.Entry{EntryID: int64(s.w.IDs.Next()),
		CharacterID: s.w.Cmd.Actor, Amount: s.b.Cultivation, BaseAmount: s.b.Cultivation, Multipliers: []byte("{}"),
		BudgetAccount: account, Source: rrealm.SourceQuest, BusinessType: businessType,
		BusinessID: strconv.FormatInt(s.in.ID, 10), Leg: s.leg(), SourceClass: SourceQuest,
		RequestID: s.w.Cmd.RequestID, RootEventID: s.root, ConfigHash: s.w.ConfigHash, CreatedAt: s.w.Now})
	if err != nil {
		return fmt.Errorf("reward: cultivation of quest instance %d: %w", s.in.ID, err)
	}
	for _, ev := range p.Events {
		ev.Account, ev.TestMarked = s.w.Cmd.Account, s.test
		s.otherOuts = append(s.otherOuts, ev)
	}
	s.cult = s.b.Cultivation
	s.grants = append(s.grants, &pb.RewardGrant{NameKey: cultivationKey, Amount: s.b.Cultivation, Bound: true})
	return nil
}

// stone credits the bundle's spirit stone (unbound, source QUEST).
func (s *settle) stone(ctx context.Context) error {
	if s.b.SpiritStone <= 0 {
		return nil
	}
	wtx := walletdb.WithTx(s.w.Tx)
	wl, err := s.h.d.Ledger.OpenCharacterWallet(ctx, wtx, s.w.Cmd.Actor, s.rules.stone)
	if err != nil {
		return err
	}
	ps, err := s.h.d.Ledger.PostIn(ctx, wtx, wallet.TestMarks{wl.ID: s.test}, wallet.Posting{WalletID: wl.ID,
		Direction: wallet.Credit, Amount: s.b.SpiritStone, BusinessType: businessType,
		BusinessID: strconv.FormatInt(s.in.ID, 10), Leg: s.leg(), Counterparty: "quest:" + s.in.QuestID,
		Source: wallet.SourceQuest, RequestID: s.w.Cmd.RequestID, RootEventID: s.root, ConfigHash: s.w.ConfigHash})
	if err != nil {
		return fmt.Errorf("reward: spirit stone of quest instance %d: %w", s.in.ID, err)
	}
	s.posted = append(s.posted, ps...)
	s.grants = append(s.grants, s.h.d.Ledger.Grants(ps)...)
	return nil
}

func (s *settle) leg() string { return "char:" + strconv.FormatInt(s.w.Cmd.Actor, 10) + ":quest" }

// pieces expands the bundle's material, stacks and tutorial gear.
func (s *settle) pieces(ctx context.Context) ([]piece, error) {
	var out []piece
	if s.b.MaterialMilli > 0 {
		credit, granted, err := rewarddb.ChapterTotals(ctx, s.w.Tx, s.w.Cmd.Actor, s.b.Chapter)
		if err != nil {
			return nil, err
		}
		if s.granted, err = econ.ChapterMaterialGrant(credit, granted, s.b.MaterialMilli); err != nil {
			return nil, fmt.Errorf("reward: chapter %s of %d: %w", s.b.Chapter, s.w.Cmd.Actor, err)
		}
		if s.granted > 0 {
			out = append(out, s.rules.stackPiece(s.b.Material, s.granted, ContainerBag))
		}
	}
	for _, g := range s.b.Items {
		out = append(out, s.rules.stackPiece(g.Template, g.Amount, g.Container))
	}
	gear, err := s.gear(ctx)
	if err != nil {
		return nil, err
	}
	return append(out, gear...), nil
}

// finish emits the events and answers with the views and grant lines.
func (s *settle) finish(ctx context.Context) (tx.Outcome, error) {
	for _, ev := range s.op.Events() {
		s.w.Emit(ev)
	}
	for _, ev := range s.otherOuts {
		s.w.Emit(ev)
	}
	if len(s.posted) > 0 {
		posted := s.posted
		s.w.AfterCommit(func() { s.h.d.Ledger.Announce(posted) })
	}
	s.w.Emit(s.claimedEvent())
	v, err := s.views(ctx)
	if err != nil {
		return tx.Outcome{}, err
	}
	return tx.Success(v, s.grants...), nil
}

func (s *settle) claimedEvent() telemetry.Event {
	assets := make([]string, len(s.assets))
	for i, a := range s.assets {
		assets[i] = strconv.FormatInt(a, 10)
	}
	entries := make([]string, len(s.posted))
	for i, p := range s.posted {
		entries[i] = strconv.FormatInt(p.ID, 10)
	}
	f := []telemetry.Field{telemetry.Int("reward_instance", s.ent.ID), telemetry.Int("quest_instance_id", s.in.ID),
		telemetry.String("quest_id", s.in.QuestID), telemetry.String("reward_bundle", s.b.ID),
		telemetry.String("settlement_event_id", s.root), telemetry.String("assets", strings.Join(assets, ",")),
		telemetry.String("wallet_entries", strings.Join(entries, ",")), telemetry.Int("cultivation", s.cult)}
	if s.claim != 0 {
		f = append(f, telemetry.Int("pending_claim_id", s.claim))
	}
	return telemetry.Event{Name: EventClaimed, Class: telemetry.ClassBusiness, OccurredUnixMs: s.w.Now.UnixMilli(),
		Character: s.w.Cmd.Actor, Account: s.w.Cmd.Account, RequestID: s.w.Cmd.RequestID, RootEventID: s.root,
		TestMarked: s.test, Fields: f}
}

// views are the bag, the quest bag, the wallets and, when an entry went to
// the stash, the stash.
func (s *settle) views(ctx context.Context) (*pb.AssetViewSync, error) {
	v, err := assetview.Containers(ctx, s.w.Tx, s.w.Cmd.Actor, s.w.Cmd.Account,
		[]pb.ContainerKind{pb.ContainerKind_CONTAINER_KIND_BAG, pb.ContainerKind_CONTAINER_KIND_QUEST_BAG})
	if err != nil {
		return nil, fmt.Errorf("reward: views: %w", err)
	}
	wv, err := assetview.Wallets(ctx, s.w.Tx, s.w.Cmd.Actor, s.w.Cmd.Account)
	if err != nil {
		return nil, fmt.Errorf("reward: views: %w", err)
	}
	v.Wallets = wv.GetWallets()
	if s.claim != 0 {
		if err := pendingInto(ctx, s.w.Tx, v, s.w.Cmd.Actor, s.rules); err != nil {
			return nil, err
		}
	}
	return v, nil
}
