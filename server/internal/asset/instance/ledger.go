package instance

import (
	"context"
	"fmt"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Ledger event types of item_events (persist README §8.10.2).
const (
	evCreated   = "CREATED"
	evMoved     = "MOVED"
	evSplit     = "SPLIT"
	evMerged    = "MERGED"
	evConsumed  = "CONSUMED"
	evDestroyed = "DESTROYED"
)

// Telemetry event names (06_data/03 §5).
const (
	EventCreated   = "asset.instance.created"
	EventMoved     = "asset.instance.moved"
	EventDestroyed = "asset.instance.destroyed"
	// EventMergedIn: newly produced pieces added to an existing stack (ISS-278).
	EventMergedIn = "asset.instance.merged_in"
)

// step is one ledger row: an instance going from one place and amount to
// another under the op's request and root event.
type step struct {
	itemID     int64
	kind       string
	from       *Place // nil for CREATED
	to         Place
	amountFrom int64
	amountTo   int64
}

// writeStep appends one ledger row stamped with the op's request, root
// event, business reference, configuration hash and clock reading.
func writeStep(ctx context.Context, st Store, op *Op, s step) error {
	err := st.Ledger(ctx, LedgerRow{
		EventID: int64(op.IDs.Next()), ItemID: s.itemID, Seq: op.nextSeq(s.itemID), Type: s.kind,
		From: s.from, To: s.to, AmountBefore: s.amountFrom, AmountAfter: s.amountTo,
		RequestID: op.RequestID, RootEventID: op.RootEventID, BusinessType: op.BusinessType,
		BusinessID: op.BusinessID, Reason: op.Reason, ConfigHash: op.ConfigHash, CreatedAt: op.Now,
	})
	if err != nil {
		return fmt.Errorf("instance: ledger %s for item %d: %w", s.kind, s.itemID, err)
	}
	return nil
}

// owner renders an owner for events: "char:<id>", "acct:<id>" or "".
func owner(p Place) string {
	switch {
	case p.OwnerChar != 0:
		return "char:" + strconv.FormatInt(p.OwnerChar, 10)
	case p.OwnerAccount != 0:
		return "acct:" + strconv.FormatInt(p.OwnerAccount, 10)
	}
	return ""
}

func emitCreated(op *Op, it Item, eq *Equipment) {
	quality, lineage, vein := "", "", false
	if eq != nil {
		quality, vein = eq.QualityID, eq.VeinTaxRightRef != 0
		for i, l := range eq.Lineage {
			if i > 0 {
				lineage += ","
			}
			lineage += strconv.FormatInt(l, 10)
		}
	}
	op.emit(EventCreated, it,
		telemetry.String("instance_id", strconv.FormatInt(it.ID, 10)), telemetry.String("template", it.TemplateID),
		telemetry.String("quality", quality), telemetry.String("binding", string(it.Binding)),
		telemetry.String("lineage", lineage), telemetry.String("source_ref", it.RootEventID),
		telemetry.String("source_type", op.eventSource(it)), telemetry.String("map_id", it.Source.MapID),
		telemetry.Bool("vein_tax_right", vein))
}

func emitMoved(op *Op, it Item, from, to Place, quantity int64) {
	op.emit(EventMoved, it,
		telemetry.String("instance_id", strconv.FormatInt(it.ID, 10)),
		telemetry.String("from_location", string(from.Location)), telemetry.String("to_location", string(to.Location)),
		telemetry.Int("quantity", quantity), telemetry.String("owner_before", owner(from)),
		telemetry.String("owner_after", owner(to)))
}

// emitMergedIn queues asset.instance.merged_in (ISS-278): quantity is the
// amount added, source_ref the producing root event, state_version the
// stack's version after the merge; request_id + instance_id + state_version
// is the deduplication key.
func emitMergedIn(op *Op, it Item, quantity int64, sourceType string) {
	op.emit(EventMergedIn, it,
		telemetry.String("instance_id", strconv.FormatInt(it.ID, 10)), telemetry.String("template", it.TemplateID),
		telemetry.Int("quantity", quantity), telemetry.String("source_type", sourceType),
		telemetry.String("source_ref", op.RootEventID), telemetry.String("request_id", op.RequestID),
		telemetry.Int("state_version", it.Version))
}

func emitDestroyed(op *Op, it Item, reason string) {
	op.emit(EventDestroyed, it,
		telemetry.String("instance_id", strconv.FormatInt(it.ID, 10)), telemetry.String("reason", reason),
		telemetry.String("outputs", ""), telemetry.String("case_id", ""))
}
