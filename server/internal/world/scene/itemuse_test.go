package scene_test

import (
	"sync"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/combat"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/itemuse"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// useKernel records the asset requests with their done funcs; the test
// answers them.
type useKernel struct {
	mu    sync.Mutex
	subs  []port.AssetRequest
	dones []func(port.AssetReply)
	views []func(port.AssetReply)
	kinds [][]pb.AssetViewKind // the kinds of each view load, in order
}

func (k *useKernel) SubmitAsset(req port.AssetRequest, done func(port.AssetReply)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.subs, k.dones = append(k.subs, req), append(k.dones, done)
	return nil
}

func (k *useKernel) LoadAssetView(req port.AssetRequest, done func(port.AssetReply)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.views = append(k.views, done)
	k.kinds = append(k.kinds, req.View.GetKinds())
	return nil
}

func (k *useKernel) last() (port.AssetRequest, func(port.AssetReply)) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.subs[len(k.subs)-1], k.dones[len(k.dones)-1]
}

type useRig struct {
	*castRig
	k    *useKernel
	gate *assets.Gate
}

// newUseRig: player 9 (max HP 10 000, max MP 90, 炼气) holds a 归血散一阶
// stack "hp1", a 回灵散一阶 stack "mp1" and a 归血散三阶 stack "hp3"; the
// gate has relayed its bag view. The recovery cap is lifted (fixture) so
// the budget never cuts the potion.
func newUseRig(t *testing.T) *useRig {
	t.Helper()
	combatKit(t) // loads formalCombat
	rules, err := itemuse.Bind(formalCombat.snap)
	if err != nil {
		t.Fatal(err)
	}
	k := &useKernel{}
	g, err := assets.New(assets.Config{Kernel: k, Downlink: &assetDownlink{}})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := healRigWith(t, func(p *combat.Params) {
		sceneRow(p, combat.ScenePVE, func(s *combat.SceneModifier) { s.RecoveryCap = 10_000 })
		sceneRow(p, combat.ScenePVP, func(s *combat.SceneModifier) { s.RecoveryCap = 10_000 })
	}, func(c *scene.Config) { c.Assets, c.Items = g, rules })
	setStat(r.pl, attr.StatHPMax, 10_000)
	r.pl.Combat.HP = 1000
	r.pl.Attrs.SetAnchors(attr.NodeAnchors{K: 100, Realm: "lianqi"})
	g.Track(9, "c9")
	g.Refresh(9, nil)
	k.views[0](port.AssetReply{View: &pb.AssetViewSync{Full: true,
		KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS},
		Stacks: []*pb.StackView{{StackId: "hp1", TemplateId: "item_hp_potion_t1", Amount: 9},
			{StackId: "mp1", TemplateId: "item_mp_potion_t1", Amount: 9}, {StackId: "hp3", TemplateId: "item_hp_potion_t3", Amount: 9}}}})
	r.tick()
	return &useRig{castRig: r, k: k, gate: g}
}

// use sends ITEM_USE of item under request req, received now.
func (r *useRig) use(req, item string) {
	r.n++
	tk := zone.Tick{Seq: r.n, At: r.at()}
	env := &pb.Envelope{RequestId: req, Payload: &pb.Envelope_AssetCommand{AssetCommand: &pb.AssetCommand{RequestId: req,
		Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE, TargetIds: []string{item},
		Body: &pb.AssetCommand_ItemUse{ItemUse: &pb.ItemUse{ItemId: item}}}}}
	r.sc.Command(tk, &port.Command{Character: 9, Conn: "c9", ReceivedUnixMs: int64(tk.At), Envelope: env})
	for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
		r.sc.Phase(tk, p)
	}
}

// commit answers the last request SUCCESS, committed at commitMs.
func (r *useRig) commit(commitMs int64) {
	req, done := r.k.last()
	done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: req.RequestID, Operation: req.Command.GetOperation(),
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: commitMs}})
	r.tick()
}

func (r *useRig) refusedLast(t *testing.T, req string, want pb.ErrorCode) {
	t.Helper()
	got, _ := r.k.last()
	if got.RequestID != req || got.Refused != want {
		t.Fatalf("%s: kernel got %s refused %v, want %v", req, got.RequestID, got.Refused, want)
	}
}

// P2-A16: a potion use is an asset command: the loop checks it, the kernel
// consumes, and only the committed use starts the effect (归血散 3% of max
// HP a second for five seconds) and the shared 30-second potion cooldown.
func TestPotionUseAppliesAfterCommit(t *testing.T) {
	r := newUseRig(t)
	r.use("u1", "hp1")
	r.refusedLast(t, "u1", 0)
	r.ticks(40)
	if r.pl.Combat.HP != 1000 || len(r.pl.Combat.Effects) != 0 {
		t.Fatalf("effect before the commit: HP %d effects %v", r.pl.Combat.HP, r.pl.Combat.Effects)
	}
	r.commit(int64(r.at()))
	r.ticks(110)
	if r.pl.Combat.HP != 1000+5*300 {
		t.Fatalf("HP %d, want 2500", r.pl.Combat.HP)
	}
}

// The two potions share one cooldown: while it runs a use is refused
// before anything is consumed (the kernel stores the refusal), and a use
// still in flight holds the next one back.
func TestPotionsShareCooldownAndRefuseWithoutConsuming(t *testing.T) {
	r := newUseRig(t)
	r.use("u1", "hp1")
	r.use("u2", "mp1")
	r.refusedLast(t, "u2", pb.ErrorCode_ERROR_CODE_ASSET_PENDING)
	r.k.mu.Lock()
	first := r.k.dones[0]
	r.k.mu.Unlock()
	first(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: "u1", Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE,
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: int64(r.at())}})
	r.tick()
	r.use("u3", "mp1")
	r.refusedLast(t, "u3", pb.ErrorCode_ERROR_CODE_BAG_ITEM_ON_COOLDOWN)
	r.use("u4", "hp1")
	r.refusedLast(t, "u4", pb.ErrorCode_ERROR_CODE_BAG_ITEM_ON_COOLDOWN)
	r.ticks(600) // thirty seconds
	r.use("u5", "mp1")
	r.refusedLast(t, "u5", 0)
}

// An item the gateway has seen in no view is refused before the kernel
// consumes it: the loop could not apply its effect afterwards.
func TestUnknownItemUseRefused(t *testing.T) {
	r := newUseRig(t)
	r.use("u1", "never-seen")
	r.refusedLast(t, "u1", pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE)
}

// The same request_id resent after the cooldown is answered with the
// stored result and does not apply the potion a second time.
func TestPotionResendAppliesOnce(t *testing.T) {
	r := newUseRig(t)
	r.use("u1", "hp1")
	r.commit(int64(r.at()))
	r.ticks(620)
	hp := r.pl.Combat.HP
	r.use("u1", "hp1")
	r.refusedLast(t, "u1", 0)
	r.commit(int64(r.at()) - 31_000) // the stored result's commit time
	r.ticks(110)
	if r.pl.Combat.HP != hp || len(r.pl.Combat.Effects) != 0 {
		t.Fatalf("resend applied again: HP %d → %d, effects %v", hp, r.pl.Combat.HP, r.pl.Combat.Effects)
	}
}

// A lower-tier potion on a higher-realm character heals by r_item ÷ r_char
// (NS-02 second half): 归血散一阶 on a 金丹 character (radicand 4) heals
// half; 归血散三阶 on the same character heals in full.
func TestLowTierPotionScaledByRealm(t *testing.T) {
	r := newUseRig(t)
	r.pl.Attrs.SetAnchors(attr.NodeAnchors{K: 100, Realm: "jindan"})
	r.use("u1", "hp1")
	r.commit(int64(r.at()))
	r.ticks(110)
	if r.pl.Combat.HP != 1000+750 {
		t.Fatalf("t1 on jindan: HP %d, want 1750", r.pl.Combat.HP)
	}
	r.ticks(500)
	r.pl.Combat.HP = 1000
	r.use("u2", "hp3")
	r.commit(int64(r.at()))
	r.ticks(110)
	if r.pl.Combat.HP != 2500 {
		t.Fatalf("t3 on jindan: HP %d, want 2500", r.pl.Combat.HP)
	}
}
