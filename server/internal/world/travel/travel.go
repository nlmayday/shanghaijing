// Package travel reads the travel rules the map loop applies (P2-A15,
// P2-A16): the recall channels of npc/recall_rules (the recall key and
// the 归营符; 02_requirements/09 §7, 24 §3.1) and the teleport routes of
// npc/transport (24 §6). It only parses configuration; the channel, its
// interruptions and the landing are the scene's.
package travel

import (
	"fmt"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

const (
	rulesTable = "npc/recall_rules"
	// RoutesTable is the teleport route table (npc/transport).
	RoutesTable = "npc/transport"
)

// Kind is a recall_kind.
type Kind string

// The recall kinds.
const (
	Hotkey   Kind = "HOTKEY"
	Talisman Kind = "RETURN_TALISMAN"
)

// Interrupt is one interrupt_on value.
type Interrupt string

// The interruptions (09 §7: effective hostile damage, moving, casting;
// ISS-197: Esc and pressing the recall key again cancel).
const (
	OnMove        Interrupt = "MOVE"
	OnCast        Interrupt = "CAST"
	OnHit         Interrupt = "TAKE_HIT"
	OnEscape      Interrupt = "ESCAPE_KEY"
	OnRecallAgain Interrupt = "RECALL_AGAIN"
)

// Rule is one recall_rules row. SuccessCooldown 0: no cooldown after a
// completed channel (success_cooldown_ms_ref null, ISS-196).
type Rule struct {
	ID                string
	Kind              Kind
	Item              string // consume_item_id; empty for the free recall key
	Channel           num.Millis
	InterruptCooldown num.Millis
	SuccessCooldown   num.Millis
	On                map[Interrupt]bool
	// Blocked are the blocked_states names; the world resolves them against
	// the exit block registry (scene.ResolveRecallBlocks).
	Blocked []string
}

// Rules are the recall rules by kind.
type Rules struct{ by map[Kind]Rule }

// Bind reads npc/recall_rules.
func Bind(src bind.Source) (Rules, error) {
	res := bind.Resolver{Src: src}
	out := Rules{by: map[Kind]Rule{}}
	for _, row := range src.ActiveRows(rulesTable) {
		r, err := ruleOf(res, row)
		if err != nil {
			return Rules{}, fmt.Errorf("travel: %s: %w", r.ID, err)
		}
		if _, dup := out.by[r.Kind]; dup {
			return Rules{}, fmt.Errorf("travel: %s: second row of kind %s", r.ID, r.Kind)
		}
		out.by[r.Kind] = r
	}
	return out, nil
}

func ruleOf(res bind.Resolver, row map[string]any) (Rule, error) {
	r := Rule{On: map[Interrupt]bool{}}
	r.ID, _ = row["id"].(string)
	k, _ := row["recall_kind"].(string)
	r.Kind = Kind(k)
	r.Item, _ = row["consume_item_id"].(string)
	var err error
	if r.Channel, err = millis(res, row["channel_ms_ref"], true); err != nil {
		return r, err
	}
	if r.InterruptCooldown, err = millis(res, row["interrupt_cooldown_ms_ref"], true); err != nil {
		return r, err
	}
	if r.SuccessCooldown, err = millis(res, row["success_cooldown_ms_ref"], false); err != nil {
		return r, err
	}
	for _, on := range stringsOf(row["interrupt_on"]) {
		r.On[Interrupt(on)] = true
	}
	r.Blocked = stringsOf(row["blocked_states"])
	return r, nil
}

// millis resolves a duration reference; a null reference is 0 unless
// required.
func millis(res bind.Resolver, v any, required bool) (num.Millis, error) {
	ref, _ := v.(string)
	if ref == "" {
		if required {
			return 0, fmt.Errorf("missing duration reference")
		}
		return 0, nil
	}
	ms, err := res.Int(ref)
	if err != nil {
		return 0, err
	}
	if ms <= 0 {
		return 0, fmt.Errorf("%s is not positive", ref)
	}
	return num.Millis(ms), nil
}

// NewRules builds rules from rows already read (tests, tools); a later
// rule of a kind replaces an earlier one.
func NewRules(rules ...Rule) Rules {
	out := Rules{by: map[Kind]Rule{}}
	for _, r := range rules {
		out.by[r.Kind] = r
	}
	return out
}

// Of is kind's rule.
func (r Rules) Of(k Kind) (Rule, bool) {
	x, ok := r.by[k]
	return x, ok
}

// All lists the rules sorted by kind.
func (r Rules) All() []Rule {
	out := make([]Rule, 0, len(r.by))
	for _, x := range r.by {
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

// ByItem is the rule consuming item template (the 归营符).
func (r Rules) ByItem(template string) (Rule, bool) {
	for _, x := range r.by {
		if x.Item != "" && x.Item == template {
			return x, true
		}
	}
	return Rule{}, false
}

// Route is one teleport route (npc/transport row): from Origin to the
// spawn point Spawn of Destination. Risk is its risk_id (the destination's
// scene risk, ISS-280②), carried on a compensated trip's event. Open is the
// row's open switch (DEC-173, a placeholder: true when absent); a route not
// open is refused with TELEPORT_NOT_OPEN before any fee.
type Route struct {
	ID, Origin, Destination, Spawn, Risk string
	Open                                 bool
}

// Routes are the routes by row ID (Teleport.destination_id).
type Routes struct{ by map[string]Route }

// RoutesFrom reads npc/transport rows.
func RoutesFrom(rows []map[string]any) (Routes, error) {
	out := Routes{by: map[string]Route{}}
	for _, row := range rows {
		var x Route
		x.ID, _ = row["id"].(string)
		x.Origin, _ = row["origin"].(string)
		x.Destination, _ = row["destination"].(string)
		x.Spawn, _ = row["spawn_id"].(string)
		x.Risk, _ = row["risk_id"].(string) // required by the schema (P2-B12), checked there
		if x.ID == "" || x.Origin == "" || x.Destination == "" || x.Spawn == "" {
			return Routes{}, fmt.Errorf("travel: route %q needs id, origin, destination and spawn_id", x.ID)
		}
		x.Open = true
		if v, ok := row["open"]; ok {
			if x.Open, ok = v.(bool); !ok {
				return Routes{}, fmt.Errorf("travel: route %q: open %v is not a boolean", x.ID, v)
			}
		}
		out.by[x.ID] = x
	}
	return out, nil
}

// Route is route id.
func (r Routes) Route(id string) (Route, bool) {
	x, ok := r.by[id]
	return x, ok
}

// All lists the routes (any order).
func (r Routes) All() []Route {
	out := make([]Route, 0, len(r.by))
	for _, x := range r.by {
		out = append(out, x)
	}
	return out
}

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
