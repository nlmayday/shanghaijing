package scene_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-B07 world side: the equipment snapshot (architecture §4 rule I2),
// the combat-state refusal (DEC-2026-054) and the item comparison.

type gearRig struct {
	t        *testing.T
	sc       *scene.Scene
	fr       *frames
	k        *useKernel
	gate     *assets.Gate
	pl       *entity.Entity
	n        uint64
	reloads  []port.CharacterID
	compares []scene.CompareRequest
}

func gearPieceOf(slot, id, template string, level int) port.GearPiece {
	return port.GearPiece{EquipSlot: slot, InstanceID: id, Input: build.EquipmentInstance{TemplateID: build.TemplateID(template),
		ItemLevel: level, Grade: "ling", Aptitude: 10000}}
}

func newGearRig(t *testing.T, inCombatOK bool) *gearRig {
	t.Helper()
	_, b, _ := combatKit(t)
	r := &gearRig{t: t, fr: &frames{}, k: &useKernel{}}
	g, err := assets.New(assets.Config{Kernel: r.k, Downlink: r.fr})
	if err != nil {
		t.Fatal(err)
	}
	r.gate = g
	gc := &scene.GearConfig{Items: b.Item.Params, EquipInCombat: inCombatOK,
		Reload:  func(c port.CharacterID) { r.reloads = append(r.reloads, c) },
		Compare: func(q scene.CompareRequest) { r.compares = append(r.compares, q) }}
	r.sc = newScene(t, flat{}, scene.Config{MapID: "w01", Downlink: r.fr, Assets: g, Attr: &b.Attr.Params,
		Session: &session.Rules{PVE: 5000, PVP: 10_000}, Gear: gc})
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
	g.Track(9, "c9")
	r.tick()
	r.fr.take()
	return r
}

func (r *gearRig) at() num.Millis { return num.Millis(50 * r.n) }

func (r *gearRig) tick(envs ...*pb.Envelope) []*pb.Envelope {
	r.n++
	tk := zone.Tick{Seq: r.n, At: r.at()}
	for _, env := range envs {
		r.sc.Command(tk, &port.Command{Character: 9, Conn: "c9", ReceivedUnixMs: int64(tk.At), Envelope: env})
	}
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
	return r.fr.take()
}

// now is the next tick: work the world hands the loop (zone Exec) runs at
// the start of a tick, before its phases; tick() then runs that tick.
func (r *gearRig) now() zone.Tick { return zone.Tick{Seq: r.n + 1, At: num.Millis(50 * (r.n + 1))} }

func equipEnv(req string, op pb.AssetOperation) *pb.Envelope {
	ac := &pb.AssetCommand{RequestId: req, Operation: op, TargetIds: []string{"77-" + req}}
	if op == pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP {
		ac.Body = &pb.AssetCommand_ItemEquip{ItemEquip: &pb.ItemEquip{InstanceId: "77"}}
	} else {
		ac.Body = &pb.AssetCommand_ItemUnequip{ItemUnequip: &pb.ItemUnequip{EquipSlot: "weapon"}}
	}
	return &pb.Envelope{RequestId: req, Payload: &pb.Envelope_AssetCommand{AssetCommand: ac}}
}

func attrSyncs(envs []*pb.Envelope) []*pb.AttributesSync {
	var out []*pb.AttributesSync
	for _, env := range envs {
		for _, ev := range env.GetWorldTickUpdate().GetEvents() {
			if s := ev.GetAttributesSync(); s != nil {
				out = append(out, s)
			}
		}
	}
	return out
}

func (r *gearRig) stat(id attr.StatID) int64 {
	v, _ := r.pl.Stats.Get(id)
	return v
}

// In combat, equip and unequip are refused before the kernel runs anything
// (WORLD_IN_COMBAT, no pending mark); out of combat they go through; a
// scene whose rules allow changing gear in combat (the test range) lets
// them through in combat too.
func TestGearChangeRefusedInCombat(t *testing.T) {
	r := newGearRig(t, false)
	for _, op := range []pb.AssetOperation{pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP, pb.AssetOperation_ASSET_OPERATION_ITEM_UNEQUIP} {
		r.pl.Combat.State = entity.CombatState{Active: true, Since: r.at(), Last: r.at()}
		req := "c-" + op.String()
		r.tick(equipEnv(req, op))
		if got, _ := r.k.last(); got.RequestID != req || got.Refused != pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT {
			t.Fatalf("%s in combat: kernel got %s refused %v", op, got.RequestID, got.Refused)
		}
		r.pl.Combat.State = entity.CombatState{}
		req = "o-" + op.String()
		r.tick(equipEnv(req, op))
		if got, _ := r.k.last(); got.RequestID != req || got.Refused != 0 {
			t.Fatalf("%s out of combat: kernel got %s refused %v", op, got.RequestID, got.Refused)
		}
	}
	rng := newGearRig(t, true)
	rng.pl.Combat.State = entity.CombatState{Active: true, Since: rng.at(), Last: rng.at()}
	rng.tick(equipEnv("r1", pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP))
	if got, _ := rng.k.last(); got.Refused != 0 {
		t.Fatalf("range scene refused in combat: %v", got.Refused)
	}
}

// A committed equip asks for the gear; the gear arriving recomputes the
// panel at once and pushes one AttributesSync. The same version again, or
// an older one, adds nothing and pushes nothing; a newer one with the
// piece removed gives the bare panel back.
func TestGearSnapshotVersions(t *testing.T) {
	r := newGearRig(t, false)
	bare := r.pl.Stats.Values
	r.tick(equipEnv("e1", pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP))
	req, done := r.k.last()
	done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: req.RequestID, Operation: req.Command.GetOperation(),
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: int64(r.at())}})
	r.tick()
	if len(r.reloads) != 1 || r.reloads[0] != 9 {
		t.Fatalf("reloads %v", r.reloads)
	}
	v1 := port.Gear{Version: 3, Pieces: []port.GearPiece{gearPieceOf("weapon", "77", "eq_lq_wpn_qm", 1)}}
	r.sc.GearLoaded(r.now(), 9, v1, nil)
	worn := r.pl.Stats.Values
	if worn == bare {
		t.Fatal("gear did not change the panel at once")
	}
	syncs := attrSyncs(r.tick())
	if len(syncs) != 1 || syncs[0].GetPanelVersion() != r.pl.Stats.PanelVersion {
		t.Fatalf("syncs %v", syncs)
	}
	ver := r.pl.Stats.PanelVersion
	for _, g := range []port.Gear{v1, {Version: 2}} {
		r.sc.GearLoaded(r.now(), 9, g, nil)
		if syncs := attrSyncs(r.tick()); len(syncs) != 0 || r.pl.Stats.PanelVersion != ver || r.pl.Stats.Values != worn {
			t.Fatalf("version %d applied again: syncs %v, panel %d", g.Version, syncs, r.pl.Stats.PanelVersion)
		}
	}
	r.sc.GearLoaded(r.now(), 9, port.Gear{Version: 4}, nil)
	if r.pl.Stats.Values != bare {
		t.Fatal("removing the piece did not give the bare panel back")
	}
	if syncs := attrSyncs(r.tick()); len(syncs) != 1 {
		t.Fatalf("unequip pushed %d syncs", len(syncs))
	}
}

// Entering the world with gear: the pieces are in the panel before the
// saved HP is restored, so a saved HP above the bare maximum is kept.
func TestGearJoinBeforeRestore(t *testing.T) {
	_, b, _ := combatKit(t)
	r := newGearRig(t, false)
	an, _ := realm.Anchors(b.Realm.Params, 1)
	robe := port.Gear{Version: 5, Pieces: []port.GearPiece{gearPieceOf("robe", "88", "eq_lq_robe", 1)}}
	bareMax := r.stat(attr.StatHPMax)
	j, err := r.sc.Join(r.now(), scene.Arrival{Character: 10, Conn: "c10", Anchors: an,
		Realm:   attrs.Realm{Params: b.Realm.Params, Node: 1, Class: "qmj", Base: formalCombat.base},
		Loadout: entity.Loadout{Class: "qmj", Node: 1, Gear: robe, GearLoaded: true},
		Spawn:   mapdata.Spot{Center: geom.Pt{X: start, Y: start}},
		Saved:   &port.CharacterState{HP: bareMax + 100, MP: 1, PosXMM: start, PosYMM: start}})
	if err != nil {
		t.Fatal(err)
	}
	if j.Entity.Combat.HP != bareMax+100 {
		t.Fatalf("HP %d, want %d (bare max %d)", j.Entity.Combat.HP, bareMax+100, bareMax)
	}
	// The same version arriving later adds nothing.
	ver := j.Entity.Stats.PanelVersion
	r.sc.GearLoaded(r.now(), 10, robe, nil)
	if j.Entity.Stats.PanelVersion != ver {
		t.Fatal("the join's gear version applied twice")
	}
}

// ItemCompareRequest is handed out; the answer gives, per equip slot, the
// change of every stat that the swap then really makes (CORE-004), with the
// panel version; a piece the wearer may not wear is not equippable.
func TestGearCompare(t *testing.T) {
	r := newGearRig(t, false)
	r.sc.GearLoaded(r.now(), 9, port.Gear{Version: 1, Pieces: []port.GearPiece{gearPieceOf("weapon", "77", "eq_lq_wpn_qm", 1)}}, nil)
	r.tick()
	r.tick(&pb.Envelope{RequestId: "cmp", Payload: &pb.Envelope_ItemCompareRequest{ItemCompareRequest: &pb.ItemCompareRequest{ItemId: "99"}}})
	if len(r.compares) != 1 || r.compares[0].ItemID != "99" || r.compares[0].RequestID != "cmp" || r.compares[0].Character != 9 {
		t.Fatalf("compares %+v", r.compares)
	}
	before := r.pl.Stats.Values
	cand := gearPieceOf("", "99", "eq_lq_wpn_qm", 5)
	cand.Input.Grade = "bao"
	r.sc.Compared(r.now(), r.compares[0], cand, 0)
	rep := answers(r.tick(), "cmp")
	if len(rep) != 1 || rep[0].GetItemCompareReply() == nil {
		t.Fatalf("replies %v", rep)
	}
	c := rep[0].GetItemCompareReply()
	if !c.GetEquippable() || len(c.GetEntries()) != 1 || c.GetPanelVersion() != r.pl.Stats.PanelVersion {
		t.Fatalf("reply %v", c)
	}
	en := c.GetEntries()[0]
	if en.GetEquipSlot() != "weapon" || en.GetEquippedInstanceId() != "77" || en.GetVerdict() != pb.CompareVerdict_COMPARE_VERDICT_BETTER {
		t.Fatalf("entry %v", en)
	}
	cand.EquipSlot = "weapon"
	r.sc.GearLoaded(r.now(), 9, port.Gear{Version: 2, Pieces: []port.GearPiece{cand}}, nil)
	after := r.pl.Stats.Values
	got := map[string]int64{}
	for _, d := range en.GetDeltas() {
		got[d.GetStatId()] = d.GetValue()
	}
	for i, id := range attr.AllStats() {
		if want := after[i] - before[i]; got[string(id)] != want {
			t.Errorf("%s: compare %d, real change %d", id, got[string(id)], want)
		}
	}

	r.tick(&pb.Envelope{RequestId: "cmp2", Payload: &pb.Envelope_ItemCompareRequest{ItemCompareRequest: &pb.ItemCompareRequest{ItemId: "98"}}})
	r.sc.Compared(r.now(), r.compares[1], gearPieceOf("", "98", "eq_lq_wpn_zy", 1), 0)
	c = answers(r.tick(), "cmp2")[0].GetItemCompareReply()
	if c.GetEquippable() || len(c.GetEntries()) != 0 || c.GetBlockErrorCode() != pb.ErrorCode_ERROR_CODE_EQUIP_REQUIREMENT_UNMET {
		t.Fatalf("other class reply %v", c)
	}
	r.tick(&pb.Envelope{RequestId: "cmp3", Payload: &pb.Envelope_ItemCompareRequest{ItemCompareRequest: &pb.ItemCompareRequest{ItemId: "97"}}})
	r.sc.Compared(r.now(), r.compares[2], port.GearPiece{}, pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	wantError(t, r.tick(), "cmp3", pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
}
