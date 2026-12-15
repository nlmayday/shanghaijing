package quest_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/domain/quest"
)

// The edges of 05_technology/02 §10, written out from the contract.
func contractEdges() map[[2]quest.State]bool {
	e := map[[2]quest.State]bool{}
	add := func(from, to quest.State) { e[[2]quest.State{from, to}] = true }
	add(quest.Hidden, quest.Triggerable)
	add(quest.Triggerable, quest.Available)
	add(quest.Available, quest.Active)
	add(quest.Active, quest.Completable)
	add(quest.Completable, quest.Rewarding)
	add(quest.Rewarding, quest.Completed)
	add(quest.Rewarding, quest.Rewarding) // retry with the same instance and settlement event
	add(quest.Active, quest.Failed)
	add(quest.Failed, quest.Available)
	add(quest.Failed, quest.Terminated)
	add(quest.Active, quest.Abandoned)
	add(quest.Completable, quest.Abandoned)
	add(quest.Abandoned, quest.Available)
	unfinished := []quest.State{quest.Hidden, quest.Triggerable, quest.Available, quest.Active, quest.Completable,
		quest.Rewarding, quest.Failed}
	for _, s := range unfinished {
		add(s, quest.MigrationRequired)
		add(quest.MigrationRequired, s) // restored after migration
	}
	add(quest.MigrationRequired, quest.ClosedCompensated)
	return e
}

func TestStateMachineOnlyContractEdges(t *testing.T) {
	want := contractEdges()
	for _, from := range quest.States() {
		for _, to := range quest.States() {
			if got := quest.CanMove(from, to); got != want[[2]quest.State{from, to}] {
				t.Errorf("CanMove(%s, %s) = %v", from, to, got)
			}
		}
	}
	if quest.CanMove("BOGUS", quest.Active) || quest.CanMove(quest.Active, "BOGUS") {
		t.Error("unknown state moved")
	}
}
