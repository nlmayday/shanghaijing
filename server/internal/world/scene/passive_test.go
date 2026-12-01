package scene_test

import (
	"fmt"
	"slices"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/api"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/resolve"
	"github.com/nlmayday/shanghaijing/server/internal/world/death"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

func (r *castRig) cur() zone.Tick { return zone.Tick{Seq: r.n, At: r.at()} }

// recorder is an effect handler that records its timings as
// "<id> <timing> <holder> ...".
type recorder struct {
	api.BaseEffect
	id    string
	calls *[]string
	hit   func(api.Context, api.EffectInstance, api.HitEvent) error
}

func (r recorder) rec(f string, a ...any) { *r.calls = append(*r.calls, r.id+" "+fmt.Sprintf(f, a...)) }

func (r recorder) OnApply(_ api.Context, e api.EffectInstance) error {
	r.rec("apply %d", e.Holder)
	return nil
}

func (r recorder) OnExpire(_ api.Context, e api.EffectInstance, why api.EndReason) error {
	r.rec("expire %d %s", e.Holder, why)
	return nil
}

func (r recorder) OnHit(ctx api.Context, e api.EffectInstance, ev api.HitEvent) error {
	r.rec("hit %d %d→%d %s%s d%d", e.Holder, ev.Attacker, ev.Target, ev.Ref.Skill, ev.Ref.Effect, ev.Depth)
	if r.hit != nil {
		return r.hit(ctx, e, ev)
	}
	return nil
}

func (r recorder) OnTakeHit(_ api.Context, e api.EffectInstance, ev api.HitEvent) error {
	r.rec("takehit %d %d→%d %s%s", e.Holder, ev.Attacker, ev.Target, ev.Ref.Skill, ev.Ref.Effect)
	return nil
}

func (r recorder) OnKill(_ api.Context, e api.EffectInstance, ev api.KillEvent) error {
	r.rec("kill %d %d→%d %s%s", e.Holder, ev.Killer, ev.Victim, ev.Ref.Skill, ev.Ref.Effect)
	return nil
}

// recorders registers a recorder under each handler key.
func recorders(t *testing.T, calls *[]string, ids ...string) *api.Registry {
	t.Helper()
	hs := map[api.HandlerID]api.EffectHandler{}
	for _, id := range ids {
		hs[api.HandlerID(id)] = recorder{id: id, calls: calls}
	}
	return registry(t, nil, hs)
}

// newHookRig is the death rig (respawn points, the m101 dummy biting at
// average attack 100) with reg's handlers.
func newHookRig(t *testing.T, reg *api.Registry) *castRig {
	t.Helper()
	_, b, _ := combatKit(t)
	res, err := resolve.New(resolve.Config{Combat: b.Combat.Params, Attr: b.Attr.Params})
	if err != nil {
		t.Fatal(err)
	}
	rules := testSession
	r := newCastRigOn(t, respawnFlat{spots: []mapdata.Spot{nearSpot}}, cast.Config{}, scene.Config{MapID: "w01", Resolver: res,
		Session: &rules, Respawn: &death.Rules{Restore: 5000}, Behaviors: reg})
	r.dummy.Template = "m101"
	for _, e := range []*entity.Entity{r.pl, r.dummy, r.peer} {
		setStat(e, attr.StatAtkMin, 100)
		setStat(e, attr.StatAtkMax, 100)
		setStat(e, attr.StatCritMult, 15000)
		e.Attrs.SetAnchors(attr.NodeAnchors{K: 100})
	}
	return r
}

// passives are the manual node instances in e's container, in order.
func passives(e *entity.Entity) []string {
	var out []string
	for _, x := range e.Combat.Effects {
		if x.Handler != "" && x.ExpiresAt == 0 && x.Source == e.ID && x.Status == "" {
			out = append(out, x.Effect)
		}
	}
	return out
}

func count(calls []string, s string) int {
	n := 0
	for _, c := range calls {
		if c == s {
			n++
		}
	}
	return n
}

// The manual's node effects up to the player's realm sit in its container
// as permanent handler instances without the status they apply to others;
// a breakthrough adds the next node, a manual switch replaces them whole
// (OnExpire REMOVED), and after death and respawn they are back.
func TestManualPassives(t *testing.T) {
	var calls []string
	reg := recorders(t, &calls, "qmj_sha_lianqi", "qmj_sha_zhuji", "qmj_qing_lianqi")
	r := newHookRig(t, reg)
	pl := r.pl.ID

	// Node 3 (练气) of 杀伐剑诀.
	if got := passives(r.pl); !slices.Equal(got, []string{"qmj_sha_lianqi"}) {
		t.Fatalf("passives at node 3 %v", got)
	}
	if r.sc.Stacks(nil, r.pl, "flaw") != 0 {
		t.Fatal("the holder carries the status its passive applies to others")
	}
	if n := count(calls, fmt.Sprintf("qmj_sha_lianqi apply %d", pl)); n != 1 {
		t.Fatalf("OnApply %d times: %q", n, calls)
	}

	// Breakthrough to node 5 (筑基): the 筑基 node joins, 练气 stays as it is.
	r.sc.SetNode(r.cur(), r.pl, 5)
	if got := passives(r.pl); !slices.Equal(got, []string{"qmj_sha_lianqi", "qmj_sha_zhuji"}) {
		t.Fatalf("passives at node 5 %v", got)
	}
	if n := count(calls, fmt.Sprintf("qmj_sha_lianqi apply %d", pl)); n != 1 {
		t.Fatalf("练气 node re-applied: %q", calls)
	}

	// Manual switch to 青元剑诀: the 杀伐 nodes end, 青元's registered ones
	// are put on (qmj_qing_zhuji has no registered handler).
	lo := r.pl.Skills
	lo.Manual = "qmj_qing"
	r.sc.SetLoadout(r.pl, lo)
	if got := passives(r.pl); !slices.Equal(got, []string{"qmj_qing_lianqi"}) {
		t.Fatalf("passives after the switch %v", got)
	}
	for _, want := range []string{
		fmt.Sprintf("qmj_sha_lianqi expire %d %s", pl, api.EndRemoved),
		fmt.Sprintf("qmj_sha_zhuji expire %d %s", pl, api.EndRemoved),
		fmt.Sprintf("qmj_qing_lianqi apply %d", pl),
	} {
		if count(calls, want) != 1 {
			t.Fatalf("missing %q in %q", want, calls)
		}
	}

	// Death empties the container; respawn puts the nodes back.
	r.killPlayer(t)
	if got := passives(r.pl); len(got) != 0 {
		t.Fatalf("passives on a dead player %v", got)
	}
	r.tick(&pb.Envelope{RequestId: "rs", Payload: &pb.Envelope_RespawnRequest{RespawnRequest: &pb.RespawnRequest{}}})
	if !r.pl.Alive {
		t.Fatal("no respawn")
	}
	if got := passives(r.pl); !slices.Equal(got, []string{"qmj_qing_lianqi"}) {
		t.Fatalf("passives after respawn %v", got)
	}
	if n := count(calls, fmt.Sprintf("qmj_qing_lianqi apply %d", pl)); n != 2 {
		t.Fatalf("OnApply after respawn %d times: %q", n, calls)
	}
}
