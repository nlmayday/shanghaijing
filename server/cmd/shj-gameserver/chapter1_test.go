package main

import (
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
	"github.com/nlmayday/shanghaijing/server/internal/world/igroup"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-S07e end to end: a new character plays chapter 1 (MQ101–MQ106) on
// the dev stores with the formal configuration, through the process's own
// asset kernel (accept, dialogue choice and submit at the NPCs, the node
// gates) and the world's quest port (the facts the map loop hands out:
// interactions, the landmark walk-in, the heavy-hit dodge, with the
// request IDs the world builds) and the kill settlement's quest hook. The
// realm node, which the realm breakthrough raises (P2-B09), is written
// directly before MQ103, MQ105 and MQ106; each gate is first checked to
// refuse one node below.
type chapterRig struct {
	t     *testing.T
	f     *persisttest.Fixture
	k     *assetKernel
	qp    questPort
	clk   *clock.Fake
	char  int64
	acct  int64
	seq   int
	death int64
	// setNode, when set, raises the realm node instead of the direct
	// write (P2-S06b: the GM command).
	setNode func(n int)
	// client, when set, sends the asset commands through the assembled
	// process as the client does (chapter1_client_test.go).
	client *chapterClient
	// groups are the formal ordered interaction groups and steps the
	// character's steps on them, as the map loop keeps them (P2-D18).
	groups *igroup.Set
	steps  map[string]igroup.Progress
	// class is the character's class (P2-D19: SQ106's faction view for
	// all four classes); "" is qmj.
	class string
}

func newChapterRig(t *testing.T) *chapterRig {
	t.Helper()
	return newChapterRigOf(t, "qmj")
}

// newChapterRigOf is newChapterRig with a character of class.
func newChapterRigOf(t *testing.T, class string) *chapterRig {
	t.Helper()
	f := persisttest.New(t)
	s, err := loadSettings(getenvOf(devEnv(t)))
	if err != nil {
		t.Fatal(err)
	}
	p, err := prepare(context.Background(), s, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(time.Now().UTC().Truncate(time.Millisecond))
	k, err := newAssetKernel(p, f.Pool, clk, id.NewSequence(7_000_000), telemetry.Nop{}, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	// Exec runs the accept triggers' QUEST_ACCEPT (P2-B20; SQ107, P2-D18) as assemble.go wires it.
	book, err := quest.NewBook(quest.BookDeps{Pool: f.Pool, Rules: k.quests, Clock: clk, Events: k.events,
		Log: slog.New(slog.DiscardHandler), Exec: k.exec})
	if err != nil {
		t.Fatal(err)
	}
	groups, err := igroup.SetFrom(p.snap.ActiveRows(igroup.Table))
	if err != nil {
		t.Fatal(err)
	}
	r := &chapterRig{t: t, f: f, k: k, clk: clk, char: 9101, acct: 91, death: 4_000_000,
		qp:     questPort{book: book, deliver: k.deliver, log: slog.New(slog.DiscardHandler)},
		groups: groups, steps: map[string]igroup.Progress{}, class: class}
	r.newCharacter()
	return r
}

func (r *chapterRig) newCharacter() {
	ctx, at := context.Background(), r.clk.Now()
	db := accountdb.New(r.f.Pool)
	if err := db.CreateAccount(ctx, account.Account{ID: r.acct, AuthState: account.AuthAuthenticated, CreatedAt: at,
		UpdatedAt: at}, account.Credential{ID: 9191, AccountID: r.acct, Method: account.MethodPwd, Identifier: "ch1",
		SecretHash: "$argon2id$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", CreatedAt: at, UpdatedAt: at}); err != nil {
		r.t.Fatal(err)
	}
	class := r.class
	if class == "" {
		class = "qmj"
	}
	if err := db.CreateCharacter(ctx, account.Character{ID: r.char, AccountID: r.acct, ClassID: class, DisplayName: "青丘行",
		Appearance: map[string]string{"preset_id": "p1"}, CreateRequestID: "ch1", CreatedAt: at, UpdatedAt: at}, "青丘行"); err != nil {
		r.t.Fatal(err)
	}
	if err := r.k.backfill.EnsureAssets(ctx, r.char, r.acct); err != nil {
		r.t.Fatal(err)
	}
}

// run executes an asset command of the character at NPC npc.
func (r *chapterRig) run(npc string, op pb.AssetOperation, body *pb.AssetCommand) *pb.AssetCommandResult {
	r.t.Helper()
	r.seq++
	body.RequestId, body.Operation = fmt.Sprintf("ch1-%d", r.seq), op
	if r.client != nil {
		return r.client.exec(npc, body)
	}
	cmd, err := tx.FromProto(tx.ScopeCharacter, r.char, r.acct, body, r.clk.Now(), 1)
	if err != nil {
		r.t.Fatal(err)
	}
	cmd.NPC = npc
	r.clk.Advance(time.Second)
	return r.k.exec.Execute(context.Background(), cmd).Result
}

func (r *chapterRig) accept(npc, questID string) *pb.AssetCommandResult {
	return r.run(npc, pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT, &pb.AssetCommand{
		Body: &pb.AssetCommand_QuestAccept{QuestAccept: &pb.QuestAccept{QuestId: questID, NpcEntityId: 7}}})
}

func (r *chapterRig) choose(npc, dialogue, option string) *pb.AssetCommandResult {
	return r.run(npc, pb.AssetOperation_ASSET_OPERATION_DIALOGUE_CHOOSE, &pb.AssetCommand{
		Body: &pb.AssetCommand_DialogueChoose{DialogueChoose: &pb.DialogueChoose{NpcEntityId: 7, DialogueId: dialogue,
			OptionId: option}}})
}

func (r *chapterRig) submit(npc, questID string) *pb.AssetCommandResult {
	return r.run(npc, pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT, &pb.AssetCommand{
		Body: &pb.AssetCommand_QuestSubmit{QuestSubmit: &pb.QuestSubmit{QuestId: questID, NpcEntityId: 7}}})
}

func (r *chapterRig) ok(what string, res *pb.AssetCommandResult) {
	r.t.Helper()
	if res.GetResult() != pb.AssetResult_ASSET_RESULT_SUCCESS {
		r.t.Fatalf("%s: %s %s", what, res.GetResult(), res.GetErrorCode())
	}
}

// fact records a world fact through the quest port as the world does.
func (r *chapterRig) fact(kind, ref, root string) {
	r.t.Helper()
	if r.client != nil {
		r.client.beat() // a long run of facts must not let the connection's heartbeat lapse (P2-D19)
	}
	if _, err := r.qp.RecordQuestEvent(context.Background(), port.QuestEvent{Character: port.CharacterID(r.char),
		Kind: kind, Ref: ref, MapID: "w01", RootEventID: root}); err != nil {
		r.t.Fatalf("%s %s: %v", kind, ref, err)
	}
}

func (r *chapterRig) interact(marker string) {
	r.fact(port.QuestInteract, marker, fmt.Sprintf("interact:%d:w01:%s", r.char, marker))
}

// kill settles one kill of monster with the character eligible, through
// the kill settlement's quest hook in its own transaction.
func (r *chapterRig) kill(monster string) {
	r.t.Helper()
	r.death++
	err := pgx.BeginFunc(context.Background(), r.f.Pool, func(q pgx.Tx) error {
		_, err := questKillHook{}.OnKill(context.Background(), q, loot.Settled{DeathEvent: fmt.Sprint(r.death),
			MonsterID: monster, MapID: "w01", Eligible: []int64{r.char}, At: r.clk.Now()})
		return err
	})
	if err != nil {
		r.t.Fatalf("kill %s: %v", monster, err)
	}
}

// node writes the character's realm node (what REALM_BREAKTHROUGH raises).
func (r *chapterRig) node(n int) {
	r.t.Helper()
	if r.setNode != nil {
		r.setNode(n)
		return
	}
	if _, err := r.f.Pool.Exec(context.Background(), `INSERT INTO character_progress (character_id, realm_node, updated_at)
		VALUES ($1, $2, $3) ON CONFLICT (character_id) DO UPDATE SET realm_node = EXCLUDED.realm_node,
		updated_at = EXCLUDED.updated_at`, r.char, n, r.clk.Now()); err != nil {
		r.t.Fatal(err)
	}
}

// gate checks questID is refused one node below need, then raises the
// node and accepts it.
func (r *chapterRig) gate(npc, questID string, need int) {
	r.t.Helper()
	r.node(need - 1)
	if res := r.accept(npc, questID); res.GetErrorCode() != pb.ErrorCode_ERROR_CODE_QUEST_NODE_INSUFFICIENT {
		r.t.Fatalf("%s at node %d: %s %s", questID, need-1, res.GetResult(), res.GetErrorCode())
	}
	r.node(need)
	r.ok("accept "+questID, r.accept(npc, questID))
}

// completable reads the log and wants questID completable at its NPC.
func (r *chapterRig) completable(questID string) {
	r.t.Helper()
	l, err := r.qp.QuestLog(context.Background(), port.CharacterID(r.char))
	if err != nil {
		r.t.Fatal(err)
	}
	for _, o := range l.Offers {
		if o.Entry.GetQuestId() == questID && o.Entry.GetState() == pb.QuestState_QUEST_STATE_COMPLETABLE {
			return
		}
	}
	r.t.Fatalf("%s not completable: tracks %v, offers %v", questID, l.Tracks, l.Offers)
}

// menuChoice reads the log and wants exactly one IN_PROGRESS (ACTIVE)
// entry of questID in npc's menu, carrying dialogue with options (P2-S07f
// part 3), and none at any other NPC; it returns the entry.
func (r *chapterRig) menuChoice(npc, questID, dialogue string, options ...string) *pb.NpcQuestEntry {
	r.t.Helper()
	l, err := r.qp.QuestLog(context.Background(), port.CharacterID(r.char))
	if err != nil {
		r.t.Fatal(err)
	}
	var found *pb.NpcQuestEntry
	for _, o := range l.Offers {
		if o.Entry.GetQuestId() != questID || o.Entry.GetState() != pb.QuestState_QUEST_STATE_ACTIVE {
			continue
		}
		if o.NPC != npc || found != nil {
			r.t.Fatalf("%s: in-progress entry at %s (want only %s), offers %v", questID, o.NPC, npc, l.Offers)
		}
		found = o.Entry
	}
	if found == nil {
		r.t.Fatalf("%s: no in-progress entry at %s, offers %v", questID, npc, l.Offers)
	}
	d := found.GetDialogue()
	if d.GetDialogueId() != dialogue || len(d.GetLines()) == 0 {
		r.t.Fatalf("%s entry dialogue %v, want %s", questID, d, dialogue)
	}
	var got []string
	for _, o := range d.GetLines()[0].GetOptions() {
		got = append(got, o.GetOptionId())
	}
	if fmt.Sprint(got) != fmt.Sprint(options) {
		r.t.Fatalf("%s entry options %v, want %v", questID, got, options)
	}
	return found
}

// chooseFromMenu answers a CHOICE objective the way the client does: from
// the NPC menu's in-progress entry, with its dialogue and first option;
// afterwards the entry is gone and the quest is completable.
func (r *chapterRig) chooseFromMenu(npc, questID, dialogue string, options ...string) {
	r.t.Helper()
	e := r.menuChoice(npc, questID, dialogue, options...)
	line := e.GetDialogue().GetLines()[0]
	r.ok("choose "+questID, r.choose(npc, line.GetDialogueId(), line.GetOptions()[0].GetOptionId()))
	l, err := r.qp.QuestLog(context.Background(), port.CharacterID(r.char))
	if err != nil {
		r.t.Fatal(err)
	}
	for _, o := range l.Offers {
		if o.Entry.GetQuestId() == questID && o.Entry.GetState() == pb.QuestState_QUEST_STATE_ACTIVE {
			r.t.Fatalf("%s still listed in progress after the choice", questID)
		}
	}
	r.completable(questID)
}

// objectiveView is the objective's view in the character's log.
func (r *chapterRig) objectiveView(questID, objectiveID string) *pb.QuestObjective {
	r.t.Helper()
	l, err := r.qp.QuestLog(context.Background(), port.CharacterID(r.char))
	if err != nil {
		r.t.Fatal(err)
	}
	for _, tr := range l.Tracks {
		if tr.GetQuestId() != questID {
			continue
		}
		for _, o := range tr.GetObjectives() {
			if o.GetObjectiveId() == objectiveID {
				return o
			}
		}
	}
	r.t.Fatalf("%s/%s not in the log %v", questID, objectiveID, l.Tracks)
	return nil
}

// submitStand wants questID's track in the log in state st, naming MQ102's
// hand-in NPC npc_wl_02 at its w01 stand (35 m, 42.5 m) (P2-S07f 补).
func (r *chapterRig) submitStand(questID string, st pb.QuestState) {
	r.t.Helper()
	l, err := r.qp.QuestLog(context.Background(), port.CharacterID(r.char))
	if err != nil {
		r.t.Fatal(err)
	}
	for _, tr := range l.Tracks {
		if tr.GetQuestId() != questID {
			continue
		}
		if tr.GetState() != st || tr.GetSubmitNpcId() != "npc_wl_02" || tr.GetSubmitMapId() != "w01" ||
			tr.GetSubmitPosition().GetXMm() != 35_000 || tr.GetSubmitPosition().GetYMm() != 42_500 {
			r.t.Fatalf("%s track %v, want %v handed in to npc_wl_02 at w01 (35000, 42500)", questID, tr, st)
		}
		return
	}
	r.t.Fatalf("%s not in the log %v", questID, l.Tracks)
}

// P2-S07f part 3: a quest in progress with an unfinished CHOICE objective
// is listed at the dialogue's speaker with the dialogue and its options;
// the choice made, the quest is listed COMPLETABLE. The CHOICE objective
// carries no marker and no target (part 2).
func TestP2S07fChoiceListedAtTheSpeaker(t *testing.T) {
	r := newChapterRig(t)
	r.ok("accept mq101", r.accept("npc_qh_01", "mq101"))
	if o := r.objectiveView("mq101", "obj_mq101_meet"); o.GetInteractMarkerId() != "" || o.GetTargetMapId() != "" ||
		o.GetTargetPosition() != nil {
		r.t.Fatalf("CHOICE objective carries a target: %v", o)
	}
	r.chooseFromMenu("npc_qh_01", "mq101", "dlg_mq101_c01", "mq101_reply", "mq101_nod")
}

// The chapter goes through the NPC precheck as the client does
// (总指挥 2026-12-26): each accept, choice and submit opens the NPC's menu
// from within 3 m first; a quest NPC's menu from beyond 3 m is refused.
func TestP2S07eChapterOneOnDevStores(t *testing.T) {
	r := newClientChapterRig(t)
	r.ok("accept mq101", r.accept("npc_qh_01", "mq101"))
	r.chooseFromMenu("npc_qh_01", "mq101", "dlg_mq101_c01", "mq101_reply", "mq101_nod")
	r.ok("submit mq101", r.submit("npc_qh_01", "mq101"))

	r.ok("accept mq102", r.accept("npc_qh_01", "mq102"))
	// P2-S07f part 2: the log the world gets carries the markers and positions.
	for i, want := range [][2]int32{{57_000, 120_000}, {107_000, 168_000}, {135_000, 126_000}} {
		o := r.objectiveView("mq102", fmt.Sprintf("obj_mq102_trace_%d", i+1))
		if o.GetInteractMarkerId() != fmt.Sprintf("int_qh_mq102_%d", i+1) || o.GetTargetMapId() != "w01" ||
			o.GetTargetPosition().GetXMm() != want[0] || o.GetTargetPosition().GetYMm() != want[1] {
			r.t.Fatalf("mq102 objective %d view %v", i+1, o)
		}
	}
	r.submitStand("mq102", pb.QuestState_QUEST_STATE_ACTIVE)
	for _, m := range []string{"int_qh_mq102_1", "int_qh_mq102_2", "int_qh_mq102_3"} {
		r.interact(m)
	}
	// P2-S07f 补 (前端 P2-C17): completable, nothing left to walk to but the
	// hand-in NPC, which the track still names.
	r.submitStand("mq102", pb.QuestState_QUEST_STATE_COMPLETABLE)
	r.chapterTail()
	r.client.farMenuRefused("npc_wl_02")
}

// chapterTail plays MQ102's submit through MQ106.
func (r *chapterRig) chapterTail() {
	r.t.Helper()
	r.completable("mq102")
	r.ok("submit mq102", r.submit(submitNPC(r, "mq102"), "mq102"))

	r.gate("npc_qh_04", "mq103", 2)
	r.fact(port.QuestVisitLandmark, "lm_qh_duanwei", fmt.Sprintf("landmark:%d:lm_qh_duanwei", r.char))
	for range 6 {
		r.kill("m102")
	}
	r.completable("mq103")
	r.ok("submit mq103", r.submit("npc_qh_04", "mq103"))

	r.ok("accept mq104", r.accept("npc_qh_02", "mq104"))
	r.chooseFromMenu("npc_qh_02", "mq104", "dlg_mq104_m01", "mq104_ready", "mq104_nod")
	r.ok("submit mq104", r.submit("npc_qh_02", "mq104"))

	r.gate("npc_qm_02", "mq105", 3)
	r.kill("m104")
	r.fact(port.QuestMechanic, port.MechanicHeavyHitDodged,
		fmt.Sprintf("%s:w01:%d:%d:%d", port.QuestMechanic, 123_450, 77, r.char))
	r.completable("mq105")
	r.ok("submit mq105", r.submit("npc_qm_02", "mq105"))

	r.gate(acceptNPC(r, "mq106"), "mq106", 4)
	for _, m := range []string{"int_qh_mq106_1", "int_qh_mq106_2", "int_qh_mq106_3"} {
		r.interact(m)
	}
	r.completable("mq106")
	gear := r.equipmentCount()
	r.ok("submit mq106", r.submit(submitNPC(r, "mq106"), "mq106"))
	// P2-B15 (QUEST-B02 MQ106): completed by the personal investigation with
	// no public event, it grants no equipment (none of the event's rare pool).
	if got := r.equipmentCount(); got != gear {
		r.t.Fatalf("mq106 by the personal investigation granted %d equipment pieces", got-gear)
	}
	var done int
	if err := r.f.Pool.QueryRow(context.Background(), `SELECT count(*) FROM quest_instances WHERE character_id = $1
		AND state = 'COMPLETED' AND quest_id LIKE 'mq10%'`, r.char).Scan(&done); err != nil || done != 6 {
		r.t.Fatalf("%d chapter quests completed (%v), want 6", done, err)
	}
}

// equipmentCount is the equipment pieces the character owns, wherever they lie.
func (r *chapterRig) equipmentCount() int {
	r.t.Helper()
	var n int
	if err := r.f.Pool.QueryRow(context.Background(), `SELECT count(*) FROM equipment_instances e
		JOIN items i ON i.item_id = e.item_id WHERE i.owner_character_id = $1`, r.char).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

func submitNPC(r *chapterRig, questID string) string {
	q, ok := r.k.quests.Quest(questID)
	if !ok {
		r.t.Fatalf("quest %s not configured", questID)
	}
	return q.SubmitNPC
}

func acceptNPC(r *chapterRig, questID string) string {
	q, ok := r.k.quests.Quest(questID)
	if !ok {
		r.t.Fatalf("quest %s not configured", questID)
	}
	return q.AcceptNPC
}
