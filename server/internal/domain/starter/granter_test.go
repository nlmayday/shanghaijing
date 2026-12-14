package starter

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

type fakeExec struct{ cmds []tx.Command }

func (f *fakeExec) Execute(_ context.Context, cmd tx.Command) tx.Reply {
	f.cmds = append(f.cmds, cmd)
	return tx.Reply{Result: &pb.AssetCommandResult{Result: pb.AssetResult_ASSET_RESULT_SUCCESS}}
}

type fakeClasses map[int64]string

func (f fakeClasses) ClassOf(_ context.Context, character int64) (string, error) {
	c, ok := f[character]
	if !ok {
		return "", errors.New("no character")
	}
	return c, nil
}

// a) The starter request ID is fixed per character.
func TestRequestID(t *testing.T) {
	if got := RequestID(11); got != "starter:11:qr_e" {
		t.Errorf("RequestID(11) = %q", got)
	}
}

// The generation event is derived from the character alone (总指挥
// 2026-12-14): a retry for the same character rolls the same affix, and
// different characters roll on different streams.
func TestGenEvent(t *testing.T) {
	first, again := GenEvent(11), GenEvent(11)
	if first != again {
		t.Error("GenEvent is not deterministic")
	}
	if GenEvent(11) == GenEvent(12) {
		t.Error("two characters share a generation event")
	}
	if GenEvent(11) == 0 {
		t.Error("GenEvent(11) is zero")
	}
}

// The granter submits one server-built STARTER_GRANT for a class with a
// starter kit, under the fixed request ID, and nothing for a class without
// one; a class lookup failure is an error.
func TestGranter(t *testing.T) {
	ex := &fakeExec{}
	kits := bind.StarterKits{"qmj": {Bundle: "bundle_starter_qr_e"}}
	g, err := NewGranter(ex, fakeClasses{11: "qmj", 12: "zyw"}, kits, clock.NewFake(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Grant(context.Background(), 11, 1); err != nil {
		t.Fatal(err)
	}
	if len(ex.cmds) != 1 {
		t.Fatalf("%d commands", len(ex.cmds))
	}
	c := ex.cmds[0]
	p, _ := c.Payload.(*pb.StarterGrant)
	if c.Operation != pb.AssetOperation_ASSET_OPERATION_STARTER_GRANT || c.Scope != tx.ScopeCharacter || c.Actor != 11 ||
		c.Account != 1 || c.RequestID != "starter:11:qr_e" || p.GetClassId() != "qmj" || p.GetBundleId() != "bundle_starter_qr_e" {
		t.Errorf("command %+v", c)
	}
	if err := g.Grant(context.Background(), 12, 1); err != nil || len(ex.cmds) != 1 {
		t.Errorf("class without a kit: err %v, %d commands", err, len(ex.cmds))
	}
	if err := g.Grant(context.Background(), 99, 1); err == nil {
		t.Error("unknown character granted")
	}
}
