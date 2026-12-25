package scene_test

import (
	"slices"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-B09 world side: the growth snapshot (versioned like the gear one),
// the panel recomputed whole on a node change with one AttributesSync,
// CultivationChanged and RealmNodeChanged to the player only.

type growthRig struct {
	*gearRig
	loads []port.CharacterID
	cause []scene.GrowthCause
}

func newGrowthRig(t *testing.T) *growthRig {
	t.Helper()
	_, b, _ := combatKit(t)
	g := &growthRig{gearRig: &gearRig{t: t, fr: &frames{}, k: &useKernel{}}}
	r := g.gearRig
	gate, err := assets.New(assets.Config{Kernel: r.k, Downlink: r.fr})
	if err != nil {
		t.Fatal(err)
	}
	r.gate = gate
	gc := &scene.GrowthConfig{Realm: b.Realm.Params, Base: formalCombat.base,
		Unlocks: map[build.ClassID]map[build.Node][]string{
			"qmj": {2: {"qmj_a2"}, 3: {"qmj_a3", "qmj_s1"}, 5: {"qmj_s2"}},
			"zyw": {2: {"zyw_a2"}, 3: {"zyw_a3"}}},
		Reload: func(c port.CharacterID, why scene.GrowthCause) {
			g.loads, g.cause = append(g.loads, c), append(g.cause, why)
		}}
	r.sc = newScene(t, flat{}, scene.Config{MapID: "w01", Downlink: r.fr, Assets: gate, Attr: &b.Attr.Params,
		Session: &session.Rules{PVE: 5000, PVP: 10_000}, Growth: gc})
	an, err := realm.Anchors(b.Realm.Params, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.pl, err = r.sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 9, Conn: "c9", Alive: true,
		Move: move.NewMover(geom.Pt{X: start, Y: start}, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	r.pl.Skills = entity.Loadout{Class: "qmj", Node: 1}
	r.pl.Attrs.SetAnchors(an)
	r.pl.Attrs.Put(attrs.Realm{Params: b.Realm.Params, Node: 1, Class: "qmj", Base: formalCombat.base})
	gate.Track(9, "c9")
	r.tick()
	r.fr.take()
	return g
}

func worldEvents[T any](envs []*pb.Envelope, get func(*pb.WorldEvent) T, zero func(T) bool) []T {
	var out []T
	for _, env := range envs {
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if m := get(ev); !zero(m) {
				out = append(out, m)
			}
		}
	}
	return out
}

func nodeChanges(envs []*pb.Envelope) []*pb.RealmNodeChanged {
	return worldEvents(envs, (*pb.WorldEvent).GetRealmNodeChanged, func(m *pb.RealmNodeChanged) bool { return m == nil })
}

func cultivationChanges(envs []*pb.Envelope) []*pb.CultivationChanged {
	return worldEvents(envs, (*pb.WorldEvent).GetCultivationChanged, func(m *pb.CultivationChanged) bool { return m == nil })
}

// A newer progress with a higher node recomputes the panel at once from
// the new node's bare body (rules/realm, never += or -=), pushes one
// AttributesSync and one RealmNodeChanged with the unlock IDs; the same or
// an older version changes nothing.
func TestGrowthNodeChangeRecomputesPanel(t *testing.T) {
	g := newGrowthRig(t)
	_, b, _ := combatKit(t)
	hp1 := g.stat(attr.StatHPMax)
	p2 := port.Progress{Version: 4, Node: 2, Cultivation: 40, Required: 1500, NameKey: "loc.realm.node_02.name"}
	g.sc.ProgressLoaded(g.now(), 9, p2, scene.GrowthCause{Cultivation: 1040, RootEventID: "drop:7",
		SourceClass: pb.SourceClass_SOURCE_CLASS_NATURAL}, nil)
	if g.pl.Skills.Node != 2 {
		t.Fatalf("node %d, want 2", g.pl.Skills.Node)
	}
	envs := g.tick()
	// The panel is the one a character entering at node 2 gets: built
	// whole from the node's bare body, not adjusted from node 1's.
	an2, err := realm.Anchors(b.Realm.Params, 2)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := g.sc.Entities().Add(entity.Entity{Kind: entity.Player, Character: 10, Conn: "c10", Alive: true,
		Move: move.NewMover(geom.Pt{X: start, Y: start}, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	fresh.Skills = entity.Loadout{Class: "qmj", Node: 2}
	fresh.Attrs.SetAnchors(an2)
	fresh.Attrs.Put(attrs.Realm{Params: b.Realm.Params, Node: 2, Class: "qmj", Base: formalCombat.base})
	g.tick()
	hp2 := g.stat(attr.StatHPMax)
	if hp2 <= hp1 || fresh.Stats.Values != g.pl.Stats.Values {
		t.Fatalf("HP max %d → %d; panel differs from a fresh node-2 character", hp1, hp2)
	}
	g.fr.take()
	if s := attrSyncs(envs); len(s) != 1 || s[0].GetPanelVersion() != g.pl.Stats.PanelVersion {
		t.Fatalf("attribute syncs %v", s)
	}
	nc := nodeChanges(envs)
	if len(nc) != 1 || nc[0].GetFromNode() != 1 || nc[0].GetToNode() != 2 || !slices.Equal(nc[0].GetUnlockIds(), []string{"qmj_a2"}) ||
		nc[0].GetNameKey() != "loc.realm.node_02.name" || nc[0].GetState().GetCultivation() != 40 {
		t.Fatalf("node changes %v (only the own class's unlocks)", nc)
	}
	if next := nc[0].GetState().GetNextUnlockIds(); !slices.Equal(next, []string{"qmj_a3", "qmj_s1"}) {
		t.Fatalf("next unlocks %v, want the own class's node-3 skills", next)
	}
	cc := cultivationChanges(envs)
	if len(cc) != 1 || cc[0].GetDelta() != 1040 || cc[0].GetRootEventId() != "drop:7" || cc[0].GetState().GetRealmNode() != 2 {
		t.Fatalf("cultivation changes %v", cc)
	}
	ver := g.pl.Stats.PanelVersion
	for _, p := range []port.Progress{p2, {Version: 3, Node: 1}} {
		g.sc.ProgressLoaded(g.now(), 9, p, scene.GrowthCause{}, nil)
		envs := g.tick()
		if g.pl.Skills.Node != 2 || g.pl.Stats.PanelVersion != ver || len(attrSyncs(envs)) != 0 || len(nodeChanges(envs)) != 0 {
			t.Fatalf("version %d applied again", p.Version)
		}
	}
	if g.stat(attr.StatHPMax) != hp2 {
		t.Fatal("panel changed by a stale progress")
	}
}

// A jump over several nodes lists every crossed node's own-class unlocks;
// the last node has no next unlocks.
func TestGrowthUnlocksAcrossNodesAndLastNode(t *testing.T) {
	g := newGrowthRig(t)
	g.sc.ProgressLoaded(g.now(), 9, port.Progress{Version: 1, Node: 3}, scene.GrowthCause{}, nil)
	nc := nodeChanges(g.tick())
	if len(nc) != 1 || !slices.Equal(nc[0].GetUnlockIds(), []string{"qmj_a2", "qmj_a3", "qmj_s1"}) ||
		len(nc[0].GetState().GetNextUnlockIds()) != 0 {
		t.Fatalf("node changes %v", nc)
	}
	_, b, _ := combatKit(t)
	last := build.Node(len(b.Realm.Params.Nodes))
	g.sc.ProgressLoaded(g.now(), 9, port.Progress{Version: 2, Node: last}, scene.GrowthCause{}, nil)
	nc = nodeChanges(g.tick())
	if len(nc) != 1 || nc[0].GetToNode() != uint32(last) || len(nc[0].GetState().GetNextUnlockIds()) != 0 ||
		len(g.pl.Skills.NextUnlocks) != 0 {
		t.Fatalf("last node changes %v next %v", nc, g.pl.Skills.NextUnlocks)
	}
}

// Cultivation inside the node: CultivationChanged only, no panel change.
func TestGrowthCultivationOnly(t *testing.T) {
	g := newGrowthRig(t)
	ver := g.pl.Stats.PanelVersion
	g.sc.ProgressLoaded(g.now(), 9, port.Progress{Version: 1, Node: 1, Cultivation: 10, Required: 1000}, scene.GrowthCause{
		Cultivation: 10, RootEventID: "drop:1", SourceClass: pb.SourceClass_SOURCE_CLASS_NATURAL}, nil)
	envs := g.tick()
	if len(attrSyncs(envs)) != 0 || len(nodeChanges(envs)) != 0 || g.pl.Stats.PanelVersion != ver {
		t.Fatal("cultivation inside a node changed the panel")
	}
	cc := cultivationChanges(envs)
	if len(cc) != 1 || cc[0].GetState().GetCultivation() != 10 || cc[0].GetState().GetCultivationRequired() != 1000 {
		t.Fatalf("cultivation changes %v", cc)
	}
}

// CultivationChanged.delta is what reached the character and capped tells
// a cut (P2-B09c, 总指挥 2026-12-15): a whole grant cut still tells the
// player (delta 0, capped), a reload without cultivation tells nothing.
func TestGrowthCultivationDeltaAndCapped(t *testing.T) {
	cases := []struct {
		name   string
		why    scene.GrowthCause
		events int
		delta  int64
		capped bool
	}{
		{"credited whole", scene.GrowthCause{Cultivation: 10}, 1, 10, false},
		{"partly cut", scene.GrowthCause{Cultivation: 4, Capped: true}, 1, 4, true},
		{"wholly cut", scene.GrowthCause{Capped: true}, 1, 0, true},
		{"nothing", scene.GrowthCause{}, 0, 0, false},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := newGrowthRig(t)
			why := c.why
			why.RootEventID, why.SourceClass = "drop:9", pb.SourceClass_SOURCE_CLASS_NATURAL
			p := port.Progress{Version: uint64(i + 1), Node: 4, Cultivation: 3500, Required: 3500, Full: true}
			g.sc.ProgressLoaded(g.now(), 9, p, why, nil)
			cc := cultivationChanges(g.tick())
			if len(cc) != c.events {
				t.Fatalf("%d CultivationChanged, want %d", len(cc), c.events)
			}
			if c.events == 0 {
				return
			}
			if cc[0].GetDelta() != c.delta || cc[0].GetCapped() != c.capped || cc[0].GetRootEventId() != "drop:9" ||
				!cc[0].GetState().GetCultivationFull() {
				t.Fatalf("event %v, want delta %d capped %v full", cc[0], c.delta, c.capped)
			}
		})
	}
}

// A committed breakthrough asks for the progress.
func TestGrowthReloadAfterBreakthrough(t *testing.T) {
	g := newGrowthRig(t)
	env := &pb.Envelope{RequestId: "bt", Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: "bt",
		Operation: pb.AssetOperation_ASSET_OPERATION_REALM_BREAKTHROUGH,
		Body:      &pb.AssetCommand_RealmBreakthrough{RealmBreakthrough: &pb.RealmBreakthrough{TargetNode: 5}}}}}
	g.tick(env)
	req, done := g.k.last()
	done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: req.RequestID, Operation: req.Command.GetOperation(),
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: int64(g.at())}})
	g.tick()
	if len(g.loads) != 1 || g.loads[0] != 9 || g.cause[0].Cultivation != 0 {
		t.Fatalf("loads %v %v", g.loads, g.cause)
	}
}

// Death takes no cultivation and no node (06 §2): nothing about growth
// changes when the player dies.
func TestGrowthDeathKeepsProgress(t *testing.T) {
	g := newGrowthRig(t)
	p := port.Progress{Version: 2, Node: 2, Cultivation: 300, Required: 1500}
	g.sc.ProgressLoaded(g.now(), 9, p, scene.GrowthCause{}, nil)
	g.tick()
	g.sc.DamageForTest(g.now(), g.pl, g.pl, g.pl.Combat.HP+10)
	g.tick()
	g.tick()
	if g.pl.Alive || g.pl.Skills.Node != 2 || g.pl.Skills.Progress != p {
		t.Fatalf("after death: alive %v node %d progress %+v", g.pl.Alive, g.pl.Skills.Node, g.pl.Skills.Progress)
	}
	if len(g.loads) != 0 {
		t.Error("death asked for a progress reload")
	}
}

// A committed kill settlement asks for every recipient's progress with
// the cultivation its entry committed (the settlement result's credit:
// what reached the character and whether a cap cut it, P2-B09c), not the
// plan's grant; a refused one asks for nothing.
func TestGrowthReloadAfterKillSettled(t *testing.T) {
	for _, c := range []struct {
		name   string
		cut    int64 // offered − amount
		capped bool
	}{{"credited whole", 0, false}, {"partly cut", 1, true}, {"wholly cut", -1, true}} {
		t.Run(c.name, func(t *testing.T) {
			_, b, _ := combatKit(t)
			var loads []port.CharacterID
			var causes []scene.GrowthCause
			g := newGroundRig(t, func(cfg *scene.Config) {
				cfg.Growth = &scene.GrowthConfig{Realm: b.Realm.Params, Base: formalCombat.base,
					Reload: func(c port.CharacterID, why scene.GrowthCause) { loads, causes = append(loads, c), append(causes, why) }}
			})
			g.killDummy(t)
			p := g.plans[0]
			res := lootplan.SettleResult{DeathEvent: p.DeathEvent}
			var want []port.CharacterID
			var amount int64
			for _, gr := range p.Grants {
				if gr.Cultivation > 0 {
					want = append(want, port.CharacterID(gr.CharacterID))
					amount = gr.Cultivation - c.cut
					if c.cut < 0 {
						amount = 0
					}
					res.Cultivation = append(res.Cultivation, lootplan.CultivationCredit{CharacterID: gr.CharacterID,
						Amount: amount, Offered: gr.Cultivation})
				}
			}
			if len(want) == 0 {
				t.Fatal("setup: the kill grants no cultivation")
			}
			g.sc.KillSettled(zone.Tick{Seq: g.n, At: g.at()}, p.DeathEvent, res, nil)
			if !slices.Equal(loads, want) || causes[0].Cultivation != amount || causes[0].Capped != c.capped ||
				causes[0].RootEventID != p.DeathEvent.RootEvent() {
				t.Fatalf("loads %v causes %+v, want %v with %d capped %v", loads, causes, want, amount, c.capped)
			}
		})
	}
}

// A refused settlement asks for nothing.
func TestGrowthNoReloadAfterRefusedSettlement(t *testing.T) {
	_, b, _ := combatKit(t)
	var loads []port.CharacterID
	g := newGroundRig(t, func(c *scene.Config) {
		c.Growth = &scene.GrowthConfig{Realm: b.Realm.Params, Base: formalCombat.base,
			Reload: func(c port.CharacterID, _ scene.GrowthCause) { loads = append(loads, c) }}
	})
	g.killDummy(t)
	p := g.plans[0]
	g.sc.KillSettled(zone.Tick{Seq: g.n, At: g.at()}, p.DeathEvent, lootplan.SettleResult{},
		port.Errorf(pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "refused"))
	if len(loads) != 0 {
		t.Fatalf("a refused settlement reloaded: %v", loads)
	}
}

// A committed QUEST_SUBMIT whose result carries a cultivation line asks
// for the progress with that cultivation (source QUEST, the result's root
// event), so the player gets one private CultivationChanged with the delta
// (bot run 2026-12-26: quest cultivation was credited but never pushed).
// A submit without a cultivation line reloads nothing.
func TestGrowthQuestSubmitCultivationIsPushed(t *testing.T) {
	var causes []scene.GrowthCause
	q := newQuestRig(t, func(c *scene.Config) {
		c.Growth = &scene.GrowthConfig{Reload: func(_ port.CharacterID, why scene.GrowthCause) { causes = append(causes, why) }}
	})
	q.pl.Skills = entity.Loadout{Class: "qmj", Node: 1}
	submit := func(req string, grants []*pb.RewardGrant) {
		env := &pb.Envelope{RequestId: req, Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: req,
			Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT,
			Body:      &pb.AssetCommand_QuestSubmit{QuestSubmit: &pb.QuestSubmit{QuestId: "mq101", NpcEntityId: uint64(q.npcID)}}}}}
		q.tick(env)
		r, done := q.k.last()
		if r.Refused != 0 {
			t.Fatalf("submit refused by the world: %s", r.Refused)
		}
		done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: r.RequestID, Operation: r.Command.GetOperation(),
			Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: int64(q.at()), RootEventId: "root:" + req,
			Grants: grants}})
		q.tick()
	}
	submit("q1", []*pb.RewardGrant{{NameKey: port.CultivationGrantKey, Amount: 25, Bound: true},
		{NameKey: "loc.eco.currency.spirit_stone", RefId: "SPIRIT_STONE", Amount: 10}})
	if len(causes) != 1 || causes[0].Cultivation != 25 || causes[0].SourceClass != pb.SourceClass_SOURCE_CLASS_QUEST ||
		causes[0].RootEventID != "root:q1" || len(q.reloads) != 1 {
		t.Fatalf("causes %+v quest reloads %v, want one QUEST progress reload of 25 and the log reload", causes, q.reloads)
	}
	q.fr.take()
	q.sc.ProgressLoaded(q.now(), 9, port.Progress{Version: 3, Node: 1, Cultivation: 25, Required: 1000}, causes[0], nil)
	cc := cultivationChanges(q.tick())
	if len(cc) != 1 || cc[0].GetDelta() != 25 || cc[0].GetSourceClass() != pb.SourceClass_SOURCE_CLASS_QUEST ||
		cc[0].GetRootEventId() != "root:q1" || cc[0].GetState().GetCultivation() != 25 {
		t.Fatalf("cultivation changes %v", cc)
	}
	submit("q2", []*pb.RewardGrant{{NameKey: "loc.eco.currency.spirit_stone", RefId: "SPIRIT_STONE", Amount: 10}})
	if len(causes) != 1 {
		t.Fatalf("a submit without cultivation reloaded the progress: %+v", causes)
	}
}

// A quest without a submit NPC is submitted by domain/reward's Deliverer,
// through no map's asset gate. Its committed result reaches the loop via
// RewardDelivered: the player gets the CultivationChanged (QUEST, the
// automatic submit's root event, which no AssetCommandResult the client
// received carries), the asset views are reloaded (the grants changed the
// wallet and bag) and the quest log is reread. A character not here changes
// nothing.
func TestGrowthAutoDeliveredQuestCultivationIsPushed(t *testing.T) {
	var causes []scene.GrowthCause
	q := newQuestRig(t, func(c *scene.Config) {
		c.Growth = &scene.GrowthConfig{Reload: func(_ port.CharacterID, why scene.GrowthCause) { causes = append(causes, why) }}
	})
	q.pl.Skills = entity.Loadout{Class: "qmj", Node: 1}
	views := len(q.k.views)
	res := &pb.AssetCommandResult{RequestId: "quest-submit:500", Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT,
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS, RootEventId: "reward:quest:500",
		Grants: []*pb.RewardGrant{{NameKey: port.CultivationGrantKey, Amount: 30, Bound: true},
			{NameKey: "loc.eco.currency.spirit_stone", RefId: "SPIRIT_STONE", Amount: 10}}}
	q.sc.RewardDelivered(9, res)
	q.sc.RewardDelivered(77, res) // not in this map
	if len(causes) != 1 || causes[0].Cultivation != 30 || causes[0].SourceClass != pb.SourceClass_SOURCE_CLASS_QUEST ||
		causes[0].RootEventID != "reward:quest:500" || causes[0].Capped {
		t.Fatalf("causes %+v, want one QUEST progress reload of 30 under the automatic submit's root", causes)
	}
	if len(q.k.views) != views+1 {
		t.Errorf("%d asset view loads, want one", len(q.k.views)-views)
	}
	if len(q.reloads) != 1 || q.reloads[0] != 9 {
		t.Errorf("quest log reloads %v, want one of 9", q.reloads)
	}
	q.fr.take()
	q.sc.ProgressLoaded(q.now(), 9, port.Progress{Version: 3, Node: 1, Cultivation: 30, Required: 1000}, causes[0], nil)
	cc := cultivationChanges(q.tick())
	if len(cc) != 1 || cc[0].GetDelta() != 30 || cc[0].GetRootEventId() != "reward:quest:500" ||
		cc[0].GetSourceClass() != pb.SourceClass_SOURCE_CLASS_QUEST {
		t.Fatalf("cultivation changes %v", cc)
	}
}

// A cap cut the quest cultivation (the line is marked capped; cut to
// nothing it has amount 0): the progress reload carries Capped, and the
// player gets a capped CultivationChanged with the delta that reached
// them, 0 when nothing did, as the kill path does (GrowthCause.Capped).
func TestGrowthQuestSubmitCappedCultivationIsPushed(t *testing.T) {
	for _, c := range []struct {
		name   string
		amount int64
	}{{"whole", 0}, {"part", 7}} {
		t.Run(c.name, func(t *testing.T) {
			var causes []scene.GrowthCause
			q := newQuestRig(t, func(cfg *scene.Config) {
				cfg.Growth = &scene.GrowthConfig{Reload: func(_ port.CharacterID, why scene.GrowthCause) { causes = append(causes, why) }}
			})
			q.pl.Skills = entity.Loadout{Class: "qmj", Node: 4}
			env := &pb.Envelope{RequestId: "q1", Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: "q1",
				Operation: pb.AssetOperation_ASSET_OPERATION_QUEST_SUBMIT,
				Body:      &pb.AssetCommand_QuestSubmit{QuestSubmit: &pb.QuestSubmit{QuestId: "mq101", NpcEntityId: uint64(q.npcID)}}}}}
			q.tick(env)
			r, done := q.k.last()
			done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: r.RequestID, Operation: r.Command.GetOperation(),
				Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: int64(q.at()), RootEventId: "root:q1",
				Grants: []*pb.RewardGrant{{NameKey: port.CultivationGrantKey, Amount: c.amount, Bound: true, Capped: true}}}})
			q.tick()
			if len(causes) != 1 || causes[0].Cultivation != c.amount || !causes[0].Capped ||
				causes[0].SourceClass != pb.SourceClass_SOURCE_CLASS_QUEST || causes[0].RootEventID != "root:q1" {
				t.Fatalf("causes %+v, want one capped QUEST reload of %d", causes, c.amount)
			}
			q.fr.take()
			q.sc.ProgressLoaded(q.now(), 9, port.Progress{Version: 3, Node: 4, Cultivation: 3500, Required: 3500}, causes[0], nil)
			cc := cultivationChanges(q.tick())
			if len(cc) != 1 || cc[0].GetDelta() != c.amount || !cc[0].GetCapped() ||
				cc[0].GetSourceClass() != pb.SourceClass_SOURCE_CLASS_QUEST {
				t.Fatalf("cultivation changes %v", cc)
			}
		})
	}
}
