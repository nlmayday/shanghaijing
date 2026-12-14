package instance

import (
	"fmt"
	"strings"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Op is the context of one asset transaction: the command's request ID and
// root event (the command's own event for moves; the drop, quest or shop
// event that generates a new instance is the instance's RootEventID), the
// business reference, the configuration hash and the clock
// reading. Every ledger row and event written by the primitives carries it.
// One Op belongs to one transaction and one goroutine; it collects the
// events the caller emits after the commit succeeds, never before.
type Op struct {
	RequestID    string
	RootEventID  string
	BusinessType string
	BusinessID   string
	ConfigHash   string
	// Reason is the ledger rows' reason code (item_events.reason), empty for
	// none; today only refunds set it (ISS-275①: DEATH, LEFT_MAP, ...).
	Reason string
	// EventSourceType, when set, is the source_type of the
	// asset.instance.created events of this op instead of the instance's
	// own source class: the event source is kept apart from the instance
	// source (ISS-278: a refund keeps the original source_class, so its test
	// mark, while statistics see COMPENSATION, not new production).
	EventSourceType string
	Character       int64 // acting character for events; 0 for system transactions
	Account         int64
	Now             time.Time
	IDs             id.Generator // ledger event IDs

	seq    map[int64]int16
	events []telemetry.Event
}

// Events returns the events collected so far, for emission after commit.
func (o *Op) Events() []telemetry.Event { return append([]telemetry.Event(nil), o.events...) }

// rootKinds are the generating root event kinds a new instance may point to
// (06_data/03 §5: drops, quests, crafting, shops, activities, support
// restoration, migration; plus reward entitlements and the GM and test
// sources). Root event IDs are "<kind>:<ref>"; the format is provisional
// until the kill settlement contract fixes death event IDs (ISS-231).
var rootKinds = map[string]bool{
	"drop": true, "quest": true, "reward": true, "shop": true, "craft": true, "activity": true,
	"compensation": true, "migration": true, "gm": true, "test": true,
	// starter: the starter weapon grant, "starter:<character>:<grant>" (ISS-305①).
	"starter": true,
}

// ValidRootEvent checks a generating root event ID "<kind>:<ref>" with a
// registered kind and a non-blank reference (§3 invariant 6).
func ValidRootEvent(s string) error {
	kind, ref, ok := strings.Cut(s, ":")
	if !ok || !rootKinds[kind] || strings.TrimSpace(ref) == "" {
		return fmt.Errorf("%w: %q", ErrRootEvent, s)
	}
	return nil
}

func (o *Op) validate() error {
	switch {
	case o == nil || o.IDs == nil || o.Now.IsZero():
		return fmt.Errorf("%w: op without ID generator or clock reading", ErrBadInput)
	case o.RequestID == "" || o.ConfigHash == "" || strings.TrimSpace(o.RootEventID) == "":
		return fmt.Errorf("%w: op without request ID, root event or config hash", ErrBadInput)
	case o.EventSourceType != "" && !sourceClasses[o.EventSourceType]:
		return fmt.Errorf("%w: event source class %q", ErrBadInput, o.EventSourceType)
	}
	return nil
}

// eventSource is the source_type an event reports for it: the op's event
// source when set, else the instance's own source class.
func (o *Op) eventSource(it Item) string {
	if o.EventSourceType != "" {
		return o.EventSourceType
	}
	return it.Source.Class
}

// nextSeq numbers the ledger steps of this root event on one instance.
func (o *Op) nextSeq(itemID int64) int16 {
	if o.seq == nil {
		o.seq = map[int64]int16{}
	}
	o.seq[itemID]++
	return o.seq[itemID]
}

func (o *Op) emit(name string, it Item, fields ...telemetry.Field) {
	o.events = append(o.events, telemetry.Event{
		Name: name, Class: telemetry.ClassBusiness, OccurredUnixMs: o.Now.UnixMilli(),
		Character: o.Character, Account: o.Account, RequestID: o.RequestID, TestMarked: it.TestMarked(),
		RootEventID: o.RootEventID, Fields: fields,
	})
}
