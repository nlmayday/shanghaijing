package transport

import (
	"context"
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/landmarkdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/relocdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// The fee entry is a consumption: class SINK, subclass SERVICE_FEE, the
// class every NPC service fee uses (ISS-280③; persist/README.md §8.8).
const (
	feeSource   = wallet.SourceSink
	feeSubclass = wallet.SinkServiceFee
)

// run is the TELEPORT transaction body.
func (h handler) run(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	body := w.Cmd.Body.GetTeleport()
	r, ok := h.d.Routes.Route(body.GetDestinationId())
	if !ok {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT), nil
	}
	if !r.Open {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_TELEPORT_NOT_OPEN), nil
	}
	if r.DiscoveryRequired {
		found, err := landmarkdb.IsActivated(ctx, w.Tx, w.Cmd.Actor, r.Landmark)
		if err != nil {
			return tx.Outcome{}, err
		}
		if !found {
			return tx.Reject(pb.ErrorCode_ERROR_CODE_TELEPORT_NOT_DISCOVERED), nil
		}
	}
	fee, err := Fee(r)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("transport: route %s: %w", r.ID, err)
	}
	if body.GetExpectedPrice() != fee || body.GetCurrencyId() != r.Currency {
		return tx.Reject(pb.ErrorCode_ERROR_CODE_TELEPORT_PRICE_CHANGED), nil
	}
	x, y, ok := h.d.Landings.Landing(r.Destination, r.Spawn)
	if !ok {
		return tx.FailFinal(pb.ErrorCode_ERROR_CODE_WORLD_MAP_UNAVAILABLE), nil
	}
	test, err := h.d.Tests.IsTestAccount(ctx, w.Cmd.Account)
	if err != nil {
		return tx.Outcome{}, fmt.Errorf("transport: test mark of account %d: %w", w.Cmd.Account, err)
	}
	posted, out, err := h.charge(ctx, w, r, fee, test)
	if out != nil || err != nil {
		return deref(out), err
	}
	if out, err := move(ctx, w, r, x, y); out != nil || err != nil {
		return deref(out), err
	}
	views, err := assetview.Wallets(ctx, w.Tx, w.Cmd.Actor, w.Cmd.Account)
	if err != nil {
		return tx.Outcome{}, err
	}
	if len(posted) > 0 {
		w.AfterCommit(func() { h.d.Ledger.Announce(posted) })
	}
	w.Emit(tripEvent(w, r, fee, test))
	done := tx.Success(views)
	done.Costs = h.d.Ledger.Grants(posted) // the fee line (P2-B11b)
	done.WalletEntries = wallet.EntryViews(posted)
	return done, nil
}

// tripEvent is the transport.trip.completed of a committed teleport; the
// executor emits it only after the commit, and never on a replay.
func tripEvent(w *tx.Work, r bind.TransportRoute, fee int64, test bool) telemetry.Event {
	return telemetry.Event{Name: EventTripCompleted, Class: telemetry.ClassDomain, Character: w.Cmd.Actor,
		RequestID: w.Cmd.RequestID, TestMarked: test, Fields: []telemetry.Field{
			telemetry.String("route_id", r.ID), telemetry.String("from_map", r.Origin),
			telemetry.String("to_map", r.Destination), telemetry.Int("fee", fee),
			telemetry.String("risk_id", r.Risk), telemetry.String("request_id", w.Cmd.RequestID),
		}}
}

// Fee is the route's fee now (econ.TeleportFee over the bound inputs).
func Fee(r bind.TransportRoute) (int64, error) { return econ.TeleportFee(r.BaseCost, r.Radicand) }

// charge debits the fee in w's transaction; out is the refusal when the
// balance, less the other in-flight commands' reservations, is short.
func (h handler) charge(ctx context.Context, w *tx.Work, r bind.TransportRoute, fee int64, test bool) ([]wallet.Posted, *tx.Outcome, error) {
	if fee == 0 {
		return nil, nil, nil
	}
	wtx := walletdb.WithTx(w.Tx)
	wl, err := h.d.Ledger.OpenCharacterWallet(ctx, wtx, w.Cmd.Actor, r.Currency)
	if err != nil {
		return nil, nil, err
	}
	if wl.Balance-w.Cmd.Reserved[r.Currency] < fee {
		return nil, refusal(pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT), nil
	}
	p := wallet.Posting{WalletID: wl.ID, Direction: wallet.Debit, Amount: fee,
		BusinessType: tx.OperationName(w.Cmd.Operation), BusinessID: w.Cmd.RequestID,
		Leg: fmt.Sprintf("char:%d:fee", w.Cmd.Actor), Counterparty: r.ID, Source: feeSource, SinkSubclass: feeSubclass,
		RequestID: w.Cmd.RequestID, RootEventID: w.RootEventID, ConfigHash: w.ConfigHash, MapID: r.Origin}
	posted, err := h.d.Ledger.PostIn(ctx, wtx, wallet.TestMarks{wl.ID: test}, p)
	if errors.Is(err, wallet.ErrInsufficientFunds) {
		return nil, refusal(pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT), nil
	}
	return posted, nil, err
}

// move commits the character's map and landing point in w's transaction
// (the position transaction, P2-S04); its refusals are the command's.
func move(ctx context.Context, w *tx.Work, r bind.TransportRoute, x, y int32) (*tx.Outcome, error) {
	_, err := relocdb.RelocateIn(ctx, w.Tx, w.Now, port.Relocation{Character: port.CharacterID(w.Cmd.Actor),
		RequestID: w.Cmd.RequestID, Reason: pb.MapTransferReason_MAP_TRANSFER_REASON_TELEPORT,
		From: port.MapID(r.Origin), To: port.MapID(r.Destination), PosXMM: x, PosYMM: y})
	var pe *port.Error
	if errors.As(err, &pe) {
		return refusal(pe.Code), nil
	}
	return nil, err
}

func refusal(code pb.ErrorCode) *tx.Outcome {
	out := tx.Reject(code)
	return &out
}

func deref(o *tx.Outcome) tx.Outcome {
	if o == nil {
		return tx.Outcome{}
	}
	return *o
}
