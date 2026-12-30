package main

import "testing"

// ISS-407⑧: drops carrying the test mark (a test account's kills) form a
// group of their own and never count as natural output, whatever the holder.
func TestTestMarkedDropsCountedApart(t *testing.T) {
	s := SummarizeSources([]ItemOutput{
		{Source: "NATURAL", Kind: "STACK", KillRoot: true, Events: 3, Pieces: 10},
		{Source: "NATURAL", Kind: "STACK", KillRoot: true, TestAccount: true, TestMarked: true, Events: 2, Pieces: 5},
		{Source: "NATURAL", Kind: "EQUIPMENT", KillRoot: true, TestMarked: true, Events: 1, Pieces: 1},
		{Source: "AUTO", Kind: "STACK", KillRoot: true, TestMarked: true, Events: 1, Pieces: 2},
		{Source: "NATURAL", Kind: "STACK", TestMarked: true, Events: 1, Pieces: 3},
	})
	if s.NaturalPieces != 10 {
		t.Errorf("natural output %d, want 10 (test-marked drops excluded)", s.NaturalPieces)
	}
	if s.NaturalTestMarkedPieces != 11 {
		t.Errorf("test-marked drops %d, want 11", s.NaturalTestMarkedPieces)
	}
	got := map[string]int64{}
	for _, r := range s.Rows {
		got[r.Group] += r.Pieces
	}
	if got[GroupNaturalTestMarked] != 11 || got[GroupNatural] != 10 {
		t.Errorf("groups %v, want %s=11 and %s=10", got, GroupNaturalTestMarked, GroupNatural)
	}
}
