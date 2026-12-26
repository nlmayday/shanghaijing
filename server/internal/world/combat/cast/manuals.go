package cast

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
)

// 功法页 (P2-A09b; 04 §2.1–§2.2): each class's manuals as ManualDisplay,
// built once with the book and shared read only by every skill view.

// manualDisplays reads skill/manuals by class in configuration order, each
// passive with its effects rows' display values.
func manualDisplays(src bind.Source, rows map[string]map[string]any) (map[build.ClassID][]*pb.ManualDisplay, error) {
	res := bind.Resolver{Src: src}
	out := map[build.ClassID][]*pb.ManualDisplay{}
	for _, m := range src.ActiveRows("skill/manuals") {
		md := &pb.ManualDisplay{ManualId: str(m["manual_id"]), NameKey: str(m["display_name_key"]), IconId: str(m["icon_id"]),
			ShallowSkillId: str(m["shallow_skill_id"]), FinisherSkillId: str(m["finisher_skill_id"])}
		nodes, _ := m["passive_nodes"].([]any)
		for _, n := range nodes {
			nm, _ := n.(map[string]any)
			pn := &pb.ManualPassiveNode{RealmId: str(nm["realm_id"])}
			ids, _ := nm["effect_ids"].([]any)
			for _, v := range ids {
				e, err := passiveDisplay(res, str(v), rows[str(v)])
				if err != nil {
					return nil, fmt.Errorf("cast: book: manual %s: %w", md.ManualId, err)
				}
				pn.EffectIds = append(pn.EffectIds, str(v))
				pn.Effects = append(pn.Effects, e)
			}
			md.PassiveNodes = append(md.PassiveNodes, pn)
		}
		class := build.ClassID(str(m["class_id"]))
		out[class] = append(out[class], md)
	}
	return out, nil
}

// passiveDisplay copies an effects row's display fields; absent fields
// stay zero. A pvp_self_effect_scale_ref is resolved to its value.
func passiveDisplay(res bind.Resolver, id string, row map[string]any) (*pb.PassiveEffectDisplay, error) {
	if row == nil {
		return nil, fmt.Errorf("passive effect %s not in skill/effects", id)
	}
	tr, _ := row["trigger"].(map[string]any)
	d := &pb.PassiveEffectDisplay{EffectId: id, NameKey: str(row["display_name_key"]), FlatValue: i64(row["flat_value"]),
		CoefficientFp: int32(i64(row["coefficient_fp"])), DurationMs: uint32(i64(row["duration_ms"])),
		StatusId: str(row["status_id"]), TriggerEvent: str(tr["event"]), TriggerCondition: str(tr["condition"]),
		StatId: str(row["stat_id"]), MaxHpRatioBps: int32(i64(row["max_hp_ratio_bps"])),
		TriggerIcdMs: uint32(i64(tr["icd_ms"])), TriggerChanceBps: int32(i64(tr["chance_bps"])),
		TickIntervalMs: uint32(i64(row["tick_interval_ms"]))}
	if ref := str(row["pvp_self_effect_scale_ref"]); ref != "" {
		v, err := res.Int(ref)
		if err != nil {
			return nil, fmt.Errorf("passive effect %s: %w", id, err)
		}
		d.PvpSelfEffectScaleBps = int32(v)
	}
	return d, nil
}

// Manuals are class's manuals in configuration order (shared: read only);
// nil for a class with none.
func (b *Book) Manuals(class build.ClassID) []*pb.ManualDisplay { return b.manuals[class] }

// SlotUnlockNodes are the nodes unlocking each class active slot, the bar
// rules' own (skill.Params.SlotUnlockNodes; shared: read only).
func (b *Book) SlotUnlockNodes() []uint32 { return b.slotNodes }

func slotNodes(nodes []build.Node) []uint32 {
	out := make([]uint32, len(nodes))
	for i, n := range nodes {
		out[i] = uint32(n)
	}
	return out
}
