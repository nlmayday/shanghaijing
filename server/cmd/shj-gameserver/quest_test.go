package main

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/asset/loot"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-B13: the formal configuration binds the quest rules and registers
// the three quest commands.
func TestQuestCommandsRegistered(t *testing.T) {
	p := formalPrepared(t, account.EnvDev)
	rules, err := bindQuests(p)
	if err != nil {
		t.Fatal(err)
	}
	rewards, err := bindRewards(p)
	if err != nil {
		t.Fatal(err)
	}
	reg := tx.NewRegistry()
	if err := registerQuest(reg, rules, rewards); err != nil {
		t.Fatal(err)
	}
	for _, op := range []pb.AssetOperation{pb.AssetOperation_ASSET_OPERATION_QUEST_ACCEPT,
		pb.AssetOperation_ASSET_OPERATION_QUEST_ABANDON, pb.AssetOperation_ASSET_OPERATION_DIALOGUE_CHOOSE} {
		if _, ok := reg.Lookup(op); !ok {
			t.Errorf("%s not registered", op)
		}
	}
}

type fakeBook struct {
	log quest.Log
	err error
	got []quest.Event
}

func (f *fakeBook) Log(context.Context, int64) (quest.Log, error) { return f.log, f.err }

func (f *fakeBook) Record(_ context.Context, ev quest.Event) (bool, error) {
	f.got = append(f.got, ev)
	return f.err == nil, f.err
}

// The kill hook refuses a malformed death ID and passes the rewardless
// mark through (a rewardless death counts for nobody, without a query).
func TestQuestKillHookAdapter(t *testing.T) {
	if _, err := (questKillHook{}).OnKill(context.Background(), nil, loot.Settled{DeathEvent: "x"}); err == nil {
		t.Fatal("malformed death event accepted")
	}
	evs, err := (questKillHook{}).OnKill(context.Background(), nil, loot.Settled{DeathEvent: "1000", MonsterID: "m101",
		Eligible: []int64{11}, Rewardless: true})
	if err != nil || len(evs) != 0 {
		t.Fatalf("rewardless kill: %v %v", evs, err)
	}
	if got := (questPickupHook{}).Emits(); len(got) != 2 {
		t.Fatalf("pickup hook emits %v", got)
	}
}

// The world's quest port carries the log and the events through.
func TestQuestPortAdapter(t *testing.T) {
	tr := &pb.QuestTrack{QuestId: "mq101"}
	entry := &pb.NpcQuestEntry{QuestId: "mq101"}
	b := &fakeBook{log: quest.Log{Version: 7, Tracks: []*pb.QuestTrack{tr},
		Watches:  []quest.Watch{{Kind: quest.KindKill, Ref: "m101", Progress: 2}},
		Offers:   []quest.Offer{{NPC: "npc_lu", Entry: entry}},
		Triggers: []quest.Watch{{Kind: quest.KindVisitLandmark, Ref: "lm_qh_duanwei"}}}}
	qp := questPort{book: b}
	l, err := qp.QuestLog(context.Background(), 11)
	if err != nil || l.Version != 7 || len(l.Tracks) != 1 || l.Tracks[0] != tr ||
		!l.Watching(port.QuestKill, "m101") || l.Progress(port.QuestKill, "m101") != 2 || len(l.Offers) != 1 || l.Offers[0].NPC != "npc_lu" ||
		l.Offers[0].Entry != entry || !l.Triggered(port.QuestVisitLandmark, "lm_qh_duanwei") ||
		l.Triggered(port.QuestVisitLandmark, "lm_other") { // ISS-362
		t.Fatalf("log %+v %v", l, err)
	}
	changed, err := qp.RecordQuestEvent(context.Background(), port.QuestEvent{Character: 11,
		Kind: port.QuestVisitLandmark, Ref: "lm_a", MapID: "w01", RootEventID: "waystone:11:lm_a"})
	if err != nil || !changed || len(b.got) != 1 {
		t.Fatalf("record %v %v %+v", changed, err, b.got)
	}
	if ev := b.got[0]; ev.Character != 11 || ev.Kind != quest.KindVisitLandmark || ev.Ref != "lm_a" ||
		ev.MapID != "w01" || ev.RootEventID != "waystone:11:lm_a" {
		t.Fatalf("event %+v", ev)
	}
	boom := errors.New("db down")
	if _, err := (questPort{book: &fakeBook{err: boom}}).QuestLog(context.Background(), 11); !errors.Is(err, boom) {
		t.Fatalf("error %v", err)
	}
}

type fakeDeliverer struct {
	got []int64
	err error
}

func (f *fakeDeliverer) DeliverCharacter(_ context.Context, c int64) error {
	f.got = append(f.got, c)
	return f.err
}

// Reading the log first delivers completed quests without a submit NPC
// (P2-B14 fallback of the completion trigger); a failed delivery is only
// logged, the log is still read.
func TestQuestPortDeliversBeforeTheLog(t *testing.T) {
	d := &fakeDeliverer{err: errors.New("busy")}
	qp := questPort{book: &fakeBook{log: quest.Log{Version: 3}}, deliver: d, log: slog.New(slog.DiscardHandler)}
	l, err := qp.QuestLog(context.Background(), 11)
	if err != nil || l.Version != 3 || len(d.got) != 1 || d.got[0] != 11 {
		t.Fatalf("log %+v %v, delivered %v", l, err, d.got)
	}
}
