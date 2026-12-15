package reward

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/assetview"
	"github.com/nlmayday/shanghaijing/server/internal/persist/rewarddb"
)

// ViewReader reads a character's asset view (persist/assetview).
type ViewReader interface {
	ReadView(ctx context.Context, character, account int64, kinds []pb.AssetViewKind) (*pb.AssetViewSync, error)
}

// Views adds the PENDING_CLAIMS kind (the reward stash) to a base reader.
// It is read after the base kinds, outside the base's snapshot: the stash
// shares no row with the container kinds.
type Views struct {
	base  ViewReader
	db    rewarddb.Querier
	rules func() Rules
}

// NewViews wraps base.
func NewViews(base ViewReader, db rewarddb.Querier, rules func() Rules) *Views {
	return &Views{base: base, db: db, rules: rules}
}

const kindPending = pb.AssetViewKind_ASSET_VIEW_KIND_PENDING_CLAIMS

// ReadView implements commitpool.Views: the requested kinds (empty: all).
func (v *Views) ReadView(ctx context.Context, character, account int64, kinds []pb.AssetViewKind) (*pb.AssetViewSync, error) {
	baseKinds := slices.DeleteFunc(slices.Clone(kinds), func(k pb.AssetViewKind) bool { return k == kindPending })
	out := &pb.AssetViewSync{Full: true}
	if len(kinds) == 0 || len(baseKinds) > 0 {
		var err error
		if out, err = v.base.ReadView(ctx, character, account, baseKinds); err != nil {
			return nil, err
		}
	}
	if len(kinds) == 0 || slices.Contains(kinds, kindPending) {
		if err := pendingInto(ctx, v.db, out, character, v.rules()); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// pendingInto adds the stash view: the AVAILABLE entries in order with
// their instances, the capacity and the number queued (DELIVERING).
func pendingInto(ctx context.Context, q rewarddb.Querier, out *pb.AssetViewSync, character int64, rules Rules) error {
	open, err := rewarddb.OpenClaims(ctx, q, character, false)
	if err != nil {
		return err
	}
	view := &pb.PendingClaimView{Capacity: uint32(rules.Capacity())}
	var ids []int64
	for _, c := range open {
		if c.State == rewarddb.ClaimAvailable {
			ids = append(ids, c.ID)
		} else {
			view.QueuedCount++
		}
	}
	items, err := rewarddb.ClaimItems(ctx, q, ids)
	if err != nil {
		return err
	}
	var all []int64
	for _, c := range open {
		if c.State != rewarddb.ClaimAvailable {
			continue
		}
		e, err := entryView(c, items[c.ID])
		if err != nil {
			return err
		}
		view.Entries = append(view.Entries, e)
		all = append(all, items[c.ID]...)
	}
	iv, err := assetview.ItemsByID(ctx, q, all)
	if err != nil {
		return fmt.Errorf("reward: stash items of %d: %w", character, err)
	}
	out.Items, out.Stacks = append(out.Items, iv.GetItems()...), append(out.Stacks, iv.GetStacks()...)
	out.PendingClaims = view
	out.KindsIncluded = append(out.KindsIncluded, kindPending)
	return nil
}

func entryView(c rewarddb.Claim, items []int64) (*pb.PendingClaimEntry, error) {
	var grants []*pb.RewardGrant
	if err := json.Unmarshal(c.Grants, &grants); err != nil {
		return nil, fmt.Errorf("reward: stash entry %d grants: %w", c.ID, err)
	}
	e := &pb.PendingClaimEntry{PendingClaimId: strconv.FormatInt(c.ID, 10), Grants: grants,
		CreatedAtUnixMs: c.CreatedAt.UnixMilli(), SourceNameKey: c.SourceNameKey}
	if !c.ExpiresAt.IsZero() {
		e.ExpiresAtUnixMs = c.ExpiresAt.UnixMilli()
	}
	for _, id := range items {
		e.ItemIds = append(e.ItemIds, strconv.FormatInt(id, 10))
	}
	return e, nil
}
