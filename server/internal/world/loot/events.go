package loot

import (
	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Loot draw events (06_data/03 §5). The idempotency key is death + pool +
// ordinal, so a replayed settlement's events dedupe downstream.
const (
	EventRollStarted  = "loot.roll.started"
	EventRollResolved = "loot.roll.resolved"
)

// RollEvents are the started and resolved events of every draw of a
// committed settlement, in draw order, emitted by the map loop at tick and
// at (server Unix ms). The test mark is the owner account's (P2-B17); the
// instances keep source NATURAL (ISS-288).
func RollEvents(s Settled, tick uint64, at int64) []telemetry.Event {
	p := s.Plan
	out := make([]telemetry.Event, 0, 2*len(p.Rolls))
	for _, r := range p.Rolls {
		base := telemetry.Event{Class: telemetry.ClassDomain, OccurredUnixMs: at, ServerTick: tick,
			Character: r.RecipientCharacterID, TestMarked: s.TestMarked, RootEventID: p.DeathEvent.RootEvent()}
		key := []telemetry.Field{telemetry.String("death_event_id", p.DeathEvent.String()),
			telemetry.String("pool_id", r.Roll.PoolID), telemetry.Int("ordinal", int64(r.Roll.Ordinal)),
			telemetry.Int("draw_seq", int64(r.DrawSeq))}
		started := base
		started.Name = EventRollStarted
		started.Fields = append(append([]telemetry.Field(nil), key...),
			telemetry.String("eligible_rule", r.Roll.EligibleRule), telemetry.Int("luck_value", r.Roll.LuckValue))
		resolved := base
		resolved.Name = EventRollResolved
		resolved.Fields = append(append([]telemetry.Field(nil), key...), resolvedFields(r)...)
		out = append(out, started, resolved)
	}
	return out
}

func resolvedFields(r lootplan.RollAudit) []telemetry.Field {
	out := []telemetry.Field{telemetry.Int("roll_value", int64(r.Roll.RollValue))}
	if r.Roll.FilteredPoolHash != "" {
		out = append(out, telemetry.String("filtered_pool_hash", r.Roll.FilteredPoolHash))
	}
	if r.Roll.ResultTemplate != "" {
		out = append(out, telemetry.String("result_template", string(r.Roll.ResultTemplate)))
	}
	if r.Roll.Quality != "" {
		out = append(out, telemetry.String("quality", string(r.Roll.Quality)))
	}
	if r.ResultItemID != 0 {
		out = append(out, telemetry.Int("result_instance_id", r.ResultItemID))
	}
	return out
}
