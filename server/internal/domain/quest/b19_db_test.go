package quest_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-B19 on a temporary schema: the log and the NPC menu carry only the
// character's own faction line; listening completes for every class
// through the CHOICE dedupe, grants nothing; the log lists all four lines.

func (v *env) setClass(t *testing.T, c int64, class string) {
	t.Helper()
	v.exec(t, `UPDATE characters SET class_id = $2 WHERE character_id = $1`, c, class)
}

func fvOffer(t *testing.T, l quest.Log, state pb.QuestState) *pb.NpcQuestEntry {
	t.Helper()
	for _, o := range l.Offers {
		if o.Entry.GetQuestId() == "q_fv" && o.Entry.GetState() == state {
			if o.NPC != "npc_lu" {
				t.Fatalf("q_fv offered at %s, want the screen's npc_lu", o.NPC)
			}
			return o.Entry
		}
	}
	t.Fatalf("q_fv %s not offered: %+v", state, l.Offers)
	return nil
}

func TestFactionViewLogSendsEachClassItsOwnLine(t *testing.T) {
	v := newEnvWith(t, factionConfig(""))
	ok(t, v.accept(t, char, "acc-fv", "q_fv"))
	for _, f := range factionClasses {
		v.setClass(t, char, f.class)
		l := v.log(t)
		lines := objectiveOf(t, l, "q_fv", "o_fv").GetDialogue().GetLines()
		if len(lines) != 1 || lines[0].GetTextKey() != f.text || lines[0].GetFactionClassId() != f.class ||
			lines[0].GetSpeakerNpcId() != f.speaker {
			t.Fatalf("%s: tracker lines %v, want only %s", f.class, lines, f.text)
		}
		menu := fvOffer(t, l, pb.QuestState_QUEST_STATE_ACTIVE).GetDialogue().GetLines()
		if len(menu) != 1 || menu[0].GetTextKey() != f.text {
			t.Fatalf("%s: menu lines %v, want only %s", f.class, menu, f.text)
		}
	}
}

func TestListenToOwnFactionLineCompletesForEveryClass(t *testing.T) {
	for _, f := range factionClasses {
		v := newEnvWith(t, factionConfig(""))
		v.setClass(t, char, f.class)
		before := v.grants(t)
		ok(t, v.accept(t, char, "acc-fv", "q_fv"))
		ok(t, v.choose(t, char, "listen", "dlg_fv", "heard"))
		if s := v.state(t, char, "q_fv"); s != "COMPLETABLE" {
			t.Fatalf("%s: q_fv %s, want COMPLETABLE", f.class, s)
		}
		if got := v.grants(t); got != before {
			t.Fatalf("%s: listening changed skills, power or assets: %v -> %v", f.class, before, got)
		}
	}
}

// The listen counts once per root event (the CHOICE dedupe): a replay of
// the command returns the stored result, a second listen is refused.
func TestListenCountsOnce(t *testing.T) {
	v := newEnvWith(t, factionConfig(""))
	v.setClass(t, char, "bcd")
	ok(t, v.accept(t, char, "acc-fv", "q_fv"))
	ok(t, v.choose(t, char, "listen", "dlg_fv", "heard"))
	if r := v.reply(t, char, listenBody("listen")); !r.Replayed {
		t.Fatal("replayed listen executed again")
	}
	refused(t, v.choose(t, char, "listen-2", "dlg_fv", "heard"), pb.ErrorCode_ERROR_CODE_QUEST_DIALOGUE_INVALID)
	if n := v.int(t, `SELECT count(*) FROM quest_progress_events e JOIN quest_instances i USING (quest_instance_id)
		WHERE i.character_id = $1 AND i.quest_id = 'q_fv'`, char); n != 1 {
		t.Fatalf("%d progress events, want 1", n)
	}
}

func listenBody(req string) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_DIALOGUE_CHOOSE,
		Body: &pb.AssetCommand_DialogueChoose{DialogueChoose: &pb.DialogueChoose{NpcEntityId: 7, DialogueId: "dlg_fv",
			OptionId: "heard"}}}
}

func TestQuestLogListsAllFourLinesReadOnly(t *testing.T) {
	v := newEnvWith(t, factionConfig(""))
	v.setClass(t, char, "wly")
	ok(t, v.accept(t, char, "acc-fv", "q_fv"))
	views := objectiveOf(t, v.log(t), "q_fv", "o_fv").GetFactionViews()
	if len(views) != len(factionClasses) {
		t.Fatalf("log lists %d lines, want 4: %v", len(views), views)
	}
	for i, f := range factionClasses {
		w := views[i]
		if w.GetDialogueId() != "dlg_fv" || w.GetClassId() != f.class || w.GetTextKey() != f.text ||
			w.GetSpeakerNpcId() != f.speaker {
			t.Fatalf("line %d %v, want %s %s", i, w, f.class, f.text)
		}
	}
	// Read-only: another faction's line is no option.
	for _, bad := range []string{"qmj", "loc.dialogue.fv.v01", "zyw"} {
		refused(t, v.choose(t, char, "pick-"+bad, "dlg_fv", bad), pb.ErrorCode_ERROR_CODE_QUEST_DIALOGUE_INVALID)
	}
	if s := v.state(t, char, "q_fv"); s != "ACTIVE" {
		t.Fatalf("q_fv %s after refused picks", s)
	}
	ok(t, v.accept(t, char, "acc-main", "q_main"))
	if o := objectiveOf(t, v.log(t), "q_main", "o_choice"); len(o.GetFactionViews()) != 0 {
		t.Fatalf("plain choice lists faction lines %v", o.GetFactionViews())
	}
}

// grants counts what could carry a skill, power or asset change.
func (v *env) grants(t *testing.T) [5]int64 {
	t.Helper()
	var out [5]int64
	for i, sql := range []string{`SELECT count(*) FROM character_skill_loadouts`,
		`SELECT count(*) FROM character_progress`, `SELECT count(*) FROM items`,
		`SELECT count(*) FROM wallet_entries`, `SELECT count(*) FROM reward_entitlements`} {
		out[i] = v.int(t, sql)
	}
	return out
}
