package loot

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/persist/lootdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// EventCultivationChanged is the BUSINESS event of a committed cultivation
// entry (06_data/03 §7; telemetry/events.yaml).
const EventCultivationChanged = "progress.cultivation.changed"

// cultivationSourceKill is the event's source of kill cultivation.
const cultivationSourceKill = "KILL"

// killLeg is the leg of a recipient's kill entries: char:<id>:kill.
func killLeg(character int64) string { return "char:" + strconv.FormatInt(character, 10) + ":kill" }

// postStone credits each recipient's spirit stone (source NATURAL) in the
// settlement transaction; wallets lock in ascending ID order (PostIn).
func (s *Service) postStone(ctx context.Context, q pgx.Tx, p lootplan.Plan, grants []lootplan.Grant,
	recips map[int64]recipient) ([]wallet.Posted, error) {
	wtx := walletdb.WithTx(q)
	marks := wallet.TestMarks{}
	var ps []wallet.Posting
	for _, g := range grants {
		if g.SpiritStone == 0 {
			continue
		}
		wl, err := s.d.Ledger.OpenCharacterWallet(ctx, wtx, g.CharacterID, g.CurrencyID)
		if err != nil {
			return nil, fmt.Errorf("loot: wallet of %d: %w", g.CharacterID, err)
		}
		marks[wl.ID] = recips[g.CharacterID].test
		ps = append(ps, wallet.Posting{WalletID: wl.ID, Direction: wallet.Credit, Amount: g.SpiritStone,
			BusinessType: BusinessKill, BusinessID: p.DeathEvent.String(), Leg: killLeg(g.CharacterID),
			Counterparty: p.Source.MonsterTemplateID, Source: wallet.SourceNatural,
			RequestID: p.DeathEvent.RootEvent(), RootEventID: p.DeathEvent.RootEvent(), ConfigHash: p.ConfigHash,
			MapID: p.Source.MapID})
	}
	if len(ps) == 0 {
		return nil, nil
	}
	posted, err := s.d.Ledger.PostIn(ctx, wtx, marks, ps...)
	if err != nil {
		return nil, fmt.Errorf("loot: spirit stone of %s: %w", p.DeathEvent, err)
	}
	return posted, nil
}

// postCultivation writes each recipient's cultivation entry, in ascending
// character order. Every multiplier zone is 1 in P2 (P2 README §2).
func (s *Service) postCultivation(ctx context.Context, q pgx.Tx, p lootplan.Plan, grants []lootplan.Grant,
	now time.Time) ([]cultivated, error) {
	gs := slices.Clone(grants)
	slices.SortFunc(gs, func(a, b lootplan.Grant) int { return cmp.Compare(a.CharacterID, b.CharacterID) })
	var out []cultivated
	for _, g := range gs {
		if g.Cultivation == 0 {
			continue
		}
		c := lootdb.Cultivation{EntryID: int64(s.d.IDs.Next()),
			CharacterID: g.CharacterID, Amount: g.Cultivation, BaseAmount: g.Cultivation, Multipliers: []byte(`{}`),
			Source: cultivationSourceKill, BusinessType: BusinessKill, BusinessID: p.DeathEvent.String(),
			Leg: killLeg(g.CharacterID), SourceClass: sourceNatural, RequestID: p.DeathEvent.RootEvent(),
			RootEventID: p.DeathEvent.RootEvent(), ConfigHash: p.ConfigHash, CreatedAt: now}
		if s.d.Cultivator != nil {
			posted, evs, err := s.d.Cultivator.Credit(ctx, q, c)
			if err != nil {
				return nil, fmt.Errorf("loot: cultivation of %d: %w", g.CharacterID, err)
			}
			out = append(out, cultivated{character: g.CharacterID, offered: c.Amount, events: evs, posted: posted})
			continue
		}
		posted, err := lootdb.AddCultivation(ctx, q, c)
		if err != nil {
			return nil, err
		}
		out = append(out, cultivated{character: g.CharacterID, offered: c.Amount,
			events: []telemetry.Event{cultivationEvent(posted)}, posted: posted})
	}
	return out, nil
}

// cultivated is one recipient's posted cultivation and its events.
type cultivated struct {
	character int64
	offered   int64 // the entry's amount before a cap (offered_amount)
	posted    lootdb.Posted
	events    []telemetry.Event
}

// credits are the committed cultivation entries as the settlement result
// tells them (P2-B09c): posted.Amount reached the character, offered is
// the grant. In character order, as postCultivation posts them.
func credits(cs []cultivated) []lootplan.CultivationCredit {
	if len(cs) == 0 {
		return nil
	}
	out := make([]lootplan.CultivationCredit, 0, len(cs))
	for _, c := range cs {
		out = append(out, lootplan.CultivationCredit{CharacterID: c.character, Amount: c.posted.Amount, Offered: c.offered})
	}
	return out
}

// cultivationEvent is progress.cultivation.changed of an entry posted
// without the cultivator (no node movement).
func cultivationEvent(c lootdb.Posted) telemetry.Event {
	return telemetry.Event{Name: EventCultivationChanged, Class: telemetry.ClassBusiness,
		OccurredUnixMs: c.CreatedAt.UnixMilli(), Character: c.CharacterID, RequestID: c.RequestID,
		RootEventID: c.RootEventID, Fields: []telemetry.Field{
			telemetry.Int("amount", c.Amount), telemetry.Int("base_amount", c.BaseAmount),
			telemetry.Int("before", c.Before), telemetry.Int("after", c.After),
			telemetry.String("source", cultivationSourceKill), telemetry.String("budget_id", ""),
			telemetry.Int("node_before", int64(c.NodeBefore)), telemetry.Int("node_after", int64(c.NodeAfter)),
		}}
}

// writeAudit writes one kill_loot_audit row per draw: roll_path is the
// whole rules/loot.Roll, filters its eligibility rule and filtered pool.
func writeAudit(ctx context.Context, q pgx.Tx, p lootplan.Plan, now time.Time) error {
	for _, r := range p.Rolls {
		path, err := json.Marshal(r.Roll)
		if err != nil {
			return fmt.Errorf("loot: roll path %d: %w", r.DrawSeq, err)
		}
		filters, err := json.Marshal(map[string]string{"eligible_rule": r.Roll.EligibleRule,
			"filtered_pool_hash": r.Roll.FilteredPoolHash})
		if err != nil {
			return fmt.Errorf("loot: filters %d: %w", r.DrawSeq, err)
		}
		if err := lootdb.InsertAudit(ctx, q, lootdb.Audit{DeathEvent: p.DeathEvent.String(), DrawSeq: r.DrawSeq,
			Kind: r.Kind, RollPath: path, Filters: filters, ResultItemID: r.ResultItemID,
			Recipient: r.RecipientCharacterID, DropID: r.DropID, CreatedAt: now}); err != nil {
			return err
		}
	}
	return nil
}

// announceSettled emits the committed settlement's events: one created
// per instance, the wallet entries, the cultivation changes.
func (s *Service) announceSettled(out settled) {
	for _, ev := range out.op.Events() {
		s.emit(ev)
	}
	s.d.Ledger.Announce(out.wallet)
	for _, c := range out.cultivated {
		r := out.recipients[c.character]
		for _, ev := range c.events {
			ev.Account, ev.TestMarked = r.account, r.test
			s.emit(ev)
		}
	}
	for _, ev := range out.hooked {
		s.emit(ev)
	}
}
