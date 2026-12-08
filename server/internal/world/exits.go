package world

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// Region exits and slow zones as configured (P2-A14): world/portals rows
// on the maps' GATE markers, world/hazard_zones SLOW_ZONE rows, and the
// upper bound of a handoff's wait for the asset commands in flight
// (asset_tx.commit_timeout_ms).
const (
	portalsTable  = "world/portals"
	hazardsTable  = "world/hazard_zones"
	assetTxCommit = "param:ASSET-TX-V1/asset_tx.commit_timeout_ms"
	markerGate    = "GATE"
	hazardSlow    = "SLOW_ZONE"
	appliesPlayer = "PLAYER"
	appliesMob    = "MONSTER"
)

// bindExits reads the exits of the maps the runtime runs (after
// bindSpawns), the slow zone hazards and the handoff wait bound. An exit
// to a map that is not run is kept: walking into it fails with
// WORLD_MAP_UNAVAILABLE.
func (r *Runtime) bindExits(src bind.Source, opt Options) error {
	blocks := opt.exitBlocks()
	v, err := bind.Resolver{Src: src}.Value(assetTxCommit)
	if err != nil {
		return err
	}
	ms, ok := intOf(v)
	if !ok || ms <= 0 {
		return fmt.Errorf("%s: %v is not a positive integer", assetTxCommit, v)
	}
	r.handoffWait = num.Millis(ms)
	if err := r.bindRelocRetry(src); err != nil {
		return err
	}
	r.exits = map[port.MapID][]scene.Exit{}
	for _, row := range src.ActiveRows(portalsTable) {
		if err := r.bindExit(row, blocks); err != nil {
			return err
		}
	}
	return r.bindHazards(src)
}

// exitBlocks is the blocked state registry: Options.ExitBlocks, or the
// default one.
func (o Options) exitBlocks() *scene.ExitBlocks {
	if o.ExitBlocks == nil {
		return scene.DefaultExitBlocks()
	}
	return o.ExitBlocks
}

func (r *Runtime) bindExit(row map[string]any, blocks *scene.ExitBlocks) error {
	id, _ := row["portal_id"].(string)
	// Every row's blocked states must be registered, the exits of maps not
	// run here included: one configuration serves every process.
	bl, err := blocks.Resolve(stringsOf(row["blocked_states"]))
	if err != nil {
		return fmt.Errorf("portal %s: %w", id, err)
	}
	from, _ := row["map_id"].(string)
	mr, ok := r.maps[port.MapID(from)]
	if !ok {
		return nil // the source map is not run here
	}
	gateID, _ := row["gate_marker_id"].(string)
	g, ok := mr.in.Map.Marker(gateID)
	if !ok || g.Type != markerGate {
		return fmt.Errorf("portal %s: no GATE marker %s on %s", id, gateID, from)
	}
	to, _ := row["destination_map_id"].(string)
	x := scene.Exit{ID: id, Center: g.Center, RadiusMM: g.RadiusMM, Destination: port.MapID(to), Blocks: bl}
	if dst, ok := r.maps[x.Destination]; ok {
		pointID, _ := row["arrival_point_id"].(string)
		sp, ok := dst.in.Map.SpawnPoint(pointID)
		if !ok {
			return fmt.Errorf("portal %s: no spawn point %s on %s", id, pointID, to)
		}
		x.Arrival = sp.Center
	}
	r.exits[port.MapID(from)] = append(r.exits[port.MapID(from)], x)
	return nil
}

func (r *Runtime) bindHazards(src bind.Source) error {
	r.hazards = map[string]scene.Hazard{}
	for _, row := range src.ActiveRows(hazardsTable) {
		id, _ := row["hazard_id"].(string)
		if kind, _ := row["kind"].(string); kind != hazardSlow {
			continue
		}
		effect, _ := row["apply_effect_id"].(string)
		if _, ok := r.book.Effect(effect); !ok {
			return fmt.Errorf("hazard %s: unknown effect %s", id, effect)
		}
		h := scene.Hazard{Effect: effect}
		for _, who := range stringsOf(row["applies_to"]) {
			h.Players = h.Players || who == appliesPlayer
			h.Monsters = h.Monsters || who == appliesMob
		}
		r.hazards[id] = h
	}
	return nil
}

// stringsOf reads a list of strings (other items are skipped).
func stringsOf(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
