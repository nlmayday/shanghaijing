// Package tutorial is the server side of the new-player tutorial (P2-B15;
// 02_requirements/14 §7.2, §7.3; 07_qa/02 CORE-002, CORE-009).
//
// Progress is one tutorial_progress row per character and flow (00046):
// the current step, when it started (a reconnect resumes there) and
// whether it is a replay. The account's "completed the tutorial" mark is
// any of its characters' rows with a first completion; rows are never
// deleted, so deleting a character does not reset it.
//
// The forced tutorial starts when a character enters the world without a
// row; its five steps activate in order and each completes on a fact the
// world reports (Record) that matches the step's completion condition and
// target. The step that hands MQ101's class weapon over early runs the
// server-only asset command TUTORIAL_GRANT (source class QUEST, no drop
// roll): the weapon lands at the player's feet as a ground drop only that
// player may pick, claimed for it after weapon_drop_claim_ms into the bag
// or, when the bag is full, the reward stash (ISS-331); a retry that knows
// no position delivers straight to the bag or stash. A character whose account
// already completed the tutorial may skip it all (TUTORIAL_SKIP), which
// grants the same bound basic gear only, never more. Optional tutorials
// start once their unlock node is reached and the forced one is done;
// they can be skipped and replayed one by one. A replay grants nothing.
package tutorial

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// Configuration read by the domain (14 §15 tutorial_step).
const (
	FlowsTable = "quest/tutorial_flows"
	StepsTable = "quest/tutorial_steps"
	// ParamSet holds the forced tutorial's time limit, the tutorial mob's
	// respawn time and the enter-area radius (14 §7.2).
	ParamSet = "QUEST-TUTORIAL-V1"
)

const (
	keyTimeLimit = "forced_time_limit_ms"
	keyRespawn   = "target_respawn_ms"
	keyRadius    = "enter_radius_m"
	// keyDropClaim: how long the tutorial weapon lies at the player's feet
	// before it is claimed for the player (ISS-331; placeholder, the design
	// gives no number).
	keyDropClaim = "weapon_drop_claim_ms"
	mmPerM       = 1000
)

// Modes of a flow.
const (
	ModeForced   = "FORCED"
	ModeOptional = "OPTIONAL"
)

// Completion conditions of a step (tutorial_steps.completion).
const (
	EnterRadius     = "ENTER_RADIUS"
	LegalKill       = "LEGAL_KILL"
	EquipSuccess    = "EQUIP_SUCCESS"
	SkillHitAndKill = "SKILL_HIT_AND_KILL"
	SubmitDialogue  = "SUBMIT_DIALOGUE"
	PanelAction     = "PANEL_ACTION"
)

// Triggers of a step (tutorial_steps.trigger; draft codes, ISS-223).
const (
	TriggerNodeUnlocked = "NODE_UNLOCKED"
	// TriggerHeavyWindup starts a flow the first time the character becomes
	// the target of a monster's heavy cast that carries a warning (ISS-223,
	// 总指挥 2026-12-28): the world reports it as a Fact of this kind. Only a
	// first step of an optional flow may carry it.
	TriggerHeavyWindup = "HEAVY_WINDUP_TARGETED"
)

// Source is the part of a configuration snapshot the binder reads.
type Source interface {
	ActiveRows(table string) []map[string]any
	ParamSet(id string) (gamedata.ParamSet, bool)
}

// Step is one configured step.
type Step struct {
	ID, Flow                                   string
	Order                                      int
	Mode, Trigger, Completion, InputGate       string
	TitleKey, HintKey                          string
	HUD, Highlights                            []string
	MapID                                      string
	Markers, Targets                           []string
	NPC, Action, GrantBundle, Recovery, Metric string
}

// Flow is one configured flow with its steps in order.
type Flow struct {
	ID, TitleKey, Mode string
	UnlockNode         int
	SkipAll, ItemSkip  bool
	Replayable         bool
	SkipBundle         string
	Steps              []Step
	// Waystones are the waystones the flow's ENTER_RADIUS steps walk into;
	// a one-click skip activates them (waystone.go).
	Waystones []Waystone
}

// Fact is a committed world fact a step may complete on: Kind is the
// completion it stands for (a kill is LegalKill; SkillHit marks a kill
// the character landed a skill on), Ref its target (marker, monster
// template, NPC or action ID).
type Fact struct {
	Kind     string
	Ref      string
	SkillHit bool
	// At is where the character stood when the fact happened (zero when
	// unknown): a step completed on it that names a bundle drops the
	// bundle's equipment there (ISS-331).
	At Spot
}

// Spot is a position on a map instance (asset/tx.Spot).
type Spot = tx.Spot

// Matches reports whether f completes the step.
func (s Step) Matches(f Fact) bool {
	switch s.Completion {
	case EnterRadius:
		return f.Kind == EnterRadius && slices.Contains(s.Markers, f.Ref)
	case LegalKill:
		return f.Kind == LegalKill && slices.Contains(s.Targets, f.Ref)
	case SkillHitAndKill:
		return f.Kind == LegalKill && f.SkillHit && slices.Contains(s.Targets, f.Ref)
	case EquipSuccess:
		return f.Kind == EquipSuccess
	case SubmitDialogue:
		return f.Kind == SubmitDialogue && f.Ref == s.NPC
	case PanelAction:
		return f.Kind == PanelAction && f.Ref == s.Action
	}
	return false
}

// Rules are the bound flows and parameters.
type Rules struct {
	flows     map[string]Flow
	order     []string
	forced    string
	timeLimit time.Duration
	respawn   time.Duration
	radiusMM  int64
	dropClaim time.Duration
}

// BindRules reads the flows, steps and parameters: exactly one forced
// flow, every flow with steps numbered 1..n.
func BindRules(src Source) (Rules, error) {
	r := Rules{flows: map[string]Flow{}}
	if err := r.bindParams(src); err != nil {
		return Rules{}, err
	}
	for _, row := range src.ActiveRows(FlowsTable) {
		f := Flow{ID: str(row["id"]), TitleKey: str(row["display_name_key"]), Mode: str(row["mode"]),
			UnlockNode: int(num(row["unlock_node"])), SkipAll: row["skip_all_allowed"] == true,
			ItemSkip: row["item_skip_allowed"] == true, Replayable: row["replayable"] == true,
			SkipBundle: str(row["skip_grant_bundle_id"])}
		if f.Mode == ModeForced {
			if r.forced != "" {
				return Rules{}, fmt.Errorf("tutorial: two forced flows %s and %s", r.forced, f.ID)
			}
			r.forced = f.ID
		}
		r.flows[f.ID] = f
		r.order = append(r.order, f.ID)
	}
	if r.forced == "" {
		return Rules{}, errors.New("tutorial: no forced flow")
	}
	if err := r.bindSteps(src); err != nil {
		return Rules{}, err
	}
	r.bindWaystones(src)
	return r, nil
}

func (r *Rules) bindParams(src Source) error {
	ps, ok := src.ParamSet(ParamSet)
	if !ok {
		return fmt.Errorf("tutorial: parameter set %s is not configured", ParamSet)
	}
	vals := map[string]int64{}
	for _, k := range []string{keyTimeLimit, keyRespawn, keyRadius, keyDropClaim} {
		p, ok := ps.Params[k]
		n := num(p.Value)
		if !ok || n < 1 {
			return fmt.Errorf("tutorial: %s/%s = %v, want a positive whole number", ParamSet, k, p.Value)
		}
		vals[k] = n
	}
	r.timeLimit = time.Duration(vals[keyTimeLimit]) * time.Millisecond
	r.respawn = time.Duration(vals[keyRespawn]) * time.Millisecond
	r.radiusMM = vals[keyRadius] * mmPerM
	r.dropClaim = time.Duration(vals[keyDropClaim]) * time.Millisecond
	return nil
}

func (r *Rules) bindSteps(src Source) error {
	for _, row := range src.ActiveRows(StepsTable) {
		s := Step{ID: str(row["id"]), Flow: str(row["flow_id"]), Order: int(num(row["order"])), Mode: str(row["mode"]),
			Trigger: str(row["trigger"]), Completion: str(row["completion"]), InputGate: str(row["input_gate"]),
			TitleKey: str(row["title_key"]), HintKey: str(row["hint_key"]), HUD: strs(row["hud_elements"]),
			Highlights: strs(row["highlights"]), MapID: str(row["map_id"]), Markers: strs(row["world_marker_ids"]),
			Targets: strs(row["target_monster_ids"]), NPC: str(row["npc_id"]), Action: str(row["action_id"]),
			GrantBundle: str(row["grant_bundle_id"]), Recovery: str(row["recovery"]), Metric: str(row["telemetry_event"])}
		f, ok := r.flows[s.Flow]
		if !ok {
			return fmt.Errorf("tutorial: step %s: flow %q is not configured", s.ID, s.Flow)
		}
		f.Steps = append(f.Steps, s)
		r.flows[s.Flow] = f
	}
	for _, id := range r.order {
		f := r.flows[id]
		slices.SortFunc(f.Steps, func(a, b Step) int { return a.Order - b.Order })
		for i, s := range f.Steps {
			if s.Order != i+1 {
				return fmt.Errorf("tutorial: flow %s: step %s has order %d, want %d", id, s.ID, s.Order, i+1)
			}
		}
		if len(f.Steps) == 0 {
			return fmt.Errorf("tutorial: flow %s has no steps", id)
		}
		if err := f.checkTriggers(); err != nil {
			return err
		}
		r.flows[id] = f
	}
	return nil
}

// Flow returns a configured flow.
func (r Rules) Flow(id string) (Flow, bool) {
	f, ok := r.flows[id]
	return f, ok
}

// Flows lists the flows in configuration order.
func (r Rules) Flows() []Flow {
	out := make([]Flow, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.flows[id])
	}
	return out
}

// Forced is the forced flow.
func (r Rules) Forced() Flow { return r.flows[r.forced] }

// TimeLimit is the forced tutorial's total time limit (14 §7.2).
func (r Rules) TimeLimit() time.Duration { return r.timeLimit }

// TargetRespawn is how soon a lost tutorial mob respawns (14 §7.2).
func (r Rules) TargetRespawn() time.Duration { return r.respawn }

// EnterRadiusMM is the radius of an ENTER_RADIUS step, in millimetres.
func (r Rules) EnterRadiusMM() int64 { return r.radiusMM }

// DropClaim is how long the tutorial weapon lies on the ground before it
// is claimed for its owner (ISS-331).
func (r Rules) DropClaim() time.Duration { return r.dropClaim }

func str(v any) string {
	s, _ := v.(string)
	return s
}

func strs(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func num(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case uint64:
		return int64(n)
	case float64:
		return int64(n)
	}
	return 0
}
