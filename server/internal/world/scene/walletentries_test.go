package scene_test

import (
	"sync"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/assets"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/zone"
)

// viewKernel holds every view load and answers them all with an empty
// full view when answer is called.
type viewKernel struct {
	mu    sync.Mutex
	dones []func(port.AssetReply)
}

func (k *viewKernel) SubmitAsset(port.AssetRequest, func(port.AssetReply)) error { return nil }

func (k *viewKernel) LoadAssetView(_ port.AssetRequest, done func(port.AssetReply)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.dones = append(k.dones, done)
	return nil
}

func (k *viewKernel) answer() {
	k.mu.Lock()
	ds := k.dones
	k.dones = nil
	k.mu.Unlock()
	for _, d := range ds {
		d(port.AssetReply{View: &pb.AssetViewSync{Full: true}})
	}
}

// pushedEntries are the wallet entries of the incremental syncs sent.
func pushedEntries(envs []*pb.Envelope) []*pb.WalletEntryView {
	var out []*pb.WalletEntryView
	for _, e := range envs {
		if v := e.GetAssetViewSync(); v != nil && !v.GetFull() {
			out = append(out, v.GetWalletEntries()...)
		}
	}
	return out
}

func walletRig(t *testing.T) (*groundRig, *viewKernel, *assetDownlink) {
	t.Helper()
	k, dl := &viewKernel{}, &assetDownlink{}
	g, err := assets.New(assets.Config{Kernel: k, Downlink: dl})
	if err != nil {
		t.Fatal(err)
	}
	r := newGroundRig(t, func(c *scene.Config) { c.Assets = g })
	// the player's client asked for its view on entering (the gate knows it)
	r.tickAs(9, "c9", &pb.Envelope{RequestId: "v-1",
		Payload: &pb.Envelope_AssetViewRequest{AssetViewRequest: &pb.AssetViewRequest{}}})
	k.answer()
	r.tick()
	dl.take()
	return r, k, dl
}

// P2-C12b: a committed kill settlement pushes each recipient's ledger rows
// (the settlement result's wallet credits) in an incremental sync with the
// wallet refresh; another character's rows are not sent to the player.
func TestKillSettledPushesWalletEntries(t *testing.T) {
	r, k, dl := walletRig(t)
	r.killDummy(t)
	p := r.plans[0]
	mine := &pb.WalletEntryView{EntryId: 71, Amount: 5, CounterpartyRef: "m101",
		Reason: pb.WalletEntryReason_WALLET_ENTRY_REASON_KILL}
	res := lootplan.SettleResult{DeathEvent: p.DeathEvent, Wallet: []lootplan.WalletCredit{
		{CharacterID: 8, Entry: &pb.WalletEntryView{EntryId: 70}}, {CharacterID: 9, Entry: mine}}}
	stone := false
	for _, gr := range p.Grants {
		stone = stone || (gr.CharacterID == 9 && gr.SpiritStone > 0)
	}
	if !stone {
		t.Fatal("setup: the kill grants the player no spirit stone")
	}
	r.sc.KillSettled(zone.Tick{Seq: r.n, At: r.at()}, p.DeathEvent, res, nil)
	k.answer()
	r.tick()
	got := pushedEntries(dl.take())
	if len(got) != 1 || got[0].GetEntryId() != 71 || got[0].GetCounterpartyRef() != "m101" {
		t.Fatalf("pushed entries %v, want the player's kill row", got)
	}
}

// P2-C12b: a quest reward delivered outside the loop (B14 Deliverer)
// pushes the rows its result carries.
func TestRewardDeliveredPushesWalletEntries(t *testing.T) {
	r, k, dl := walletRig(t)
	row := &pb.WalletEntryView{EntryId: 81, Amount: 30, SourceNameKey: "loc.quest.mq101.name",
		Reason: pb.WalletEntryReason_WALLET_ENTRY_REASON_QUEST_REWARD}
	r.sc.RewardDelivered(port.CharacterID(9), &pb.AssetCommandResult{RequestId: "quest-submit:1",
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS, Views: &pb.AssetViewSync{WalletEntries: []*pb.WalletEntryView{row}}})
	k.answer()
	r.tick()
	got := pushedEntries(dl.take())
	if len(got) != 1 || got[0].GetEntryId() != 81 || got[0].GetSourceNameKey() != "loc.quest.mq101.name" {
		t.Fatalf("pushed entries %v, want the delivered reward row", got)
	}
}
