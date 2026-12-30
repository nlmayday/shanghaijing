package loot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/lootdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// BusinessKill is the business_type of a settlement's wallet, cultivation
// and instance ledger rows; the business_id is the death event ID.
const BusinessKill = "KILL_SETTLEMENT"

// errReplay: another transaction settled the death first.
var errReplay = errors.New("loot: death already settled")

// recipient is a grant's character as resolved before the transaction.
type recipient struct {
	account int64
	test    bool
}

// settled is a committed settlement and what is announced after it.
type settled struct {
	result     lootplan.SettleResult
	op         *instance.Op
	wallet     []wallet.Posted
	cultivated []cultivated
	hooked     []telemetry.Event // the kill hook's events, complete
	recipients map[int64]recipient
}

// SettleKill commits a death's plan in one transaction (port.KillSettler).
// A death already settled returns the stored result with Replayed set,
// whatever the resent plan holds; PlanMismatch flags a different hash and
// the first plan stays. A plan that fails the structural or configuration
// check is a *Refusal and writes nothing. Any other error leaves the
// outcome unknown: resend the same plan.
func (s *Service) SettleKill(ctx context.Context, p lootplan.Plan) (lootplan.SettleResult, error) {
	if p.DeathEvent == 0 {
		return lootplan.SettleResult{}, refuse(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "plan without death event")
	}
	if res, found, err := s.replay(ctx, p); err != nil || found {
		return res, err
	}
	if err := s.check(p); err != nil {
		return lootplan.SettleResult{}, err
	}
	recips, err := s.recipients(ctx, p.Grants)
	if err != nil {
		return lootplan.SettleResult{}, err
	}
	test, err := s.killIsTest(ctx, p, recips)
	if err != nil {
		return lootplan.SettleResult{}, err
	}
	view, err := s.viewOf(ctx, p, recips)
	if err != nil {
		return lootplan.SettleResult{}, err
	}
	test = test || p.Source.GMSpawned // ISS-411②
	var out settled
	err = s.inTx(ctx, func(ctx context.Context, q pgx.Tx) error {
		var werr error
		out, werr = s.write(ctx, q, p, recips, test, view)
		return werr
	})
	if errors.Is(err, errReplay) {
		res, _, rerr := s.replay(ctx, p)
		return res, rerr
	}
	if err != nil {
		return lootplan.SettleResult{}, err
	}
	s.announceSettled(out)
	return out.result, nil
}

// replay answers a death that already has a settlement.
func (s *Service) replay(ctx context.Context, p lootplan.Plan) (lootplan.SettleResult, bool, error) {
	st, found, err := lootdb.LoadSettlement(ctx, s.d.Pool, p.DeathEvent.String())
	if err != nil || !found {
		return lootplan.SettleResult{}, false, err
	}
	cult, err := lootdb.Credits(ctx, s.d.Pool, BusinessKill, p.DeathEvent.String())
	if err != nil {
		return lootplan.SettleResult{}, false, err
	}
	stone, err := walletdb.BusinessEntries(ctx, s.d.Pool, BusinessKill, p.DeathEvent.String())
	if err != nil {
		return lootplan.SettleResult{}, false, err
	}
	res := lootplan.SettleResult{DeathEvent: p.DeathEvent, Replayed: true, PlanMismatch: st.PlanHash != p.PlanHash,
		CommittedAtUnixMs: st.CommittedAt.UnixMilli(), Drops: st.Drops, Cultivation: cult, Wallet: storedCredits(stone)}
	if res.PlanMismatch {
		s.d.Log.Warn("loot: resent plan differs from the settled one", slog.String("death_event_id", p.DeathEvent.String()),
			slog.String("stored_hash", st.PlanHash), slog.String("resent_hash", p.PlanHash))
	}
	return res, true, nil
}

// check refuses a plan whose structure, hash, sources or configuration
// are wrong (P2-B06: refused whole, nothing written).
func (s *Service) check(p lootplan.Plan) error {
	death := p.DeathEvent.String()
	if err := p.Validate(); err != nil {
		return refuse(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "death %s: %v", death, err)
	}
	h, err := p.Hash()
	if err != nil {
		return refuse(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "death %s: %v", death, err)
	}
	if h != p.PlanHash {
		return refuse(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "death %s: plan hash %q, content %q", death, p.PlanHash, h)
	}
	if err := checkSource(p); err != nil {
		return refuse(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "death %s: %v", death, err)
	}
	if err := s.d.Catalog.CheckPlan(p); err != nil {
		return refuse(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "death %s: %v", death, err)
	}
	return nil
}

// recipients resolves each grant's account and test mark before the
// transaction (the account reads go through the pool; wallet.TestAccounts).
func (s *Service) recipients(ctx context.Context, gs []lootplan.Grant) (map[int64]recipient, error) {
	out := make(map[int64]recipient, len(gs))
	for _, g := range gs {
		acct, err := s.d.Accounts.AccountOf(ctx, g.CharacterID)
		if err != nil {
			return nil, fmt.Errorf("loot: account of %d: %w", g.CharacterID, err)
		}
		if acct == 0 {
			return nil, refuse(pb.ErrorCode_ERROR_CODE_CHARACTER_NOT_FOUND, "grant to character %d", g.CharacterID)
		}
		test, err := s.d.Tests.IsTestAccount(ctx, acct)
		if err != nil {
			return nil, fmt.Errorf("loot: test mark of account %d: %w", acct, err)
		}
		out[g.CharacterID] = recipient{account: acct, test: test}
	}
	return out, nil
}

// write is the settlement transaction's body.
// test: the death belongs to a test account or a GM-spawned monster, so
// its drops are test-marked; v: the grants and kill-hook characters it
// writes (gmspawn.go).
func (s *Service) write(ctx context.Context, q pgx.Tx, p lootplan.Plan, recips map[int64]recipient,
	test bool, v gmView) (settled, error) {
	now := s.d.Clock.Now()
	out := settled{recipients: recips, result: lootplan.SettleResult{DeathEvent: p.DeathEvent,
		CommittedAtUnixMs: now.UnixMilli()}}
	row, err := settlementRow(p, now)
	if err != nil {
		return out, err
	}
	inserted, err := lootdb.InsertSettlement(ctx, q, row)
	if err != nil {
		return out, err
	}
	if !inserted {
		return out, errReplay
	}
	if out.op, out.result.Drops, err = s.createDrops(ctx, q, p, now, test); err != nil {
		return out, err
	}
	if out.wallet, err = s.postStone(ctx, q, p, v.grants, recips); err != nil {
		return out, err
	}
	out.result.Wallet = walletCredits(out.wallet)
	if out.cultivated, err = s.postCultivation(ctx, q, p, v.grants, now); err != nil {
		return out, err
	}
	out.result.Cultivation = credits(out.cultivated)
	if err := writeAudit(ctx, q, p, now); err != nil {
		return out, err
	}
	if s.d.KillHook != nil {
		set := Settled{DeathEvent: row.DeathEvent, MonsterID: p.Source.MonsterTemplateID, MapID: p.Source.MapID,
			Eligible: v.eligible, Rewardless: rewardless(p), At: now}
		if out.hooked, err = s.d.KillHook.OnKill(ctx, q, set); err != nil {
			return out, fmt.Errorf("loot: kill hook of %s: %w", row.DeathEvent, err)
		}
	}
	return out, nil
}

// walletCredits are the result's view of the posted spirit stone rows
// (character wallets: the owner is the character).
func walletCredits(ps []wallet.Posted) []lootplan.WalletCredit {
	out := make([]lootplan.WalletCredit, 0, len(ps))
	for _, p := range ps {
		out = append(out, lootplan.WalletCredit{CharacterID: p.OwnerID, Entry: wallet.EntryView(p.Entry)})
	}
	return out
}

// storedCredits are the same view of the rows a replay reads back.
func storedCredits(es []walletdb.OwnedEntry) []lootplan.WalletCredit {
	out := make([]lootplan.WalletCredit, 0, len(es))
	for _, e := range es {
		out = append(out, lootplan.WalletCredit{CharacterID: e.Character, Entry: wallet.EntryView(e.Entry)})
	}
	return out
}

// rewardless reports whether the plan grants nothing to anybody.
func rewardless(p lootplan.Plan) bool {
	if len(p.Drops) > 0 {
		return false
	}
	for _, g := range p.Grants {
		if g.SpiritStone > 0 || g.Cultivation > 0 {
			return false
		}
	}
	return true
}

func settlementRow(p lootplan.Plan, now time.Time) (lootdb.Settlement, error) {
	parts := p.Attribution.Participants
	if parts == nil {
		parts = []lootplan.Participant{}
	}
	pj, err := json.Marshal(parts)
	if err != nil {
		return lootdb.Settlement{}, fmt.Errorf("loot: participants: %w", err)
	}
	eligible := p.Attribution.Eligible
	if eligible == nil {
		eligible = []int64{}
	}
	qj, err := json.Marshal(map[string]any{"rule": p.Attribution.Rule, "eligible": eligible})
	if err != nil {
		return lootdb.Settlement{}, fmt.Errorf("loot: qualification: %w", err)
	}
	return lootdb.Settlement{DeathEvent: p.DeathEvent.String(), MapID: p.Source.MapID, MonsterID: p.Source.MonsterTemplateID,
		Node: p.Source.Node, SeedVersion: p.SeedVersion, Participants: pj, Qualification: qj, Owner: p.Attribution.Owner,
		PlanHash: p.PlanHash, ConfigHash: p.ConfigHash, KilledAt: time.UnixMilli(p.KilledAtUnixMs).UTC(), CommittedAt: now}, nil
}

// createDrops creates every instance on the ground with its drop row and,
// for equipment, the vendor liability accrued at generation (ISS-292).
func (s *Service) createDrops(ctx context.Context, q pgx.Tx, p lootplan.Plan, now time.Time, test bool) (*instance.Op,
	[]lootplan.DropStatus, error) {
	root := p.DeathEvent.RootEvent()
	op := &instance.Op{RequestID: root, RootEventID: root, BusinessType: BusinessKill, BusinessID: p.DeathEvent.String(),
		ConfigHash: p.ConfigHash, Now: now, IDs: s.d.IDs}
	st := itemdb.New(q)
	out := make([]lootplan.DropStatus, 0, len(p.Drops))
	for _, d := range p.Drops {
		d.Item.TestMark = d.Item.TestMark || test // ISS-407②: a test account's kill
		if _, err := instance.Create(ctx, st, op, d.Item, d.Equipment); err != nil {
			if errors.Is(err, instance.ErrBadInput) || errors.Is(err, instance.ErrRootEvent) {
				return nil, nil, refuse(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "drop %d: %v", d.DropID, err)
			}
			return nil, nil, fmt.Errorf("loot: create drop %d: %w", d.DropID, err)
		}
		if d.Equipment != nil {
			if err := lootdb.SetVendorLiability(ctx, q, d.Item.ID, d.VendorLiability); err != nil {
				return nil, nil, err
			}
		}
		row := dropRow(p, d, now)
		if err := lootdb.InsertDrop(ctx, q, row); err != nil {
			return nil, nil, err
		}
		out = append(out, lootplan.DropStatus{DropID: d.DropID, ItemID: d.Item.ID, State: row.State})
	}
	return op, out, nil
}

func dropRow(p lootplan.Plan, d lootplan.Drop, now time.Time) lootdb.Drop {
	r := lootdb.Drop{DropID: d.DropID, DeathEvent: p.DeathEvent.String(), DrawSeq: d.DrawSeq, ItemID: d.Item.ID,
		Kind: d.Kind, MapID: p.Source.MapID, MapInstance: p.Source.MapInstance, PosXMM: d.PosXMM, PosYMM: d.PosYMM,
		State: lootplan.StatePublic, Owner: d.Owner, ExpiresAt: time.UnixMilli(d.ExpiresAtUnixMs).UTC(),
		HighValue: d.HighValue, MonsterEntityID: int64(p.Source.MonsterEntityID), CreatedAt: now}
	if d.ProtectedUntilUnixMs > 0 {
		r.State, r.ProtectedUntil = lootplan.StateProtected, time.UnixMilli(d.ProtectedUntilUnixMs).UTC()
	}
	return r
}
