package scene_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/session"
	"github.com/nlmayday/shanghaijing/server/internal/world/loot"
	"github.com/nlmayday/shanghaijing/server/internal/world/observe"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// P2-A21 hold-to-observe (03_content/08 §2 SQ105 对残像或野外 M106 使用观察
// 交互并坚持 15 秒; 03_content/11 §2 SQ105 M01 坚持观察，别攻击; 02_requirements/14
// §5 交互行). Fixture values, not formal data: hold 15 s within 8 m.

const (
	obsMechanic = "mech_watch_echo"
	obsHold     = num.Millis(15_000)
)

// fixtureObservations observes template tpl (the rigs' dummy).
func fixtureObservations(t testing.TB, tpl string) *observe.Set {
	t.Helper()
	s, err := observe.SetFrom([]map[string]any{{"id": "obs_echo", "observation_id": "obs_echo",
		"mechanic_event_id": obsMechanic, "monster_ids": []any{tpl}, "duration_ms": int64(obsHold), "range_m": int64(8)}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// obsRig is a cast rig whose dummy (template M101) is an observation
// target; the player waits for the observation's mechanic event.
type obsRig struct {
	*castRig
	facts   []scene.QuestFact
	version int64
}

func newObsRig(t testing.TB) *obsRig {
	t.Helper()
	o := &obsRig{}
	cfg := scene.Config{MapID: "w01", Session: &session.Rules{PVE: 5000, PVP: 10_000},
		Observations: fixtureObservations(t, "M101"),
		Quests:       &scene.QuestConfig{Record: func(f scene.QuestFact) { o.facts = append(o.facts, f) }}}
	o.castRig = newCastRigOn(t, flat{}, cast.Config{}, cfg)
	setStat(o.pl, attr.StatMoveSpeed, 5000)
	o.watch(obsMechanic)
	return o
}

func (o *obsRig) watch(mechanic string) {
	o.version++
	o.sc.QuestsLoaded(zone.Tick{Seq: o.n, At: o.at()}, 9, port.QuestLog{Version: o.version,
		Watches: []port.QuestWatch{{Kind: port.QuestMechanic, Ref: mechanic}}}, nil)
}

func observeReq(id string, target uint64) *pb.Envelope {
	return &pb.Envelope{RequestId: id, Payload: &pb.Envelope_InteractRequest{InteractRequest: &pb.InteractRequest{
		TargetEntityId: target}}}
}

// obsReceipts are the player's InteractReceipts by request ID.
func obsReceipts(list []*pb.Envelope) map[string]*pb.InteractReceipt {
	out := map[string]*pb.InteractReceipt{}
	for _, env := range list {
		if r := env.GetInteractReceipt(); r != nil {
			out[env.GetRequestId()] = r
		}
	}
	return out
}

// start observes the dummy and returns the channel started.
func (o *obsRig) start(t *testing.T) *pb.ChannelStarted {
	t.Helper()
	o.fr.take()
	o.tick(observeReq("ob1", uint64(o.dummy.ID)))
	list := o.fr.takeFor("c9")
	rc, s := obsReceipts(list)["ob1"], seeChannels(list)
	if rc == nil || !rc.Accepted || rc.TargetEntityId != uint64(o.dummy.ID) || len(s.started) != 1 ||
		rc.ChannelId != s.started[0].ChannelId {
		t.Fatalf("receipt %v started %v", rc, s.started)
	}
	return s.started[0]
}

// The hold: its length comes from the configuration; the server times it
// (absolute times in ChannelStarted, kind OBSERVE, with the target); a hit
// taken meanwhile does not break it (not one of the breaks); when it
// completes the player gets ChannelCompleted and exactly one MECHANIC fact
// of the observation's mechanic event goes out. The target is a personal
// unit of the player here (SQ105's echo); it is untouched.
func TestObserveHoldHandsOutOneMechanicFact(t *testing.T) {
	o := newObsRig(t)
	o.dummy.OnlyFor = o.pl.ID
	st := o.start(t)
	if st.Kind != pb.ChannelKind_CHANNEL_KIND_OBSERVE || st.EntityId != uint64(o.pl.ID) ||
		st.TargetEntityId != uint64(o.dummy.ID) || st.StartedAtUnixMs != int64(o.at()) ||
		st.EndsAtUnixMs-st.StartedAtUnixMs != int64(obsHold) || st.RequestId != "ob1" {
		t.Fatalf("ChannelStarted %v", st)
	}
	recallHit(o.castRig, 10) // damage is not a break of the hold
	for o.at() < num.Millis(st.EndsAtUnixMs)-50 {
		o.tick()
	}
	if s := seeChannels(o.fr.takeFor("c9")); len(s.interrupted)+len(s.completed) != 0 || len(o.facts) != 0 {
		t.Fatalf("ended early: %v %v facts %v", s.interrupted, s.completed, o.facts)
	}
	o.tick()
	s := seeChannels(o.fr.takeFor("c9"))
	if len(s.completed) != 1 || s.completed[0].ChannelId != st.ChannelId ||
		s.completed[0].Kind != pb.ChannelKind_CHANNEL_KIND_OBSERVE {
		t.Fatalf("completed %v", s.completed)
	}
	if len(o.facts) != 1 || o.facts[0].Kind != port.QuestMechanic || o.facts[0].Ref != obsMechanic ||
		o.facts[0].Character != 9 || o.facts[0].Map != "w01" {
		t.Fatalf("facts %+v", o.facts)
	}
	if o.pl.Channel.Active() || !o.dummy.Alive || o.dummy.Combat.HP != 1_000_000 {
		t.Fatalf("after the hold: channel %+v target alive %v HP %d", o.pl.Channel, o.dummy.Alive, o.dummy.Combat.HP)
	}
	for range 40 {
		o.tick()
	}
	if len(o.facts) != 1 {
		t.Fatalf("facts after the hold %+v", o.facts)
	}
}

// Moving out of the range, casting a skill or attacking, hard control and
// death break the hold, as does the target leaving (dead or gone). A
// broken hold keeps no progress: no fact, ever, and a new hold starts
// from zero. Walking inside the range does not break it.
func TestObserveBreaks(t *testing.T) {
	cases := []struct {
		name string
		do   func(t *testing.T, o *obsRig)
		want pb.ChannelInterruptReason
	}{
		{"walk out of range", func(t *testing.T, o *obsRig) {
			o.tick(&pb.Envelope{Payload: &pb.Envelope_MoveIntent{MoveIntent: dir(1, 180_000)}})
			if s := seeChannels(o.fr.takeFor("c9")); len(s.interrupted) != 0 {
				t.Fatalf("a step inside the range broke the hold: %v", s.interrupted)
			}
			for range 60 {
				if !o.pl.Channel.Active() {
					return
				}
				o.tick()
			}
		}, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_OUT_OF_RANGE},
		{"placed far", func(_ *testing.T, o *obsRig) {
			o.pl.Move.Place(geom.Pt{X: o.dummy.Move.Pos().X + 8_001, Y: o.dummy.Move.Pos().Y})
			o.tick()
		}, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_OUT_OF_RANGE},
		{"cast", func(_ *testing.T, o *obsRig) { o.tick(o.submit("qmj_s1", o.dummy.ID)) },
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CAST},
		{"attack", func(_ *testing.T, o *obsRig) { o.tick(o.submit("qmj_a0", o.dummy.ID)) },
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CAST},
		{"stun", func(t *testing.T, o *obsRig) { recallStatus(t, o.castRig, "stun") },
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_CONTROL},
		{"death", func(_ *testing.T, o *obsRig) { recallHit(o.castRig, 2_000_000) },
			pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_DEATH},
		{"target dies", func(_ *testing.T, o *obsRig) {
			o.n++
			tk := zone.Tick{Seq: o.n, At: o.at()}
			o.sc.DamageForTest(tk, o.peer, o.dummy, 2_000_000)
			for _, p := range []zone.Phase{zone.PhaseMovement, zone.PhaseTimeline, zone.PhaseEffects, zone.PhaseAI, zone.PhaseDeath, zone.PhaseSync} {
				o.sc.Phase(tk, p)
			}
			o.tick()
		}, pb.ChannelInterruptReason_CHANNEL_INTERRUPT_REASON_TARGET_LOST},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o := newObsRig(t)
			st := o.start(t)
			o.tick()
			o.fr.take()
			var got []*pb.ChannelInterrupted
			collect := func() { got = append(got, seeChannels(o.fr.takeFor("c9")).interrupted...) }
			o.fr.take()
			c.do(t, o)
			collect()
			if len(got) != 1 || got[0].Reason != c.want || got[0].ChannelId != st.ChannelId ||
				got[0].Kind != pb.ChannelKind_CHANNEL_KIND_OBSERVE || got[0].CooldownReadyAtUnixMs != 0 {
				t.Fatalf("interrupted %v, want %v", got, c.want)
			}
			if o.pl.Channel.Active() {
				t.Fatal("hold still on")
			}
			for o.at() < num.Millis(st.EndsAtUnixMs)+1000 {
				o.tick()
			}
			if len(o.facts) != 0 {
				t.Fatalf("a broken hold counted: %+v", o.facts)
			}
		})
	}
}

// A hold broken half way starts again from zero.
func TestObserveRestartsFromZero(t *testing.T) {
	o := newObsRig(t)
	first := o.start(t)
	for o.at() < num.Millis(first.StartedAtUnixMs)+obsHold/2 {
		o.tick()
	}
	o.tick(o.submit("qmj_a0", o.dummy.ID))
	for o.pl.Cast.Active {
		o.tick()
	}
	o.fr.take()
	o.tick(observeReq("ob2", uint64(o.dummy.ID)))
	s := seeChannels(o.fr.takeFor("c9"))
	if len(s.started) != 1 || s.started[0].StartedAtUnixMs != int64(o.at()) ||
		s.started[0].EndsAtUnixMs != int64(o.at()+obsHold) {
		t.Fatalf("restart %v (errs %v)", s.started, s.errs)
	}
}

// Refusals answer the request at once and start nothing.
func TestObserveRefusals(t *testing.T) {
	cases := []struct {
		name string
		prep func(o *obsRig) uint64
		want pb.ErrorCode
	}{
		{"no objective waits", func(o *obsRig) uint64 { o.watch("mech_other"); return uint64(o.dummy.ID) },
			pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_CONDITION_UNMET},
		{"not a target template", func(o *obsRig) uint64 { o.dummy.Template = "M102"; return uint64(o.dummy.ID) },
			pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_CONDITION_UNMET},
		{"out of range", func(o *obsRig) uint64 {
			o.pl.Move.Place(geom.Pt{X: o.dummy.Move.Pos().X - 8_001, Y: o.dummy.Move.Pos().Y})
			return uint64(o.dummy.ID)
		}, pb.ErrorCode_ERROR_CODE_WORLD_INTERACT_OUT_OF_RANGE},
		{"no such entity", func(*obsRig) uint64 { return 99_999 }, pb.ErrorCode_ERROR_CODE_WORLD_TARGET_NOT_FOUND},
		{"another player's personal unit", func(o *obsRig) uint64 { o.dummy.OnlyFor = o.peer.ID; return uint64(o.dummy.ID) },
			pb.ErrorCode_ERROR_CODE_WORLD_TARGET_NOT_FOUND},
		{"a player", func(o *obsRig) uint64 { return uint64(o.peer.ID) }, pb.ErrorCode_ERROR_CODE_WORLD_TARGET_NOT_FOUND},
		{"dead target", func(o *obsRig) uint64 { o.dummy.Alive = false; return uint64(o.dummy.ID) },
			pb.ErrorCode_ERROR_CODE_WORLD_TARGET_NOT_FOUND},
		{"observer dead", func(o *obsRig) uint64 { o.pl.Alive = false; return uint64(o.dummy.ID) },
			pb.ErrorCode_ERROR_CODE_WORLD_ENTITY_DEAD},
		{"already channelling", func(o *obsRig) uint64 {
			o.tick(observeReq("ob0", uint64(o.dummy.ID)))
			return uint64(o.dummy.ID)
		}, pb.ErrorCode_ERROR_CODE_WORLD_CHANNELING},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o := newObsRig(t)
			target := c.prep(o)
			o.fr.take()
			active := o.pl.Channel
			o.tick(observeReq("obx", target))
			list := o.fr.takeFor("c9")
			rc := obsReceipts(list)["obx"]
			if rc == nil || rc.Accepted || rc.ErrorCode != c.want || rc.TargetEntityId != target {
				t.Fatalf("receipt %v, want %v", rc, c.want)
			}
			if s := seeChannels(list); len(s.started) != 0 || o.pl.Channel != active {
				t.Fatalf("a refusal started %v", s.started)
			}
		})
	}
}

// A wild monster of the configured template (SQ105's M106) is a target
// too: holding on it does not engage it (no threat, no first hit), so its
// pool, kill ownership and drops are as without the hold.
func TestObserveWildMonsterKeepsOwnershipAndLoot(t *testing.T) {
	var facts []scene.QuestFact
	r := newLootRigCfg(t, map[string]string{"m101": "rare"}, loot.NewPlanner, func(c *scene.Config) {
		c.Observations = fixtureObservations(t, "m101")
		c.Quests = &scene.QuestConfig{Record: func(f scene.QuestFact) { facts = append(facts, f) }}
	})
	r.sc.QuestsLoaded(zone.Tick{Seq: r.n, At: r.at()}, 9, port.QuestLog{Version: 1,
		Watches: []port.QuestWatch{{Kind: port.QuestMechanic, Ref: obsMechanic}}}, nil)
	home := r.dummy.Home
	r.fr.take()
	r.tick(observeReq("ob1", uint64(r.dummy.ID)))
	if s := seeChannels(r.fr.takeFor("c9")); len(s.started) != 1 {
		t.Fatalf("no hold on the wild monster: %v", s.errs)
	}
	for range int(obsHold/50) + 2 {
		r.tick()
	}
	if len(facts) != 1 || facts[0].Kind != port.QuestMechanic || facts[0].Ref != obsMechanic {
		t.Fatalf("facts %+v", facts)
	}
	if !r.dummy.Alive || r.dummy.Combat.HP != 1_000_000 || len(r.dummy.Mob.Threat) != 0 || r.dummy.Mob.FirstHit != 0 ||
		r.dummy.Home.Pool != home.Pool || r.dummy.Home.Pos != home.Pos || r.dummy.OnlyFor != 0 || len(r.plans) != 0 {
		t.Fatalf("the hold touched the monster: alive %v HP %d threat %v first %d home %+v only %d plans %d",
			r.dummy.Alive, r.dummy.Combat.HP, r.dummy.Mob.Threat, r.dummy.Mob.FirstHit, r.dummy.Home, r.dummy.OnlyFor,
			len(r.plans))
	}
	r.killDummy(t)
	if len(r.plans) != 1 || r.plans[0].Attribution.Owner != (lootplan.Owner{Kind: lootplan.OwnerCharacter, CharacterID: 9}) ||
		r.plans[0].Source.LootProfileID != "rare" {
		t.Fatalf("kill settlement after the hold: %+v", r.plans)
	}
}
