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

// FillDisplayStats fills the display_stats, base_stats and affix stat IDs
// (fillPiece) of every equipment instance of v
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
		if err := c.fillPiece(it, share); err != nil {
			errs = append(errs, fmt.Errorf("display stats of %s: %w", it.GetInstanceId(), err))
		}
	}
	return errors.Join(errs...)
}

// fillPiece fills one piece from its rules/item sources: display_stats is
// every source summed by stat; base_stats the base-stat group alone; each
// affix gets the stat of its source (affix sources come one per affix, in
// the instance's affix order). The view is changed only when every source
// was computed.
func (c Catalog) fillPiece(it *pb.ItemInstanceView, share int64) error {
	id, _ := strconv.ParseInt(it.GetInstanceId(), 10, 64)
	src, err := item.InstanceSources(*c.items, PieceInput(it.GetTemplateId(), id, equipmentOf(it, share)), 0)
	if err != nil {
		return err
	}
	var base, affix []attr.Source
	for _, s := range src {
		switch s.Group {
		case item.SourceGroupBase:
			base = append(base, s)
		case item.SourceGroupAffix:
			affix = append(affix, s)
		}
	}
	if len(affix) != len(it.GetAffixes()) {
		return fmt.Errorf("%d affix sources for %d affixes", len(affix), len(it.GetAffixes()))
	}
	it.DisplayStats, it.BaseStats = summed(src), summed(base)
	for i, a := range it.GetAffixes() {
		a.StatId = string(affix[i].Stat)
	}
	return nil
}

// summed sums sources by stat, drops zeros and sorts by stat ID.
func summed(src []attr.Source) []*pb.StatEntry {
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
	return out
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
