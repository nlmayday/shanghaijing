package assets

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

func useCmd(req, item string, receivedMs int64) *port.Command {
	c := assetCmd(req, pb.AssetOperation_ASSET_OPERATION_ITEM_USE, item)
	c.Envelope.GetAssetCommand().Body = &pb.AssetCommand_ItemUse{ItemUse: &pb.ItemUse{ItemId: item}}
	c.ReceivedUnixMs = receivedMs
	return c
}

func useSuccess(req string, committedMs int64, views *pb.AssetViewSync) port.AssetReply {
	return port.AssetReply{Result: &pb.AssetCommandResult{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE,
		Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: committedMs, Views: views}}
}

// primed is a gate that has relayed charA's full view: a potion stack "p1"
// and an equipment instance "e1".
func primed(t *testing.T) *fx {
	t.Helper()
	f := newFx(t)
	f.g.Track(charA, connA)
	f.g.Refresh(charA, nil)
	f.k.views[0].done(port.AssetReply{View: &pb.AssetViewSync{Full: true,
		KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS},
		Stacks:        []*pb.StackView{{StackId: "p1", TemplateId: "item_hp_potion_t1", Amount: 2}},
		Items:         []*pb.ItemInstanceView{{InstanceId: "e1", TemplateId: "eq_sword"}}}})
	f.g.Drain(1)
	return f
}

// P2-A16: the gate learns which template each of the character's items is
// from the views it relays (full views, results, removals), so the loop can
// check a use before anything is consumed.
func TestGateKnowsTemplatesFromViews(t *testing.T) {
	f := primed(t)
	f.g.Refresh(charA, nil) // a full view of the wallets only keeps the items
	f.k.views[1].done(port.AssetReply{View: &pb.AssetViewSync{Full: true,
		KindsIncluded: []pb.AssetViewKind{pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS}}})
	f.g.Drain(1)
	if tp, ok := f.g.TemplateOf(charA, "p1"); !ok || tp != "item_hp_potion_t1" {
		t.Fatalf("p1: %q %v", tp, ok)
	}
	if tp, ok := f.g.TemplateOf(charA, "e1"); !ok || tp != "eq_sword" {
		t.Fatalf("e1: %q %v", tp, ok)
	}
	f.g.Handle(2, useCmd("u1", "p1", 100))
	f.k.sub(0).done(useSuccess("u1", 150, &pb.AssetViewSync{RemovedItemIds: []string{"p1"},
		Stacks: []*pb.StackView{{StackId: "p2", TemplateId: "item_mp_potion_t2"}}}))
	f.g.Drain(3)
	if _, ok := f.g.TemplateOf(charA, "p1"); ok {
		t.Fatal("a removed stack is still known")
	}
	if tp, ok := f.g.TemplateOf(charA, "p2"); !ok || tp != "item_mp_potion_t2" {
		t.Fatalf("p2 from a result: %q %v", tp, ok)
	}
	if _, ok := f.g.TemplateOf(port.CharacterID(99), "p1"); ok {
		t.Fatal("another character's items")
	}
}

// P2-A15: the committed hook runs once for a committed command other than
// ITEM_USE (a teleport lands only after its fee and position commit); a
// refusal and a stored result replayed for a later resend do not run it.
func TestGateCommittedHookOncePerCommittedCommand(t *testing.T) {
	f := primed(t)
	var got []string
	f.g.SetCommitted(func(c port.CharacterID, ac *pb.AssetCommand, _ *pb.AssetCommandResult) {
		got = append(got, ac.GetRequestId())
	})
	tp := func(req string, ms int64) *port.Command {
		c := assetCmd(req, pb.AssetOperation_ASSET_OPERATION_TELEPORT)
		c.ReceivedUnixMs = ms
		return c
	}
	ok := func(req string, ms int64) port.AssetReply {
		return port.AssetReply{Result: &pb.AssetCommandResult{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_TELEPORT,
			Result: pb.AssetResult_ASSET_RESULT_SUCCESS, CommittedAtUnixMs: ms}}
	}
	f.g.Handle(2, tp("t1", 100))
	f.k.sub(0).done(ok("t1", 150))
	f.g.Drain(3)
	f.g.Handle(4, tp("t1", 40_000))
	f.k.sub(1).done(ok("t1", 150))
	f.g.Drain(5)
	f.g.Handle(6, tp("t2", 41_000))
	f.k.sub(2).done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: "t2",
		Operation: pb.AssetOperation_ASSET_OPERATION_TELEPORT, Result: pb.AssetResult_ASSET_RESULT_REJECTED,
		ErrorCode: pb.ErrorCode_ERROR_CODE_WALLET_INSUFFICIENT}})
	f.g.Drain(7)
	if len(got) != 1 || got[0] != "t1" {
		t.Fatalf("committed hook ran for %v", got)
	}
}

// The used hook runs once per committed ITEM_USE this loop submitted, with
// the template as it was before the commit; refusals, other operations and
// a stored result replayed for a later resend of the same request_id do
// not run it.
func TestGateUsedHookOncePerCommittedUse(t *testing.T) {
	f := primed(t)
	var used []string
	f.g.SetUsed(func(c port.CharacterID, ac *pb.AssetCommand, template string) {
		if c != charA {
			t.Errorf("used by %d", c)
		}
		used = append(used, ac.GetRequestId()+"="+template)
	})
	if !f.g.PendingUse(charA) {
		f.g.Handle(2, useCmd("u1", "p1", 100))
	}
	if !f.g.PendingUse(charA) {
		t.Fatal("no pending use after submitting one")
	}
	f.k.sub(0).done(useSuccess("u1", 150, &pb.AssetViewSync{RemovedItemIds: []string{"p1"}}))
	f.g.Drain(3)
	if len(used) != 1 || used[0] != "u1=item_hp_potion_t1" || f.g.PendingUse(charA) {
		t.Fatalf("after commit: %v pending %v", used, f.g.PendingUse(charA))
	}
	// A resend after the cooldown: the kernel answers the stored result.
	f.g.Handle(4, useCmd("u1", "p1", 40_000))
	f.k.sub(1).done(useSuccess("u1", 150, nil))
	f.g.Drain(5)
	f.g.Handle(6, useCmd("u2", "p1", 41_000))
	f.k.sub(2).done(port.AssetReply{Result: &pb.AssetCommandResult{RequestId: "u2",
		Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_USE, Result: pb.AssetResult_ASSET_RESULT_REJECTED,
		ErrorCode: pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND}})
	f.g.Drain(7)
	if len(used) != 1 {
		t.Fatalf("replay or refusal ran the hook: %v", used)
	}
}
