package wallet

import "github.com/nlmayday/shanghaijing/server/internal/telemetry"

// EventEntryPosted is the event of one committed entry (06_data/03 §6).
const EventEntryPosted = "wallet.entry.posted"

// Announce emits wallet.entry.posted for committed entries. Call it only
// after the transaction that wrote them has committed. The ledger is the
// fact; a rejected event (saturated business queue) is logged, never
// retried by changing the ledger.
func (l *Ledger) Announce(posted []Posted) {
	for _, p := range posted {
		if err := l.events.Emit(entryEvent(p)); err != nil {
			l.log.Warn("wallet: wallet.entry.posted not emitted", "entry_id", p.ID, "request_id", p.RequestID,
				"wallet_id", p.WalletID, "err", err)
		}
	}
}

// entryEvent builds the event with the catalogue fields of 06_data/03 §6.
// sub_account is empty until escrow sub-accounts arrive (P5).
func entryEvent(p Posted) telemetry.Event {
	ev := telemetry.Event{
		Name: EventEntryPosted, Class: telemetry.ClassBusiness, OccurredUnixMs: p.CreatedAt.UnixMilli(),
		Account: p.AccountID, RequestID: p.RequestID, RootEventID: p.RootEventID,
		TestMarked: p.OwnerTest || p.Source.TestMarked(),
		Fields: []telemetry.Field{
			telemetry.Int("entry_id", p.ID),
			telemetry.String("wallet_owner_type", string(p.OwnerKind)),
			telemetry.Int("wallet_owner_id", p.OwnerID),
			telemetry.String("sub_account", ""),
			telemetry.String("currency", p.Currency),
			telemetry.String("direction", string(p.Direction)),
			telemetry.Int("amount", p.Amount),
			telemetry.Int("balance_before", p.BalanceBefore),
			telemetry.Int("balance_after", p.BalanceAfter),
			telemetry.String("business_type", p.BusinessType),
			telemetry.String("business_id", p.BusinessID),
			telemetry.String("leg", p.Leg),
			telemetry.String("counterparty", p.Counterparty),
			telemetry.String("map_id", p.MapID),
			telemetry.String("source_class", string(p.Source)),
		},
	}
	// A sale's proceeds also name the sold instance's source class
	// (ISS-306①), so analysis can count them into that source's account.
	if p.Origin != "" {
		ev.Fields = append(ev.Fields, telemetry.String("origin_source_class", p.Origin))
	}
	if p.OwnerKind == OwnerCharacter {
		ev.Character = p.OwnerID
	}
	return ev
}
