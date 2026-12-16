package assetview

import (
	"context"
	"encoding/json"
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// equipmentColumns are the player-visible generation inputs of an
// equipment instance (07 §15.1; ItemInstanceView 3–12), read with a left
// join, so they are NULL for stacks.
const equipmentColumns = `e.item_level, e.node, e.slot_id, e.quality_id, e.aptitude_band_id, e.aptitude_micro,
	e.affixes, e.set_id, e.unique_id, e.enhance_level`

// equipmentRow is the joined equipment_instances part of an items row.
type equipmentRow struct {
	level, node, enhance               *int16
	slot, quality, band, setID, unique *string
	aptitude                           *int64
	affixes                            []byte
}

func (e *equipmentRow) targets() []any {
	return []any{&e.level, &e.node, &e.slot, &e.quality, &e.band, &e.aptitude, &e.affixes, &e.setID, &e.unique, &e.enhance}
}

// apply copies the inputs into the view; an instance without a row keeps
// zero values.
func (e *equipmentRow) apply(v *pb.ItemInstanceView) error {
	if e.quality == nil {
		return nil
	}
	v.ItemLevel, v.Node, v.EnhanceLevel = u32(e.level), u32(e.node), u32(e.enhance)
	v.SlotId, v.QualityId, v.AptitudeBandId = str(e.slot), str(e.quality), str(e.band)
	v.SetId, v.UniqueId = str(e.setID), str(e.unique)
	if e.aptitude != nil {
		v.AptitudeMicro = *e.aptitude
	}
	var affixes []struct {
		AffixID string `json:"affix_id"`
		Tier    int32  `json:"tier"`
		Value   int64  `json:"value"`
	}
	if err := json.Unmarshal(e.affixes, &affixes); err != nil {
		return fmt.Errorf("affixes of %s: %w", v.InstanceId, err)
	}
	for _, a := range affixes {
		v.Affixes = append(v.Affixes, &pb.ItemAffix{AffixId: a.AffixID, Tier: a.Tier, Value: a.Value})
	}
	return nil
}

// BaseShares reads the base_share generation input of the given equipment
// instances (equipment_instances.base_share), by item ID. It is not part of
// the view (07 §15.1 lists the player-visible inputs; base_share is not
// sent): the view's display stats are computed from it where views are
// decorated. IDs without an equipment row are absent.
func BaseShares(ctx context.Context, q Querier, ids []int64) (map[int64]int64, error) {
	out := map[int64]int64{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `SELECT item_id, base_share FROM equipment_instances WHERE item_id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("base shares: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, share int64
		if err := rows.Scan(&id, &share); err != nil {
			return nil, fmt.Errorf("base shares: %w", err)
		}
		out[id] = share
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("base shares: %w", err)
	}
	return out, nil
}

func u32(n *int16) uint32 {
	if n == nil || *n < 0 {
		return 0
	}
	return uint32(*n)
}
