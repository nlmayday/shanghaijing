package inventory

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
)

// WithItems returns c with the item package's parameters, which the
// display stats are computed with; without them no display stats are filled.
func (c Catalog) WithItems(p item.Params) Catalog {
	c.items = &p
	return c
}

// FillDisplayStats fills the display_stats of every equipment instance of v
// whose base share shares holds (by instance ID; assetview.BaseShares): the
// piece's stat sources from rules/item.InstanceSources (base stats and
// affixes, no enhancement bonus in P2, as the world's equipment provider),
// summed by stat and sorted by stat ID. Attack is ATK_AVG, the piece's
// contribution to the average attack. Base share is a generation input the
// view does not carry; a piece without one gets no stats rather than a
// guess. Pieces rules/item cannot read get no stats either; their errors are
// returned joined for the caller to log, and the view is never refused.
func (c Catalog) FillDisplayStats(v *pb.AssetViewSync, shares map[string]int64) error {
	if c.items == nil {
		return nil
	}
	var errs []error
	for _, it := range v.GetItems() {
		share, ok := shares[it.GetInstanceId()]
		if !ok || it.GetQualityId() == "" {
			continue
		}
		stats, err := c.pieceDisplayStats(it, share)
		if err != nil {
			errs = append(errs, fmt.Errorf("display stats of %s: %w", it.GetInstanceId(), err))
			continue
		}
		it.DisplayStats = stats
	}
	return errors.Join(errs...)
}

// pieceDisplayStats sums one piece's rules/item sources by stat.
func (c Catalog) pieceDisplayStats(it *pb.ItemInstanceView, share int64) ([]*pb.StatEntry, error) {
	id, _ := strconv.ParseInt(it.GetInstanceId(), 10, 64)
	src, err := item.InstanceSources(*c.items, PieceInput(it.GetTemplateId(), id, equipmentOf(it, share)), 0)
	if err != nil {
		return nil, err
	}
	sums := map[attr.StatID]int64{}
	for _, s := range src {
		sums[s.Stat] += s.Raw
	}
	out := make([]*pb.StatEntry, 0, len(sums))
	for stat, n := range sums {
		if n != 0 {
			out = append(out, &pb.StatEntry{StatId: string(stat), Value: n})
		}
	}
	slices.SortFunc(out, func(a, b *pb.StatEntry) int {
		switch {
		case a.GetStatId() < b.GetStatId():
			return -1
		case a.GetStatId() > b.GetStatId():
			return 1
		}
		return 0
	})
	return out, nil
}

// equipmentOf is the generation input a view carries, with share.
func equipmentOf(it *pb.ItemInstanceView, share int64) instance.Equipment {
	e := instance.Equipment{ItemLevel: int(it.GetItemLevel()), Node: int(it.GetNode()), SlotID: it.GetSlotId(),
		QualityID: it.GetQualityId(), AptitudeBandID: it.GetAptitudeBandId(), AptitudeMicro: it.GetAptitudeMicro(),
		BaseShare: share, SetID: it.GetSetId(), UniqueID: it.GetUniqueId(), EnhanceLevel: int(it.GetEnhanceLevel())}
	for _, a := range it.GetAffixes() {
		e.Affixes = append(e.Affixes, instance.Affix{AffixID: a.GetAffixId(), Tier: int(a.GetTier()), Value: a.GetValue()})
	}
	return e
}
