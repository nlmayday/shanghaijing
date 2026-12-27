package quest

import (
	"fmt"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// ClassesTable lists the classes (the four combat factions) a faction-view
// screen covers, each with exactly one line (P2-B19).
const ClassesTable = "class/classes"

// factionView is one class's line on a faction-view screen
// (dialogue_refs.faction_views; 03_content/11 §7.2 V01–V04).
type factionView struct {
	class, speaker, text string
}

// bindFactionViews reads a screen's faction views in configuration order
// (V01 青冥, V02 镇岳, V03 百草, V04 万灵).
func bindFactionViews(row map[string]any) []factionView {
	list, _ := row["faction_views"].([]any)
	out := make([]factionView, 0, len(list))
	for _, x := range list {
		m, _ := x.(map[string]any)
		out = append(out, factionView{class: str(m["class_id"]), speaker: str(m["speaker_npc_id"]),
			text: str(m["text_key"])})
	}
	return out
}

// checkFactionViews rejects a faction-view screen that misses a class's
// line or lists one twice (a missing key may not be published,
// 03_content/11 §7.1 末段), and one that is not a single confirm option
// not affecting the outcome (§7.2: no choice key). The data check
// CFG-X-FACTION-VIEW says the same before release.
func checkFactionViews(src Source, dialogues map[string]dialogue) error {
	var classes []string
	for _, row := range src.ActiveRows(ClassesTable) {
		classes = append(classes, str(row["class_id"]))
	}
	for id, d := range dialogues {
		if len(d.views) == 0 {
			continue
		}
		seen := map[string]bool{}
		for _, v := range d.views {
			if seen[v.class] {
				return fmt.Errorf("quest: faction-view screen %s lists class %s twice", id, v.class)
			}
			seen[v.class] = true
		}
		for _, c := range classes {
			if !seen[c] {
				return fmt.Errorf("quest: faction-view screen %s: class %s is missing its line", id, c)
			}
		}
		if len(d.choices) != 1 || d.choices[0].affects {
			return fmt.Errorf("quest: faction-view screen %s needs exactly one confirm option not affecting the outcome",
				id)
		}
	}
	return nil
}

// DialogueFor is the dialogue view a character of class sees (P2-B19): a
// faction-view screen carries only that class's line (its envoy as the
// speaker, FactionClassId set); other screens are as Dialogue.
func (r Rules) DialogueFor(start, class string) *pb.DialogueView {
	v := r.Dialogue(start)
	for _, line := range v.GetLines() {
		for _, fv := range r.dialogues[line.GetDialogueId()].views {
			if fv.class == class {
				line.FactionClassId, line.SpeakerNpcId, line.TextKey = fv.class, fv.speaker, fv.text
				break
			}
		}
	}
	return v
}

// FactionViews are every faction line of the dialogue's screens (P2-B19),
// screen by screen in expansion order, each in configuration order: the
// quest log's read-only list (nil for a dialogue without faction views).
func (r Rules) FactionViews(start string) []*pb.FactionViewLine {
	var out []*pb.FactionViewLine
	for _, id := range r.screens(start) {
		for _, fv := range r.dialogues[id].views {
			out = append(out, &pb.FactionViewLine{DialogueId: id, ClassId: fv.class, SpeakerNpcId: fv.speaker,
				TextKey: fv.text})
		}
	}
	return out
}
