package reward

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// RefundStash is the reward stash as the overflow of a refund that does
// not fit the bag (总指挥 2026-12-30: a refund that cannot fit must not be
// lost, it goes to pending claims). It is the sibling of StashDrop for a
// piece that does not exist yet: the refund creates it straight into a
// new stash entry, in the refund's own transaction.
type RefundStash struct {
	rules func() Rules
}

// NewRefundStash checks the dependency.
func NewRefundStash(rules func() Rules) (*RefundStash, error) {
	if rules == nil {
		return nil, errors.New("reward: NewRefundStash needs the rules")
	}
	return &RefundStash{rules: rules}, nil
}

// StashRefund implements domain/inventory.RefundOverflow: one new stash
// entry of the actor without an entitlement (AVAILABLE while the stash
// has room and nothing is queued, else DELIVERING, 15 §9.2), titled with
// the template's name, with one grant line; it then creates it (every
// attribute as given, its place set to the entry) through op, which
// writes the CREATED ledger row and queues the created event. Returns
// the stash view and the grant line.
func (s *RefundStash) StashRefund(ctx context.Context, w *tx.Work, op *instance.Op,
	it instance.Item) (*pb.AssetViewSync, *pb.RewardGrant, error) {
	return s.StashNew(ctx, w, op, it, nil)
}

// StashNew is StashRefund for any new piece, equipment included: eq is the
// equipment input of an equipment piece (nil for a stack). It implements
// domain/starter.Overflow (the starter weapon whose bag is full, 总指挥
// 2026-12-30).
func (s *RefundStash) StashNew(ctx context.Context, w *tx.Work, op *instance.Op,
	it instance.Item, eq *instance.Equipment) (*pb.AssetViewSync, *pb.RewardGrant, error) {
	rules := s.rules()
	t := rules.templates[it.TemplateID]
	grant := &pb.RewardGrant{NameKey: t.nameKey, Amount: it.Amount, Bound: it.Binding != instance.Unbound,
		RefId: it.TemplateID, IconAssetId: t.icon}
	grants, err := json.Marshal([]*pb.RewardGrant{grant})
	if err != nil {
		return nil, nil, fmt.Errorf("reward: refund stash grants: %w", err)
	}
	claim, err := insertClaim(ctx, w, rules, 0, t.nameKey, grants)
	if err != nil {
		return nil, nil, err
	}
	it.Place = instance.AtRef(instance.LocPendingClaim, claim, w.Cmd.Actor)
	if _, err := instance.Create(ctx, newStore(w), op, it, eq); err != nil {
		return nil, nil, fmt.Errorf("reward: refund stash %s: %w", it.TemplateID, err)
	}
	v := &pb.AssetViewSync{Full: true}
	if err := pendingInto(ctx, w.Tx, v, w.Cmd.Actor, rules); err != nil {
		return nil, nil, err
	}
	return v, grant, nil
}
