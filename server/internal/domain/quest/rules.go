package quest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Configuration read by the domain (CFG-QUEST; 06_data/04 §9.1, 14 §15).
const (
	QuestsTable     = "quest/quests"
	ObjectivesTable = "quest/objectives"
	DialoguesTable  = "quest/dialogue_refs"
	BundlesTable    = "quest/reward_bundles"
	// LimitsParamSet holds the concurrent accept caps per quest type, the
	// HUD pin cap and the map navigation cap (14 §3; quest/params).
	LimitsParamSet = "QUEST-LIMITS-V1"
)

// Keys of the limits parameter set: "cap.<type>" is the most in-progress
// quests of that quest type (quests.type lower-cased).
const (
	capPrefix = "cap."
	keyHUDPin = "hud_pin_max"
	keyMapNav = "map_nav_max"
	// keyPinPriority lists the quest types the quest bar places first, in
	// this order, ahead of the acceptance order (ISS-325①).
	keyPinPriority = "hud_pin_priority_type_ids"
)

// questTypes are the quest types of the schema (quests.type, 14 §3).
var questTypes = []string{"TUTORIAL", "MAIN", "SIDE", "WEEKLY_REGION", "BOUNTY", "TRIAL", "WORLD_EVENT", "GUILD",
	"RANGER", "MANHUNT"}

// Objective types (objectives.event_type, 06_data/04 §9.1).
const (
	TypeKill     = "KILL"
	TypeInteract = "INTERACT"
	TypeCollect  = "COLLECT"
	TypeVisit    = "VISIT"
	TypeEscort   = "ESCORT"
	TypeDefend   = "DEFEND"
	TypeCraft    = "CRAFT"
	TypeTrade    = "TRADE"
	TypeChoice   = "CHOICE"
	TypeMechanic = "MECHANIC"
)

// implemented are the objective types of this phase (P2-B13): 击败、交互、
// 探索、机制、对话选择、收集.
var implemented = []string{TypeKill, TypeInteract, TypeVisit, TypeMechanic, TypeChoice, TypeCollect}

// QuestTypeMain is the main quest type: it cannot be abandoned (14 §3).
const QuestTypeMain = "MAIN"

// maxScreens is the most screens of one continuous dialogue (14 §13).
const maxScreens = 4

// Source is the part of a configuration snapshot the binder reads
// (*gamedata.Snapshot implements it).
type Source interface {
	ActiveRows(table string) []map[string]any
	ParamSet(id string) (gamedata.ParamSet, bool)
}

// Spec is an objective's frozen target filter: exactly the fields its
// type allows (06_data/04 §9.1), stored as quest_objective_progress.spec.
// DialogueIDs are the screens of a CHOICE objective's dialogue (its
// dialogue_id expanded, at most four): a choice counts only when made on
// one of them.
type Spec struct {
	MonsterIDs  []string `json:"monster_ids,omitempty"`
	MapID       string   `json:"map_id,omitempty"`
	MarkerID    string   `json:"interact_marker_id,omitempty"`
	ItemID      string   `json:"item_id,omitempty"`
	RegionID    string   `json:"region_id,omitempty"`
	LandmarkID  string   `json:"landmark_id,omitempty"`
	MechanicID  string   `json:"mechanic_event_id,omitempty"`
	Options     []string `json:"options,omitempty"`
	DialogueID  string   `json:"dialogue_id,omitempty"`
	DialogueIDs []string `json:"dialogue_ids,omitempty"`
	// Prereqs are the objectives of the same quest that must all be done
	// before this one counts (objectives.prerequisite_objective_ids,
	// P2-B21); frozen with the spec on acceptance, nil for none.
	Prereqs []string `json:"prerequisite_objective_ids,omitempty"`
}

// Objective is one configured objective.
type Objective struct {
	ID        string
	EventType string
	DescKey   string
	Count     int64
	Order     int
	Version   int64 // content_version
	Spec      Spec
	// HintKey is the objective's system hint or narration
	// (objectives.hint_key, P2-S07e); shown from the configuration in
	// force, not frozen.
	HintKey string
	// AlternativeFor is the world event this objective is the personal
	// investigation of (objectives.alternative_for, 14 §8.1); "" for none.
	AlternativeFor string
}

// Quest is one configured quest with its objectives.
type Quest struct {
	ID             string
	Type           string
	TitleKey       string
	Prereqs        []string
	RewardBundleID string // "" for none
	// AcceptNPC and SubmitNPC are the NPCs (npc_id) that give and take the
	// quest (ISS-309 A2): "" accepts by accept_sources, submits on
	// completion (P2-B14). AcceptDialogue is the dialogue before accepting.
	AcceptNPC, SubmitNPC, AcceptDialogue string
	// SubmitDialogue is the dialogue the submit NPC plays before the
	// submit (quests.submit_dialogue_id, P2-S07e; "" for none).
	SubmitDialogue string
	// RequiredNode is the realm node accepting needs (quests.required_node,
	// P2-S07e, ISS-333⑥); 0 for no gate.
	RequiredNode int
	// PrereqLandmarks are the landmarks the character must have discovered
	// before the quest is available (quests.prerequisite_landmark_ids,
	// P2-B20; the permanent discoveries, 14 §5 探索行).
	PrereqLandmarks []string
	// TriggerLandmark and TriggerRegion are the accept trigger
	// (quests.accept_trigger_landmark_id / _region_id, P2-B20): entering it
	// accepts the quest (TRIGGERABLE → AVAILABLE → ACTIVE in one
	// transaction); at most one is set, and a triggered quest has no
	// accept NPC.
	TriggerLandmark, TriggerRegion string
	// The three versions frozen on acceptance (14 §4).
	QuestVersion, ObjectiveVersion, RewardVersion string
	Objectives                                    []Objective
	// AlternativeFor is the world event the quest's objectives are the
	// personal investigation of (P2-B15, 14 §8.1; see alternative.go); ""
	// for an ordinary quest.
	AlternativeFor string
}

// Rules are the bound quests and dialogues.
type Rules struct {
	quests    map[string]Quest
	order     []string
	dialogues map[string]dialogue
	limits    limits
	// hints are the objectives' hint keys by objective ID (P2-S07e).
	hints map[string]string
	// targets are the objectives' navigation targets by objective ID
	// (P2-S07f): the INTERACT marker from configuration, the map and
	// position the process resolves from map data (WithTargets).
	targets map[string]Target
	// submits are the quests' hand-in stands by quest ID (P2-S07f 补,
	// WithSubmitStands).
	submits map[string]Stand
	// gateLandmarks are every quest's prerequisite landmarks (P2-B20),
	// read once per state derivation.
	gateLandmarks []string
}

// Target is an objective's navigation target (P2-S07f): MarkerID is the
// marker an INTERACT objective waits for; MapID and X, Y (millimetres) are
// where the objective is done, MapID "" for no position.
type Target struct {
	MarkerID string
	MapID    string
	X, Y     int64
}

// Target is the objective's navigation target; ok is false when it has
// neither a marker nor a position.
func (r Rules) Target(objectiveID string) (Target, bool) {
	t, ok := r.targets[objectiveID]
	return t, ok
}

// Locate places an objective: its map and position (Target.MapID "" for
// none). Implemented over the map data by the process; the quest domain
// does not read maps.
type Locate func(o Objective, q Quest) (mapID string, x, y int64, ok bool)

// WithTargets returns r with the objectives' positions resolved once by
// locate (P2-S07f; at bind, never per request). Each objective is placed
// with the first quest (configuration order) that lists it.
func (r Rules) WithTargets(locate Locate) Rules {
	out := make(map[string]Target, len(r.targets))
	for id, t := range r.targets {
		out[id] = t
	}
	seen := map[string]bool{}
	for _, qid := range r.order {
		q := r.quests[qid]
		for _, o := range q.Objectives {
			if seen[o.ID] {
				continue
			}
			seen[o.ID] = true
			if m, x, y, ok := locate(o, q); ok {
				t := out[o.ID]
				t.MapID, t.X, t.Y = m, x, y
				out[o.ID] = t
			}
		}
	}
	r.targets = out
	return r
}

// limits are the bound caps of 14 §3. A type without a cap (world events,
// which take no place on the quest bar) is unlimited and not pinned.
type limits struct {
	accept   map[string]int
	hudPin   int
	mapNav   int
	priority []string
}

type dialogue struct {
	speaker, text, voice, next string
	skippable                  bool
	choices                    []choice
	// views are the screen's faction lines (P2-B19); nil for a plain screen.
	views []factionView
}

type choice struct {
	option, text, next string
	affects            bool
}

// BindRules reads the quests, objectives, dialogues and reward bundles.
// An objective of a type this phase does not implement fails the binding
// ("本阶段未实现"), as do references to objectives, prerequisites,
// dialogues and reward bundles that are not configured.
func BindRules(src Source) (Rules, error) {
	lim, err := bindLimits(src)
	if err != nil {
		return Rules{}, err
	}
	r := Rules{quests: map[string]Quest{}, dialogues: bindDialogues(src), limits: lim}
	if err := checkFactionViews(src, r.dialogues); err != nil {
		return Rules{}, err
	}
	objs, err := bindObjectives(src, r)
	if err != nil {
		return Rules{}, err
	}
	r.hints = make(map[string]string, len(objs))
	r.targets = map[string]Target{}
	for id, o := range objs {
		if o.HintKey != "" {
			r.hints[id] = o.HintKey
		}
		if o.EventType == TypeInteract && o.Spec.MarkerID != "" {
			r.targets[id] = Target{MarkerID: o.Spec.MarkerID}
		}
	}
	bundles := map[string]int64{}
	for _, row := range src.ActiveRows(BundlesTable) {
		bundles[str(row["id"])] = num(row["content_version"])
	}
	rare := bundleRareCounts(src)
	for _, row := range src.ActiveRows(QuestsTable) {
		q, err := r.bindQuest(row, objs, bundles)
		if err != nil {
			return Rules{}, err
		}
		if q, err = bindAlternative(q, rare); err != nil {
			return Rules{}, err
		}
		r.quests[q.ID] = q
		r.order = append(r.order, q.ID)
		for _, lm := range q.PrereqLandmarks {
			if !slices.Contains(r.gateLandmarks, lm) {
				r.gateLandmarks = append(r.gateLandmarks, lm)
			}
		}
	}
	for _, id := range r.order {
		for _, p := range r.quests[id].Prereqs {
			if _, ok := r.quests[p]; !ok {
				return Rules{}, fmt.Errorf("quest: %s: prerequisite %q is not configured", id, p)
			}
		}
	}
	return r, r.checkGraph()
}

// checkGraph rejects a prerequisite cycle (no quest of it could ever
// become available) found by depth-first search (P2-B15 自动校验).
func (r Rules) checkGraph() error {
	const (
		visiting = 1
		done     = 2
	)
	mark := map[string]int{}
	var visit func(id string) error
	visit = func(id string) error {
		switch mark[id] {
		case visiting:
			return fmt.Errorf("quest: prerequisite cycle through %s", id)
		case done:
			return nil
		}
		mark[id] = visiting
		for _, p := range r.quests[id].Prereqs {
			if err := visit(p); err != nil {
				return err
			}
		}
		mark[id] = done
		return nil
	}
	for _, id := range r.order {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}

// bindLimits reads the limits parameter set; every count is a whole
// number of at least one, every "cap." key names a quest type, and the
// pin priority names quest types on the quest bar, each once.
func bindLimits(src Source) (limits, error) {
	ps, ok := src.ParamSet(LimitsParamSet)
	if !ok {
		return limits{}, fmt.Errorf("quest: parameter set %s is not configured", LimitsParamSet)
	}
	l := limits{accept: map[string]int{}}
	var priority any
	for k, p := range ps.Params {
		if k == keyPinPriority {
			priority = p.Value
			continue
		}
		n, ok := wholeNumber(p.Value)
		if !ok || n < 1 {
			return limits{}, fmt.Errorf("quest: %s: %s = %v, want a whole number of at least 1", LimitsParamSet, k, p.Value)
		}
		switch typ, isCap := strings.CutPrefix(k, capPrefix); {
		case k == keyHUDPin:
			l.hudPin = int(n)
		case k == keyMapNav:
			l.mapNav = int(n)
		case isCap && slices.Contains(questTypes, strings.ToUpper(typ)):
			l.accept[strings.ToUpper(typ)] = int(n)
		default:
			return limits{}, fmt.Errorf("quest: %s: unknown key %q", LimitsParamSet, k)
		}
	}
	if l.hudPin == 0 || l.mapNav == 0 || priority == nil {
		return limits{}, fmt.Errorf("quest: %s needs %s, %s and %s", LimitsParamSet, keyHUDPin, keyMapNav, keyPinPriority)
	}
	var err error
	l.priority, err = bindPriority(priority, l.accept)
	return l, err
}

// bindPriority reads the pin priority: quest types with a cap (only they
// take a place on the quest bar), each at most once.
func bindPriority(v any, caps map[string]int) ([]string, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("quest: %s: %s = %v, want a list of quest types", LimitsParamSet, keyPinPriority, v)
	}
	out := make([]string, 0, len(list))
	for _, x := range list {
		t, _ := x.(string)
		if _, onBar := caps[t]; !onBar || slices.Contains(out, t) {
			return nil, fmt.Errorf("quest: %s: %s entry %v is not a quest type on the quest bar, or repeats",
				LimitsParamSet, keyPinPriority, x)
		}
		out = append(out, t)
	}
	return out, nil
}

func wholeNumber(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case uint64:
		return int64(n), true
	case float64:
		return int64(n), n == float64(int64(n))
	}
	return 0, false
}

// AcceptCap is the most quests of the type a character can have in
// progress; ok is false for a type without a cap.
func (r Rules) AcceptCap(questType string) (int, bool) {
	n, ok := r.limits.accept[questType]
	return n, ok
}

// HUDPinMax is the most quests the quest bar pins (14 §3).
func (r Rules) HUDPinMax() int { return r.limits.hudPin }

// PinPriority lists the quest types the quest bar places first, in
// order, ahead of the acceptance order (ISS-325①).
func (r Rules) PinPriority() []string { return slices.Clone(r.limits.priority) }

// MapNavMax is the most navigation targets the map shows (14 §3). No
// server behaviour consumes it yet (the client reads it later).
func (r Rules) MapNavMax() int { return r.limits.mapNav }

func bindDialogues(src Source) map[string]dialogue {
	out := map[string]dialogue{}
	for _, row := range src.ActiveRows(DialoguesTable) {
		d := dialogue{speaker: str(row["speaker_npc_id"]), text: str(row["text_key"]), voice: str(row["voice_key"]),
			next: str(row["next_dialogue_id"]), views: bindFactionViews(row)}
		d.skippable, _ = row["skippable"].(bool)
		list, _ := row["choices"].([]any)
		for _, c := range list {
			m, _ := c.(map[string]any)
			ch := choice{option: str(m["option_id"]), text: str(m["text_key"]), next: str(m["next_dialogue_id"])}
			ch.affects, _ = m["affects_outcome"].(bool)
			d.choices = append(d.choices, ch)
		}
		out[str(row["id"])] = d
	}
	return out
}

func bindObjectives(src Source, r Rules) (map[string]Objective, error) {
	out := map[string]Objective{}
	for _, row := range src.ActiveRows(ObjectivesTable) {
		o := Objective{ID: str(row["id"]), EventType: str(row["event_type"]), DescKey: str(row["display_name_key"]),
			Count: num(row["count"]), Order: int(num(row["order"])), Version: num(row["content_version"]),
			HintKey: str(row["hint_key"]), AlternativeFor: str(row["alternative_for"])}
		if !slices.Contains(implemented, o.EventType) {
			return nil, fmt.Errorf("quest: objective %s: event_type %s 本阶段未实现 (P2 implements %s)", o.ID, o.EventType,
				strings.Join(implemented, ", "))
		}
		if o.Count < 1 || o.Order < 1 {
			return nil, fmt.Errorf("quest: objective %s: count %d order %d", o.ID, o.Count, o.Order)
		}
		o.Spec = Spec{MonsterIDs: strs(row["monster_ids"]), MapID: str(row["map_id"]),
			MarkerID: str(row["interact_marker_id"]), ItemID: str(row["item_id"]), RegionID: str(row["region_id"]),
			LandmarkID: str(row["landmark_id"]), MechanicID: str(row["mechanic_event_id"])}
		if pre := strs(row["prerequisite_objective_ids"]); len(pre) > 0 {
			o.Spec.Prereqs = pre
		}
		if o.EventType == TypeChoice {
			list, _ := row["options"].([]any)
			for _, x := range list {
				m, _ := x.(map[string]any)
				o.Spec.Options = append(o.Spec.Options, str(m["option_id"]))
			}
			o.Spec.DialogueID = str(row["dialogue_id"])
			if _, ok := r.dialogues[o.Spec.DialogueID]; !ok {
				return nil, fmt.Errorf("quest: objective %s: dialogue %q is not configured", o.ID, o.Spec.DialogueID)
			}
			o.Spec.DialogueIDs = r.screens(o.Spec.DialogueID)
		}
		out[o.ID] = o
	}
	return out, nil
}

func (r Rules) bindQuest(row map[string]any, objs map[string]Objective, bundles map[string]int64) (Quest, error) {
	id := str(row["quest_id"])
	q := Quest{ID: id, Type: str(row["type"]), TitleKey: str(row["display_name_key"]), Prereqs: strs(row["prerequisites"]),
		RewardBundleID: str(row["reward_bundle_id"]), AcceptNPC: str(row["accept_npc_id"]),
		SubmitNPC: str(row["submit_npc_id"]), AcceptDialogue: str(row["accept_dialogue_id"]),
		SubmitDialogue: str(row["submit_dialogue_id"]), QuestVersion: id + "@" + strconv.FormatInt(num(row["version"]), 10), RewardVersion: "none"}
	if id == "" || q.TitleKey == "" {
		return Quest{}, fmt.Errorf("quest: row %v without quest_id or display_name_key", row["id"])
	}
	if q.AcceptNPC == "" && len(strs(row["accept_sources"])) == 0 {
		return Quest{}, fmt.Errorf("quest: %s has no entry: neither accept_npc_id nor accept_sources", id)
	}
	if err := bindTrigger(&q, row); err != nil {
		return Quest{}, err
	}
	if q.RewardBundleID != "" {
		v, ok := bundles[q.RewardBundleID]
		if !ok {
			return Quest{}, fmt.Errorf("quest: %s: reward bundle %q is not configured", id, q.RewardBundleID)
		}
		q.RewardVersion = q.RewardBundleID + "@" + strconv.FormatInt(v, 10)
	}
	if _, ok := r.dialogues[q.AcceptDialogue]; q.AcceptDialogue != "" && !ok {
		return Quest{}, fmt.Errorf("quest: %s: accept dialogue %q is not configured", id, q.AcceptDialogue)
	}
	if _, ok := r.dialogues[q.SubmitDialogue]; q.SubmitDialogue != "" && !ok {
		return Quest{}, fmt.Errorf("quest: %s: submit dialogue %q is not configured", id, q.SubmitDialogue)
	}
	if v, set := row["required_node"]; set && v != nil {
		n, ok := wholeNumber(v)
		if !ok || n < 1 {
			return Quest{}, fmt.Errorf("quest: %s: required_node %v, want a whole number of at least 1", id, v)
		}
		q.RequiredNode = int(n)
	}
	var versions []string
	for _, oid := range strs(row["objective_ids"]) {
		o, ok := objs[oid]
		if !ok {
			return Quest{}, fmt.Errorf("quest: %s: objective %q is not configured", id, oid)
		}
		q.Objectives = append(q.Objectives, o)
		versions = append(versions, oid+"@"+strconv.FormatInt(o.Version, 10))
	}
	if len(q.Objectives) == 0 {
		return Quest{}, fmt.Errorf("quest: %s has no objectives", id)
	}
	q.ObjectiveVersion = strings.Join(versions, ",")
	return q, checkObjectivePrereqs(q)
}

// screens expands a dialogue from its first screen along next_dialogue_id
// and the choices' next screens, breadth first, at most four screens.
func (r Rules) screens(start string) []string {
	var out []string
	queue := []string{start}
	for len(queue) > 0 && len(out) < maxScreens {
		id := queue[0]
		queue = queue[1:]
		d, ok := r.dialogues[id]
		if id == "" || !ok || slices.Contains(out, id) {
			continue
		}
		out = append(out, id)
		queue = append(queue, d.next)
		for _, c := range d.choices {
			queue = append(queue, c.next)
		}
	}
	return out
}

// Dialogue is the expanded view of a dialogue (nil when start is empty or
// not configured).
func (r Rules) Dialogue(start string) *pb.DialogueView {
	ids := r.screens(start)
	if len(ids) == 0 {
		return nil
	}
	v := &pb.DialogueView{DialogueId: start}
	for _, id := range ids {
		d := r.dialogues[id]
		line := &pb.DialogueLine{DialogueId: id, SpeakerNpcId: d.speaker, TextKey: d.text, Skippable: d.skippable,
			VoiceKey: d.voice, NextDialogueId: d.next}
		for _, c := range d.choices {
			line.Options = append(line.Options, &pb.DialogueOption{OptionId: c.option, TextKey: c.text,
				AffectsOutcome: c.affects, NextDialogueId: c.next})
		}
		v.Lines = append(v.Lines, line)
	}
	return v
}

// Quest returns a configured quest.
func (r Rules) Quest(id string) (Quest, bool) {
	q, ok := r.quests[id]
	return q, ok
}

// SubmitNPC is a quest's submit_npc_id ("" = delivered on completion,
// P2-B14) and whether the quest is configured.
func (r Rules) SubmitNPC(id string) (string, bool) {
	q, ok := r.quests[id]
	return q.SubmitNPC, ok
}

// QuestIDs lists the configured quests in configuration order.
func (r Rules) QuestIDs() []string { return slices.Clone(r.order) }

// HasChoice reports whether the dialogue screen offers the option.
func (r Rules) HasChoice(dialogueID, option string) bool {
	d, ok := r.dialogues[dialogueID]
	return ok && slices.ContainsFunc(d.choices, func(c choice) bool { return c.option == option })
}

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
	case float64:
		return int64(n)
	}
	return 0
}
