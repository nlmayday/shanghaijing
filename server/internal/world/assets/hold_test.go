package assets

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

func (k *fakeKernel) count() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.subs)
}

// P2-A16 归营符：the owning scene may take a command before anything is
// marked or submitted (a channelled use): the kernel sees nothing and no
// mark is set; a refusal the scene gives is handed to the kernel like any
// loop refusal (stored for resends and queries).
func TestGateDeferTakesCommandBeforeKernel(t *testing.T) {
	f := primed(t)
	var seen []string
	f.g.SetDefer(func(_ uint64, c port.CharacterID, ac *pb.AssetCommand) (bool, pb.ErrorCode) {
		seen = append(seen, ac.GetRequestId())
		switch ac.GetRequestId() {
		case "held":
			return true, 0
		case "refused":
			return true, pb.ErrorCode_ERROR_CODE_RECALL_IN_COMBAT
		}
		return false, 0
	})
	f.g.Handle(2, useCmd("held", "p1", 100))
	if f.k.count() != 0 || f.g.PendingCount(charA) != 0 || f.g.PendingUse(charA) {
		t.Fatalf("a taken command reached the kernel (%d) or was marked (%d)", f.k.count(), f.g.PendingCount(charA))
	}
	f.g.Handle(3, useCmd("refused", "p1", 150))
	if f.k.count() != 1 || f.k.sub(0).req.Refused != pb.ErrorCode_ERROR_CODE_RECALL_IN_COMBAT || f.g.PendingCount(charA) != 0 {
		t.Fatalf("refusal: %d submissions", f.k.count())
	}
	f.g.Handle(4, useCmd("plain", "p1", 200))
	if f.k.count() != 2 || f.k.sub(1).req.Refused != 0 || !f.g.PendingUse(charA) {
		t.Fatal("a command the scene did not take was not submitted")
	}
	if len(seen) != 3 {
		t.Fatalf("defer saw %v", seen)
	}
}

// P2-A16 归营符：a taken command is released later (its channel completed):
// it goes to the kernel as received at the release, through the world
// precheck but not the defer hook again, and its commit runs the used hook
// once. A dropped one (the channel was interrupted) is refused through the
// kernel with the code given, so nothing is consumed and a resend gets the
// same answer.
func TestGateReleaseAndDropTakenCommands(t *testing.T) {
	f := primed(t)
	defers := 0
	f.g.SetDefer(func(uint64, port.CharacterID, *pb.AssetCommand) (bool, pb.ErrorCode) { defers++; return true, 0 })
	var used []string
	f.g.SetUsed(func(_ port.CharacterID, ac *pb.AssetCommand, template string) {
		used = append(used, ac.GetRequestId()+"="+template)
	})
	held := useCmd("t1", "p1", 100).Envelope.GetAssetCommand()
	f.g.Handle(2, useCmd("t1", "p1", 100))
	f.g.Release(5, charA, held, 10_100)
	if defers != 1 || f.k.count() != 1 {
		t.Fatalf("release: defers %d submissions %d", defers, f.k.count())
	}
	if s := f.k.sub(0).req; s.RequestID != "t1" || s.Refused != 0 || s.ReceivedUnixMs != 10_100 || s.Command != held {
		t.Fatalf("released %+v", s)
	}
	if !f.g.PendingUse(charA) {
		t.Fatal("a released use is not pending")
	}
	f.k.sub(0).done(useSuccess("t1", 10_150, &pb.AssetViewSync{RemovedItemIds: []string{"p1"}}))
	f.g.Drain(6)
	if len(used) != 1 || used[0] != "t1=item_hp_potion_t1" {
		t.Fatalf("used %v", used)
	}
	dropped := useCmd("t2", "e1", 20_000).Envelope.GetAssetCommand()
	f.g.Drop(7, charA, dropped, 20_000, pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE)
	if s := f.k.sub(1).req; s.RequestID != "t2" || s.Refused != pb.ErrorCode_ERROR_CODE_BAG_ITEM_NOT_USABLE || f.g.PendingCount(charA) != 0 {
		t.Fatalf("dropped %+v pending %d", s, f.g.PendingCount(charA))
	}
}
