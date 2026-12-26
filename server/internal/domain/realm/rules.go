// Package realm is the character growth domain (P2-B09; 02_requirements/06
// §2, §5–§9, 15 §6.1, §7): cultivation entries, minor node advancement,
// the first arrival at a node and its unlocks, the major-realm
// breakthrough and its capacity bonus. Every formula is rules/realm's; the
// SQL is persist/progressdb's. Everything here runs inside a transaction
// its caller owns (the kill settlement, the asset command executor) or in
// its own short transaction (Reader).
//
// Unlocks (skill slots, skills, manual trial) are derived from the node by
// the skill book (realm_nodes.unlock_ids, skill unlock_node): moving the
// node in a transaction is what unlocks them in that transaction. The
// arrival record (node_reached) keeps the unlock IDs of the node for the
// audit and is written once per node.
package realm

import (
	"fmt"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	rrealm "github.com/nlmayday/shanghaijing/server/internal/rules/realm"
)

// Configuration read by the domain.
const (
	NodesTable = "realm/realm_nodes"
	// TempBreakthroughTable is the temporary breakthrough switch (P2 README
	// 明确不做; P2-S02): rows with enabled=true exist only in dev and test.
	TempBreakthroughTable = "realm/temp_breakthrough"
)

// Rules are the realm parameters with what the domain adds: each node's
// name key and unlock IDs, and the nodes the temporary breakthrough entry
// is open from in this environment.
type Rules struct {
	Params rrealm.Params
	nodes  map[build.Node]nodeInfo
	open   []build.Node
}

type nodeInfo struct {
	nameKey string
	unlocks []string
}

// BindRules reads realm/realm_nodes and realm/temp_breakthrough next to
// the bound realm parameters. env is the deployment environment
// (SHJ_ENV): a switch row counts only when env is in its
// environment_scope and it is enabled.
func BindRules(src bind.Source, p rrealm.Params, env string) (Rules, error) {
	if err := p.Validate(); err != nil {
		return Rules{}, fmt.Errorf("realm: %w", err)
	}
	r := Rules{Params: p, nodes: map[build.Node]nodeInfo{}}
	for _, row := range src.ActiveRows(NodesTable) {
		n, ok := row["node_id"].(int64)
		if !ok {
			return Rules{}, fmt.Errorf("realm: %s row without node_id", NodesTable)
		}
		key, _ := row["display_name_key"].(string)
		r.nodes[build.Node(n)] = nodeInfo{nameKey: key, unlocks: strings(row["unlock_ids"])}
	}
	for _, row := range src.ActiveRows(TempBreakthroughTable) {
		if on, _ := row["enabled"].(bool); !on || !slices.Contains(strings(row["environment_scope"]), env) {
			continue
		}
		for _, v := range ints(row["from_node_ids"]) {
			r.open = append(r.open, build.Node(v))
		}
	}
	slices.Sort(r.open)
	r.open = slices.Compact(r.open)
	return r, nil
}

// Open reports whether the temporary breakthrough entry is open from node.
func (r Rules) Open(node build.Node) bool { return slices.Contains(r.open, node) }

// NameKey is node's display name key.
func (r Rules) NameKey(node build.Node) string { return r.nodes[node].nameKey }

// Unlocks are node's realm_nodes.unlock_ids.
func (r Rules) Unlocks(node build.Node) []string { return slices.Clone(r.nodes[node].unlocks) }

func strings(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func ints(v any) []int64 {
	list, _ := v.([]any)
	out := make([]int64, 0, len(list))
	for _, x := range list {
		if n, ok := x.(int64); ok {
			out = append(out, n)
		}
	}
	return out
}

// State is a character's growth as the world shows it (CultivationState).
type State struct {
	Node        build.Node
	Cultivation int64
	Required    int64      // to the next node; 0 on the last node
	Next        build.Node // the next node (CultivationState.next_node); 0 on the last node
	Ready       bool       // at a boundary with full cultivation and the entry open
	// Enabled: the node is a realm boundary and the breakthrough entry is
	// open in this environment (CultivationState.breakthrough_enabled).
	Enabled bool
	// Full: the node is a realm boundary and its requirement is met, entry
	// open or not: further cultivation is cut until the breakthrough
	// (CultivationState.cultivation_full).
	Full    bool
	NameKey string
	Version int64 // character_progress.version: every write raises it
}

// state builds the State of a settled progress.
func (r Rules) state(pr rrealm.Progress, version int64) (State, error) {
	req, err := rrealm.Required(r.Params, pr.Node)
	if err != nil {
		return State{}, err
	}
	next, err := rrealm.Next(r.Params, pr.Node)
	if err != nil {
		return State{}, err
	}
	enabled := r.Open(pr.Node) && rrealm.Boundary(r.Params, pr.Node)
	full := rrealm.Ready(r.Params, pr) // a boundary with its requirement met
	return State{Node: pr.Node, Cultivation: pr.Cultivation, Required: req, Next: next, NameKey: r.NameKey(pr.Node),
		Ready: enabled && full, Enabled: enabled, Full: full, Version: version}, nil
}
