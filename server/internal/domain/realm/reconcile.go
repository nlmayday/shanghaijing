package realm

import (
	"context"
	"fmt"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist/progressdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// The threshold resettle's cultivation entry (P2-B09c a), 总指挥
// 2026-12-15; 00042): when a lowered threshold settles a character again
// and a boundary or the last node cuts cultivation off, the cut leaves as a
// negative entry of this business and source class.
const (
	AdjustBusiness = "THRESHOLD_RESETTLE"
	AdjustClass    = "ADJUST"
)

// Reconciliation is the ledger identity of one character (persist README
// §8.10.6): Posted, the sum of its cultivation entries, equals Held, the
// requirements of the minor nodes passed plus the cultivation inside the
// current node, under the bound thresholds. Legacy marks a character with
// entries written before 00042; those are not judged (b), 总指挥
// 2026-12-15).
type Reconciliation struct {
	Posted, Held int64
	Legacy       bool
}

// OK reports whether the identity holds or the character is not judged.
func (r Reconciliation) OK() bool { return r.Legacy || r.Posted == r.Held }

// Reconcile reads character's entries and progress and checks the identity.
func (r Rules) Reconcile(ctx context.Context, q progressdb.Querier, character int64) (Reconciliation, error) {
	l, err := progressdb.LedgerOf(ctx, q, character)
	if err != nil {
		return Reconciliation{}, err
	}
	row, _, err := progressdb.Read(ctx, q, character)
	if err != nil {
		return Reconciliation{}, err
	}
	held, err := rrealm.Held(r.Params, rrealm.Progress{Node: build.Node(row.Node), Cultivation: row.Cultivation})
	if err != nil {
		return Reconciliation{}, fmt.Errorf("realm: held of %d: %w", character, err)
	}
	return Reconciliation{Posted: l.Sum, Held: held, Legacy: l.Legacy}, nil
}

// adjust writes the cut of a threshold resettle (a), 总指挥 2026-12-15):
// a.settled is the settled progress and its Capped what the boundary or
// the last node cut off; nothing is written when nothing was cut. The
// entry sits at the settled node: before is the value the cut came from,
// after the kept one. a.business is the business and request ID (the
// Reader's resettle key or the breakthrough command's request ID).
func adjust(ctx context.Context, q progressdb.Querier, a adjustment) error {
	if a.settled.Capped == 0 {
		return nil
	}
	node := int(a.settled.Node)
	return progressdb.InsertEntry(ctx, q, progressdb.Entry{EntryID: a.entryID, CharacterID: a.character,
		Amount: -a.settled.Capped, OfferedAmount: -a.settled.Capped, Multipliers: []byte(`{}`),
		Before: a.settled.Cultivation + a.settled.Capped, After: a.settled.Cultivation, NodeBefore: node, NodeAfter: node,
		BusinessType: AdjustBusiness, BusinessID: a.business, Leg: fmt.Sprintf("char:%d:resettle", a.character),
		SourceClass: AdjustClass, RequestID: a.business, RootEventID: a.root, ConfigHash: a.configHash, CreatedAt: a.at})
}

// adjustment is what an ADJUST entry carries.
type adjustment struct {
	entryID, character int64
	settled            rrealm.Settled
	business, root     string
	configHash         string
	at                 time.Time
}
