package main

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// The account picker logs why it skipped each pool account (总指挥 2026-12-27):
// a full slot list and no open class read differently, and a usable list has no reason.
func TestSlotSkipReason(t *testing.T) {
	chars := func(n int) []*pb.CharacterSummary { return make([]*pb.CharacterSummary, n) }
	cases := []struct {
		name string
		list *pb.ListCharactersResponse
		want string
	}{
		{"free slot", &pb.ListCharactersResponse{Characters: chars(1), SlotCount: 3, OpenClassIds: []string{"qmj"}}, ""},
		{"slots full", &pb.ListCharactersResponse{Characters: chars(3), SlotCount: 3, OpenClassIds: []string{"qmj"}}, "角色位已满 3/3"},
		{"no open class", &pb.ListCharactersResponse{Characters: chars(0), SlotCount: 3}, "没有开放的职业"},
	}
	for _, c := range cases {
		if got := slotSkipReason(c.list); got != c.want {
			t.Errorf("%s: slotSkipReason = %q, want %q", c.name, got, c.want)
		}
	}
}
