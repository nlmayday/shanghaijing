package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

type deliveredCalls struct {
	got []port.CharacterID
	err error
}

func (d *deliveredCalls) RewardDelivered(c port.CharacterID, _ *pb.AssetCommandResult) error {
	d.got = append(d.got, c)
	return d.err
}

// The deliverer's committed hook hands each automatic submit to the world;
// a character in no map is quiet, other refusals are logged.
func TestRewardDeliveredWith(t *testing.T) {
	var buf bytes.Buffer
	sl := slog.New(slog.NewTextHandler(&buf, nil))
	w := &deliveredCalls{err: port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_NOT_IN_MAP, "offline")}
	fn := rewardDeliveredWith(w, sl)
	fn(9, &pb.AssetCommandResult{RequestId: "quest-submit:1"})
	if len(w.got) != 1 || w.got[0] != 9 || buf.Len() != 0 {
		t.Fatalf("calls %v log %q", w.got, buf.String())
	}
	w.err = port.Errorf(pb.ErrorCode_ERROR_CODE_WORLD_BUSY, "busy")
	fn(9, &pb.AssetCommandResult{RequestId: "quest-submit:2"})
	if !strings.Contains(buf.String(), "quest-submit:2") {
		t.Fatalf("busy refusal not logged: %q", buf.String())
	}
}
