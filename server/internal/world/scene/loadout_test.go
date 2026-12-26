package scene_test

import (
	"slices"
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/realm"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/move"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
)

// P2-A09 on the map loop: the world precondition of SKILL_LOADOUT_SET and
// MANUAL_SWITCH (out of combat, inside a safe zone: switch_rule.precondition),
// the reload after a commit, and applying a committed loadout without
// touching a cooldown.

// In w01 the camp safe_qh is centred at (28, 28) m with radius 18 m.
var (
	inCamp  = geom.Pt{X: 26_000, Y: 28_000}
	outside = geom.Pt{X: 60_000, Y: 28_000}
)

type loadoutRig struct {
	*castRig
	k       *useKernel
	reloads []port.CharacterID
}

func newLoadoutRig(t *testing.T) *loadoutRig {
	t.Helper()
	m, _, _, _ := w01Spawn(t)
	_, b, _ := combatKit(t)
	k := &useKernel{}
	g, err := assets.New(assets.Config{Kernel: k, Downlink: &assetDownlink{}})
	if err != nil {
		t.Fatal(err)
	}
	r := &loadoutRig{k: k}
	lc := &scene.LoadoutConfig{SafeZone: true, OutOfCombat: true, Realm: b.Realm.Params, Currency: "spirit_stone",
		Reload: func(c port.CharacterID) { r.reloads = append(r.reloads, c) }}
	r.castRig = newCastRigOn(t, m, cast.Config{}, scene.Config{MapID: "w01", Assets: g, Loadout: lc,
		Session: &session.Rules{PVE: 5000, PVP: 10_000}})
	r.pl.Move = move.NewMover(inCamp, 0, 0)
	g.Track(9, "c9")
	r.tick()
	r.fr.take()
	return r
}

func loadoutEnv(req string, op pb.AssetOperation) *pb.Envelope {
	ac := &pb.AssetCommand{RequestId: req, Operation: op}
	if op == pb.AssetOperation_ASSET_OPERATION_MANUAL_SWITCH {
		ac.Body = &pb.AssetCommand_ManualSwitch{ManualSwitch: &pb.ManualSwitch{ManualId: "qmj_qing"}}
	} else {
		ac.Body = &pb.AssetCommand_SkillLoadoutSet{SkillLoadoutSet: &pb.SkillLoadoutSet{EquippedSkillIds: []string{"qmj_a1"}}}
	}
	return &pb.Envelope{RequestId: req, Payload: &pb.Envelope_AssetCommand{AssetCommand: ac}}
}

var loadoutOps = []pb.AssetOperation{pb.AssetOperation_ASSET_OPERATION_SKILL_LOADOUT_SET,
	pb.AssetOperation_ASSET_OPERATION_MANUAL_SWITCH}

// 04 §2.2: no change of skills or manual in combat (WORLD_IN_COMBAT) or
// outside a safe zone (WORLD_NOT_IN_SAFE_ZONE); idle in the camp goes to
// the kernel.
func TestLoadoutPrecheckCombatAndSafeZone(t *testing.T) {
	r := newLoadoutRig(t)
	cases := []struct {
		name  string
		set   func()
		reset func()
		want  pb.ErrorCode
	}{
		{"combat", func() {
			r.pl.Combat.State = entity.CombatState{Active: true, Since: r.at(), Last: r.at(), Until: r.at() + 5000}
		},
			func() { r.pl.Combat.State = entity.CombatState{} }, pb.ErrorCode_ERROR_CODE_WORLD_IN_COMBAT},
		{"outside", func() { r.pl.Move = move.NewMover(outside, 0, 0) },
			func() { r.pl.Move = move.NewMover(inCamp, 0, 0) }, pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_SAFE_ZONE},
		{"idle in camp", func() {}, func() {}, pb.ErrorCode_ERROR_CODE_UNSPECIFIED},
	}
	for _, op := range loadoutOps {
		for _, c := range cases {
			req := op.String() + "-" + c.name
			c.set()
			r.tick(loadoutEnv(req, op))
			got, done := r.k.last()
			c.reset()
			if got.RequestID != req || got.Refused != c.want {
				t.Fatalf("%s: kernel got %s refused %v, want %v", req, got.RequestID, got.Refused, c.want)
			}
			done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: req, Operation: op,
				Result: pb.AssetResult_ASSET_RESULT_REJECTED, ErrorCode: c.want}})
			r.tick()
		}
	}
}

// A committed change asks for the loadout to be read again.
func TestLoadoutCommittedReloads(t *testing.T) {
	r := newLoadoutRig(t)
	for i, op := range loadoutOps {
		req := op.String()
		r.tick(loadoutEnv(req, op))
		_, done := r.k.last()
		done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: req, Operation: op,
			Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: int64(r.at())}})
		r.tick()
		if len(r.reloads) != i+1 || r.reloads[i] != 9 {
			t.Fatalf("%s: reloads %v", req, r.reloads)
		}
	}
}

func skillChanges(list []*pb.Envelope) []*pb.SelfSkillsChanged {
	var out []*pb.SelfSkillsChanged
	for _, u := range updates(list) {
		for _, ev := range u.GetEvents() {
			if v := ev.GetSelfSkillsChanged(); v != nil {
				out = append(out, v)
			}
		}
	}
	return out
}

// 04 §2.2 换装、切功法和换技能不能刷新冷却: a committed manual and bar take
// effect at once (SelfSkillsChanged with the switch state), every running
// cooldown keeps its absolute end; an older or the same version changes
// nothing.
func TestLoadoutLoadedKeepsCooldowns(t *testing.T) {
	r := newLoadoutRig(t)
	r.pl.Combat.SetCooldown(entity.Cooldown{Skill: "qmj_s1", ReadyAt: r.at() + 9000, Total: 16000})
	r.pl.Combat.SetCooldown(entity.Cooldown{Skill: "qmj_a1", ReadyAt: r.at() + 3000, Total: 5000})
	before := slices.Clone(r.pl.Combat.Cooldowns)
	until := time.UnixMilli(int64(r.at()) + 1_800_000)
	saved := port.SavedLoadout{Version: 2, Found: true, Manual: "qmj_qing", Bar: []build.SkillID{"qmj_s1", "", "qmj_a1"},
		Switch: realm.SwitchState{TrialUsed: true, FreeUsedRealm: "lianqi", CooldownUntil: until}}
	r.sc.LoadoutLoaded(r.next(), 9, saved, nil)
	r.tick()
	if r.pl.Skills.Manual != "qmj_qing" || !slices.Equal(r.pl.Skills.Bar, saved.Bar) {
		t.Fatalf("loadout %+v", r.pl.Skills)
	}
	if !slices.Equal(r.pl.Combat.Cooldowns, before) {
		t.Fatalf("cooldowns %v, want %v", r.pl.Combat.Cooldowns, before)
	}
	ch := skillChanges(r.fr.take())
	if len(ch) != 1 || ch[0].GetManualId() != "qmj_qing" || !slices.Equal(ch[0].GetEquippedSkillIds(), []string{"qmj_s1", "", "qmj_a1"}) {
		t.Fatalf("SelfSkillsChanged %v", ch)
	}
	ms := ch[0].GetManualSwitch()
	if ms.GetReadyAtUnixMs() != until.UnixMilli() || ms.GetNextFree() || ms.GetNextCost() != 150 ||
		ms.GetCurrencyId() != "spirit_stone" || ms.GetUnlockNode() != 3 {
		t.Fatalf("manual switch state %v", ms)
	}
	r.sc.LoadoutLoaded(r.next(), 9, port.SavedLoadout{Version: 2, Found: true, Manual: "qmj_sha"}, nil)
	r.tick()
	if r.pl.Skills.Manual != "qmj_qing" || len(skillChanges(r.fr.take())) != 0 {
		t.Fatal("the same version applied again")
	}
}

// Wearing or taking off gear keeps every cooldown too (rule I3).
func TestGearLoadedKeepsCooldowns(t *testing.T) {
	_, b, _ := combatKit(t)
	r := newCastRig(t, cast.Config{}, scene.Config{MapID: "w01", Gear: &scene.GearConfig{Items: b.Item.Params}})
	r.pl.Combat.SetCooldown(entity.Cooldown{Skill: "qmj_s1", ReadyAt: r.at() + 9000, Total: 16000})
	before := slices.Clone(r.pl.Combat.Cooldowns)
	r.sc.GearLoaded(r.next(), 9, port.Gear{Version: 5}, nil)
	r.tick()
	if !slices.Equal(r.pl.Combat.Cooldowns, before) {
		t.Fatalf("cooldowns %v, want %v", r.pl.Combat.Cooldowns, before)
	}
}

// Only the current manual's node passives apply: a committed switch read
// back through LoadoutLoaded swaps them whole.
func TestOnlyCurrentManualPassives(t *testing.T) {
	var calls []string
	r := newHookRig(t, recorders(t, &calls, "qmj_sha_lianqi", "qmj_qing_lianqi"))
	if got := passives(r.pl); !slices.Equal(got, []string{"qmj_sha_lianqi"}) {
		t.Fatalf("passives under qmj_sha: %v", got)
	}
	r.sc.LoadoutLoaded(r.next(), 9, port.SavedLoadout{Version: 1, Found: true, Manual: "qmj_qing"}, nil)
	r.tick()
	if got := passives(r.pl); !slices.Equal(got, []string{"qmj_qing_lianqi"}) {
		t.Fatalf("passives after switching to qmj_qing: %v", got)
	}
}
