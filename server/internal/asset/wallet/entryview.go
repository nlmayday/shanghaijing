package wallet

import (
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// reasonOfBusiness maps a business_type to the reason the client shows
// (P2-C12b, WalletEntryView.reason). TestReasonCoversBusinessTypesInUse
// fails when a business type the server posts with is missing here.
var reasonOfBusiness = map[string]pb.WalletEntryReason{
	"KILL_SETTLEMENT": pb.WalletEntryReason_WALLET_ENTRY_REASON_KILL,
	"QUEST_REWARD":    pb.WalletEntryReason_WALLET_ENTRY_REASON_QUEST_REWARD,
	"TUTORIAL_REWARD": pb.WalletEntryReason_WALLET_ENTRY_REASON_TUTORIAL_REWARD,
	"SHOP_BUY":        pb.WalletEntryReason_WALLET_ENTRY_REASON_SHOP_BUY,
	"SHOP_BUY_UNDO":   pb.WalletEntryReason_WALLET_ENTRY_REASON_SHOP_BUY_UNDO,
	"SHOP_SELL":       pb.WalletEntryReason_WALLET_ENTRY_REASON_SHOP_SELL,
	"SHOP_BUYBACK":    pb.WalletEntryReason_WALLET_ENTRY_REASON_SHOP_BUYBACK,
	"TELEPORT":        pb.WalletEntryReason_WALLET_ENTRY_REASON_TELEPORT_FEE,
	"MANUAL_SWITCH":   pb.WalletEntryReason_WALLET_ENTRY_REASON_MANUAL_SWITCH_FEE,
	"GM_GRANT":        pb.WalletEntryReason_WALLET_ENTRY_REASON_GM_GRANT,
	"COMPENSATION":    pb.WalletEntryReason_WALLET_ENTRY_REASON_COMPENSATION,
	BusinessReversal:  pb.WalletEntryReason_WALLET_ENTRY_REASON_REVERSAL,
}

// Reason is the protocol reason of an entry. A COMPENSATION source wins
// over the business type; a reversal reads the class it reverses in (the
// shop undo reverses a SINK / NPC_SHOP purchase, the buyback a
// VENDOR_SALE); a GM or TEST source with an unknown business is a GM
// grant. Anything else unknown is UNSPECIFIED.
func Reason(e Entry) pb.WalletEntryReason {
	if e.Source == SourceCompensation {
		return pb.WalletEntryReason_WALLET_ENTRY_REASON_COMPENSATION
	}
	if e.BusinessType == BusinessReversal {
		switch {
		case e.Source == SourceSink && e.SinkSubclass == SinkNPCShop:
			return pb.WalletEntryReason_WALLET_ENTRY_REASON_SHOP_BUY_UNDO
		case e.Source == SourceVendorSale:
			return pb.WalletEntryReason_WALLET_ENTRY_REASON_SHOP_BUYBACK
		}
	}
	if r, ok := reasonOfBusiness[e.BusinessType]; ok {
		return r
	}
	if e.Source.TestMarked() {
		return pb.WalletEntryReason_WALLET_ENTRY_REASON_GM_GRANT
	}
	return pb.WalletEntryReason_WALLET_ENTRY_REASON_UNSPECIFIED
}

// sourceProto is the protocol value of a source class.
func sourceProto(s SourceClass) pb.SourceClass {
	return pb.SourceClass(pb.SourceClass_value["SOURCE_CLASS_"+string(s)])
}

// EntryView is the WalletEntryView of one ledger row (P2-C12b).
// counterparty_ref is the monster template of a kill, empty otherwise;
// source_name_key is left for the domain that knows it (the quest name of
// a quest reward).
func EntryView(e Entry) *pb.WalletEntryView {
	dir := pb.WalletDirection_WALLET_DIRECTION_GAIN
	if e.Direction == Debit {
		dir = pb.WalletDirection_WALLET_DIRECTION_LOSS
	}
	reason := Reason(e)
	v := &pb.WalletEntryView{EntryId: e.ID, CurrencyId: e.Currency, Direction: dir, Amount: e.Amount,
		BalanceAfter: e.BalanceAfter, SourceClass: sourceProto(e.Source), Reason: reason, RequestId: e.RequestID,
		RootEventId: e.RootEventID}
	if !e.CreatedAt.IsZero() {
		v.CreatedAtUnixMs = e.CreatedAt.UnixMilli()
	}
	if reason == pb.WalletEntryReason_WALLET_ENTRY_REASON_KILL {
		v.CounterpartyRef = e.Counterparty
	}
	return v
}

// EntryViews are the views of posted rows, in order; nil for none.
func EntryViews(ps []Posted) []*pb.WalletEntryView {
	if len(ps) == 0 {
		return nil
	}
	out := make([]*pb.WalletEntryView, len(ps))
	for i, p := range ps {
		out[i] = EntryView(p.Entry)
	}
	return out
}
