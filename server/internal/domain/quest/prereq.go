package quest

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/persist/questdb"
)

// checkObjectivePrereqs refuses an objective prerequisite that is not an
// objective of q, is the objective itself, or closes a cycle (P2-B21; the
// data check CFG-X-OBJ-PREREQ says the same before release).
func checkObjectivePrereqs(q Quest) error {
	pre := make(map[string][]string, len(q.Objectives))
	for _, o := range q.Objectives {
		pre[o.ID] = o.Spec.Prereqs
	}
	for _, o := range q.Objectives {
		for _, p := range o.Spec.Prereqs {
			if p == o.ID {
				return fmt.Errorf("quest: %s: objective %s names itself as a prerequisite", q.ID, o.ID)
			}
			if _, ok := pre[p]; !ok {
				return fmt.Errorf("quest: %s: objective %s: prerequisite %q is not an objective of the quest", q.ID,
					o.ID, p)
			}
		}
	}
	const (
		visiting = 1
		done     = 2
	)
	mark := map[string]int{}
	var visit func(id string) error
	visit = func(id string) error {
		switch mark[id] {
		case visiting:
			return fmt.Errorf("quest: %s: objective prerequisite cycle through %s", q.ID, id)
		case done:
			return nil
		}
		mark[id] = visiting
		for _, p := range pre[id] {
			if err := visit(p); err != nil {
				return err
			}
		}
		mark[id] = done
		return nil
	}
	for _, o := range q.Objectives {
		if err := visit(o.ID); err != nil {
			return err
		}
	}
	return nil
}

// lockedSet lists the unfinished objectives of one instance whose frozen
// prerequisites are not all done (P2-B21): they take no events, are not
// watched and offer no choice. A prerequisite missing from the instance
// keeps the objective locked (binding refuses such a configuration).
func lockedSet(objs []questdb.Objective) (map[string]bool, error) {
	done := make(map[string]bool, len(objs))
	for _, o := range objs {
		done[o.ID] = o.Done()
	}
	out := map[string]bool{}
	for _, o := range objs {
		if o.Done() {
			continue
		}
		s, err := specOf(o)
		if err != nil {
			return nil, err
		}
		for _, p := range s.Prereqs {
			if !done[p] {
				out[o.ID] = true
				break
			}
		}
	}
	return out, nil
}
