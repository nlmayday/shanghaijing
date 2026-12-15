// Package quest is the quest domain (P2-B13; 02_requirements/14 §3–§5,
// §14, §15; 05_technology/02 §10): the quest state machine, accepting and
// abandoning, objective progress driven only by server domain events, and
// the read model the world shows (SelfState.quests, QuestTrackerUpdate).
//
//   - States are the names of 05_technology/02 §10 and only move along its
//     edges (CanMove). HIDDEN, TRIGGERABLE and AVAILABLE are derived from
//     the prerequisite graph and the stored instances; every state after
//     acceptance is a quest_instances row.
//   - Accepting freezes the quest, objective and reward versions, and each
//     objective's type, target filter and count (quest_objective_progress):
//     a configuration hot update never changes an instance in progress.
//   - Progress comes only from server events (Event): a kill settlement
//     (KillProgress, inside the settlement transaction), a committed
//     dialogue choice (DIALOGUE_CHOOSE), and the world's interaction,
//     region, landmark, mechanic and pickup events (Book.Record, one
//     transaction each). The same root event counts at most once per
//     objective (quest_progress_events primary key).
//   - Objectives of one quest progress in parallel; `order` only sorts them
//     for display (the design gives no sequencing rule).
//
// Rewards (QUEST_SUBMIT, REWARDING → COMPLETED) are P2-B14's; the main
// chapter's triggers are P2-B15's.
package quest

// State is a quest state of 05_technology/02 §10 (the stored names).
type State string

// The states.
const (
	Hidden            State = "HIDDEN"
	Triggerable       State = "TRIGGERABLE"
	Available         State = "AVAILABLE"
	Active            State = "ACTIVE"
	Completable       State = "COMPLETABLE"
	Rewarding         State = "REWARDING"
	Completed         State = "COMPLETED"
	Failed            State = "FAILED"
	Terminated        State = "TERMINATED"
	Abandoned         State = "ABANDONED"
	MigrationRequired State = "MIGRATION_REQUIRED"
	ClosedCompensated State = "CLOSED_COMPENSATED"
)

// States lists every state.
func States() []State {
	return []State{Hidden, Triggerable, Available, Active, Completable, Rewarding, Completed, Failed, Terminated,
		Abandoned, MigrationRequired, ClosedCompensated}
}

// unfinished are the states a version freeze may interrupt ("任意未完成态"):
// MIGRATION_REQUIRED restores to the state it froze.
var unfinished = []State{Hidden, Triggerable, Available, Active, Completable, Rewarding, Failed}

// edges are the explicit edges of 05_technology/02 §10. The weekly reset
// (COMPLETED → AVAILABLE, 14 §4) is not a P2 edge: weekly region quests
// come with P3.
var edges = func() map[State][]State {
	e := map[State][]State{
		Hidden:      {Triggerable},
		Triggerable: {Available},
		Available:   {Active},
		Active:      {Completable, Failed, Abandoned},
		Completable: {Rewarding, Abandoned},
		// REWARDING retries only with the same instance and settlement event.
		Rewarding:         {Completed, Rewarding},
		Failed:            {Available, Terminated},
		Abandoned:         {Available},
		MigrationRequired: append([]State{ClosedCompensated}, unfinished...),
	}
	for _, s := range unfinished {
		e[s] = append(e[s], MigrationRequired)
	}
	return e
}()

// CanMove reports whether from → to is an edge of 05_technology/02 §10.
func CanMove(from, to State) bool {
	for _, s := range edges[from] {
		if s == to {
			return true
		}
	}
	return false
}
