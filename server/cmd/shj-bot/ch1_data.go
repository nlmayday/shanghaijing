package main

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/worldload"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// Objective kinds (quest/objectives event_type).
const (
	objChoice   = "CHOICE"
	objInteract = "INTERACT"
	objKill     = "KILL"
	objVisit    = "VISIT"
	objMechanic = "MECHANIC"
)

// Tutorial step completions (quest/tutorial_steps completion).
const (
	tutEnterRadius = "ENTER_RADIUS"
	tutLegalKill   = "LEGAL_KILL"
	tutEquip       = "EQUIP_SUCCESS"
	tutSkillKill   = "SKILL_HIT_AND_KILL"
	tutDialogue    = "SUBMIT_DIALOGUE"
	tutPanel       = "PANEL_ACTION"
)

// ch1Quest is one main quest of the chain as configured (quest/quests).
type ch1Quest struct {
	id, acceptNPC, submitNPC string
	requiredNode             uint32
	prereqs                  []string
}

// ch1Objective is what the bot needs of an objective row: QuestObjective
// carries no event type or monster list, so they come from the same
// configuration the server binds.
type ch1Objective struct {
	kind     string
	monsters []string
	// mechanic is a MECHANIC row's mechanic_event_id; dialogue a CHOICE
	// row's dialogue_id.
	mechanic, dialogue string
}

// ch1TutorialStep is one configured tutorial step.
type ch1TutorialStep struct {
	completion string
	targets    []string
	npc        string
	markers    []string
}

// ch1Data is the configuration the chapter suite reads (data/config and
// the map): the main chain in configuration order, objective kinds,
// tutorial steps and NPC stand positions. Quest positions themselves come
// from the server (QuestObjective.target_position, QuestTrack.submit_position);
// NPC stand positions are only used to find an accept NPC before the bot
// sees it.
type ch1Data struct {
	chain      []ch1Quest
	objectives map[string]ch1Objective
	tutorial   map[string]ch1TutorialStep
	npcPos     map[string]geom.Pt
	markers    map[string]mapdata.Marker
	// tutorialMonsters are templates that exist only for the tutorial;
	// grinding skips them.
	tutorialMonsters map[string]bool
	// talkReachMm is how close the bot walks to an NPC: inside the smallest
	// QUEST service distance (npc_service.distance).
	talkReachMm int64
	final       string
	// aggroMm is each monster template's aggro radius (0: passive) and
	// maxAggroMm the largest, for monsters of unknown template.
	aggroMm    map[string]int64
	maxAggroMm int64
	// circleAggroMm is the largest aggro radius of the monsters each
	// spawn circle holds (circles no spawn group uses are absent).
	circleAggroMm map[string]int64
	// avoidTemplates exist only in dev or tutorial spawns, avoidCircle
	// are those spawns' circles and avoidZones the areas their monsters
	// roam (circle radius plus return radius): grinding keeps out.
	avoidTemplates map[string]bool
	avoidCircle    map[string]bool
	avoidZones     []hazard
	// hpPotions are the HP potion templates by realm tier; potion is the
	// shop on this map that sells the first-tier one (nil: none).
	hpPotions map[string]int
	potion    *ch1PotionShop
	// potionGroup is the potions' cooldown key in CooldownSync.
	potionGroup string
	// side are the side quests in configuration order and the tables
	// their objectives use (ch1_side_data.go); speakers are the dialogue
	// rows' own speakers (the host NPC of a faction-view screen);
	// escortMech the escorts' mechanic events (not done by the bot);
	// monsterHome a spawn circle per template; stoneWallet the spirit
	// stone wallet key (eco/currencies row id).
	side        []ch1Side
	groups      map[string]ch1Group
	personal    []ch1Personal
	observe     map[string]ch1Observe
	landmarks   map[string]ch1Landmark
	speakers    map[string]string
	escortMech  map[string]bool
	monsterHome map[string]geom.Pt
	stoneWallet string
}

func (d *ch1Data) quest(id string) (ch1Quest, bool) {
	for _, q := range d.chain {
		if q.id == id {
			return q, true
		}
	}
	return ch1Quest{}, false
}

// prereqsOf is a main or side quest's prerequisites.
func (d *ch1Data) prereqsOf(id string) ([]string, bool) {
	if q, ok := d.quest(id); ok {
		return q.prereqs, true
	}
	if q, ok := d.sideQuest(id); ok {
		return q.prereqs, true
	}
	return nil, false
}

// markPrereqsDone marks, for every quest the server shows, its
// prerequisites (transitively) as completed.
func (d *ch1Data) markPrereqsDone(quests []*pb.QuestTrack, done map[string]bool) {
	var mark func(id string)
	mark = func(id string) {
		prereqs, ok := d.prereqsOf(id)
		if !ok {
			return
		}
		for _, p := range prereqs {
			if !done[p] {
				done[p] = true
				mark(p)
			}
		}
	}
	for _, q := range quests {
		mark(q.GetQuestId())
	}
}

// Defaults of the bot's own (engineering values of the test tool).
const (
	// talkMarginMm keeps the bot this far inside the service distance.
	talkMarginMm = 1000
	// mmPerM converts configuration metres.
	mmPerM = 1000
)

// loadCh1Data reads the chapter's configuration and the map m.
func loadCh1Data(dataDir string, m *mapdata.Map) (*ch1Data, error) {
	snap, err := worldload.Config(filepath.Join(dataDir, "config"), filepath.Join(dataDir, "schema"))
	if err != nil {
		return nil, err
	}
	return bindCh1Data(snap.TableRows, m)
}

func bindCh1Data(rows func(string) []gamedata.Row, m *mapdata.Map) (*ch1Data, error) {
	d := &ch1Data{objectives: map[string]ch1Objective{}, tutorial: map[string]ch1TutorialStep{}, npcPos: map[string]geom.Pt{},
		markers: map[string]mapdata.Marker{}, tutorialMonsters: map[string]bool{}}
	for _, mk := range m.Markers() {
		d.markers[mk.ID] = mk
	}
	for _, r := range rows("quest/quests") {
		if str(r.Data["type"]) != "MAIN" || str(r.Data["status"]) == "inactive" {
			continue
		}
		n, _ := toInt(r.Data["required_node"])
		d.chain = append(d.chain, ch1Quest{id: str(r.Data["quest_id"]), acceptNPC: str(r.Data["accept_npc_id"]),
			submitNPC: str(r.Data["submit_npc_id"]), requiredNode: uint32(n), prereqs: strs(r.Data["prerequisites"])})
	}
	if len(d.chain) == 0 {
		return nil, fmt.Errorf("配置里没有主线任务")
	}
	d.final = d.chain[len(d.chain)-1].id
	bindObjectives(d, rows)
	for _, r := range rows("npc/npcs") {
		if str(r.Data["map_id"]) != m.ID() {
			continue
		}
		if mk, ok := d.markers[str(r.Data["stand_marker_id"])]; ok {
			d.npcPos[str(r.Data["npc_id"])] = mk.Center
		}
	}
	d.talkReachMm = 0
	for _, r := range rows("npc/shops") {
		if str(r.Data["type"]) != "QUEST" {
			continue
		}
		if v, ok := toInt(r.Data["distance"]); ok && (d.talkReachMm == 0 || v*mmPerM < d.talkReachMm) {
			d.talkReachMm = v * mmPerM
		}
	}
	d.talkReachMm = max(d.talkReachMm-talkMarginMm, talkMarginMm)
	bindRestData(d, rows, m)
	bindPotionData(d, rows, m)
	bindSideData(d, rows, m.ID())
	bindMonsterHomes(d, rows, m)
	return d, nil
}

// bindObjectives reads the objective rows and the tutorial steps.
func bindObjectives(d *ch1Data, rows func(string) []gamedata.Row) {
	for _, r := range rows("quest/objectives") {
		d.objectives[str(r.Data["id"])] = ch1Objective{kind: str(r.Data["event_type"]), monsters: strs(r.Data["monster_ids"]),
			mechanic: str(r.Data["mechanic_event_id"]), dialogue: str(r.Data["dialogue_id"])}
	}
	for _, r := range rows("quest/tutorial_steps") {
		st := ch1TutorialStep{completion: str(r.Data["completion"]), targets: strs(r.Data["target_monster_ids"]),
			npc: str(r.Data["npc_id"]), markers: strs(r.Data["world_marker_ids"])}
		d.tutorial[str(r.Data["id"])] = st
		for _, t := range st.targets {
			d.tutorialMonsters[t] = true
		}
	}
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func strs(v any) []string {
	l, _ := v.([]any)
	var out []string
	for _, x := range l {
		if s, ok := x.(string); ok && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
