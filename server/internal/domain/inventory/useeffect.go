package inventory

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// EffectsTable holds the effect rows a consumable's use_effect_id names.
const EffectsTable = "skill/effects"

// useResource maps a recovery use_kind to the resource it restores and the
// effects column holding its per-tick share of that resource's maximum.
var useResource = map[string]struct{ id, ratioColumn string }{
	"RECOVER_HP": {"hp", "max_hp_ratio_bps"},
	"RECOVER_MP": {"mp", "max_mp_ratio_bps"},
}

// useEffect is a consumable's use effect as configured: the raw effects
// values, per tick and at full strength. The view neither totals the ticks
// nor applies the realm-tier scaling (24 §3.1); the server's settlement is
// the fact.
type useEffect struct {
	effectID, resourceID string
	flat, durationMs     int64
	tickMs               int64
	bpsPerTick           int32
}

// bindUseEffects reads the effects rows by ID.
func bindUseEffects(src bind.Source) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, row := range src.ActiveRows(EffectsTable) {
		if id, _ := row["effect_id"].(string); id != "" {
			out[id] = row
		}
	}
	return out
}

// useEffectOf is the use effect of an item_templates row; nil when the row
// names none. An effect ID with no effects row is an error.
func useEffectOf(effects map[string]map[string]any, row map[string]any) (*useEffect, error) {
	id, _ := row["use_effect_id"].(string)
	if id == "" {
		return nil, nil
	}
	e, ok := effects[id]
	if !ok {
		return nil, fmt.Errorf("use_effect_id %q has no %s row", id, EffectsTable)
	}
	u := &useEffect{effectID: id, flat: int64Of(e["flat_value"]), durationMs: int64Of(e["duration_ms"]),
		tickMs: int64Of(e["tick_interval_ms"])}
	kind, _ := row["use_kind"].(string)
	if r, ok := useResource[kind]; ok {
		u.resourceID, u.bpsPerTick = r.id, int32(int64Of(e[r.ratioColumn]))
	}
	return u, nil
}

// view is a fresh UseEffectSummary of u (never shared between views).
func (u *useEffect) view() *pb.UseEffectSummary {
	if u == nil {
		return nil
	}
	return &pb.UseEffectSummary{EffectId: u.effectID, SummaryKey: "loc.item.effect." + u.effectID + ".summary",
		ResourceId: u.resourceID, AmountFlat: u.flat, AmountBpsPerTick: u.bpsPerTick, DurationMs: u.durationMs,
		TickMs: u.tickMs}
}

func int64Of(v any) int64 {
	n, _ := v.(int64)
	return n
}
