package realm

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/loadoutdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/progressdb"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/skill"
)

// What a GM node set moves besides the node (ISS-408, 总指挥 2026-12-31,
// choice a: only this GM path; the player path is unchanged).
//
// Capacity: the bag and the character warehouse become the free capacity
// of the target node plus the paid slots. No paid count is stored (P2 has
// no paid extension command), so paid is derived as the stored capacity
// minus the free capacity of the current node; a negative result, or a
// stored capacity above the configured limit, is refused
// (GM_VALUE_OUT_OF_RANGE), never forced. A new capacity that would leave
// an item in a slot past it is refused (BAG_FULL, WAREHOUSE_FULL); no item
// moves. The bonus records above the target are cleared, so breaking
// through them again adds their capacity again (test-marked by ISS-407).
//
// Manual: below the node manuals open at (the lowest unlock node of the
// class's manual skills, skill/skills), the manual goes back to the
// class's first, and the trial, the free switch and the cooldown are
// cleared. On any lowering the bar is fitted to the target node
// (rules/skill.FitBar), so no slot points at a skill locked there.

// capacityChange is one container's new capacity.
type capacityChange struct {
	container int64
	capacity  int
}

// planCapacities locks the growing containers and computes their new
// capacities; code is the refusal, if any. Nothing is written.
func (h gmNodeHandler) planCapacities(ctx context.Context, w *tx.Work, from, to int) ([]capacityChange, pb.ErrorCode, error) {
	var out []capacityChange
	for _, k := range growKinds {
		kind := kindName(k)
		c, found, err := progressdb.LockContainer(ctx, w.Tx, w.Cmd.Actor, kind)
		if err != nil || !found {
			if err != nil {
				return nil, 0, err
			}
			continue
		}
		caps := h.d.Capacities
		paid := c.Capacity - caps.Capacity(kind, from)
		if paid < 0 || c.Capacity > caps.Limit(kind) {
			return nil, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE, nil
		}
		next := caps.Capacity(kind, to) + paid
		if c.MaxSlot >= next {
			return nil, fullCode(k), nil
		}
		if next != c.Capacity {
			out = append(out, capacityChange{container: c.ID, capacity: next})
		}
	}
	return out, 0, nil
}

func fullCode(k pb.ContainerKind) pb.ErrorCode {
	if k == pb.ContainerKind_CONTAINER_KIND_BAG {
		return pb.ErrorCode_ERROR_CODE_BAG_FULL
	}
	return pb.ErrorCode_ERROR_CODE_WAREHOUSE_FULL
}

// applyCapacities writes the planned capacities and clears the bonus
// records above to.
func applyCapacities(ctx context.Context, w *tx.Work, changes []capacityChange, to int) error {
	for _, c := range changes {
		if err := progressdb.SetCapacity(ctx, w.Tx, c.container, c.capacity, w.Now); err != nil {
			return err
		}
	}
	return progressdb.ClearBonusAbove(ctx, w.Tx, w.Cmd.Actor, to)
}

// manualOpenNode is the node the manuals of class open at: the lowest
// unlock node of its skills on a manual route; false when it has none.
func manualOpenNode(p skill.Params, class build.ClassID) (build.Node, bool) {
	var node build.Node
	found := false
	for _, c := range p.Skills {
		if c.Owner != string(class) || c.Route == "" || c.Route == skill.RouteCore || c.Route == skill.RouteBasic {
			continue
		}
		if !found || c.UnlockNode < node {
			node, found = c.UnlockNode, true
		}
	}
	return node, found
}

// resetLoadout fits a saved loadout to the target node on a lowering and,
// below the manual open node, resets the manual state. A character with no
// saved loadout has nothing to reset (the defaults follow the node).
func (h gmNodeHandler) resetLoadout(ctx context.Context, w *tx.Work, from, to int) error {
	if to >= from {
		return nil
	}
	row, err := loadoutdb.Lock(ctx, w.Tx, w.Cmd.Actor)
	if err != nil || row.Version == 0 {
		return err
	}
	cls, err := loadoutdb.Class(ctx, w.Tx, w.Cmd.Actor)
	if err != nil {
		return err
	}
	class := build.ClassID(cls)
	next := row
	if open, ok := manualOpenNode(h.d.Skill, class); ok && build.Node(to) < open {
		m, ok := h.d.Manuals.DefaultManual(class)
		if !ok {
			return fmt.Errorf("realm: class %q of %d has no manual", cls, w.Cmd.Actor)
		}
		next.Manual, next.TrialUsed, next.FreeRealm, next.CooldownUntil = string(m), false, "", time.Time{}
	}
	bar := make([]build.SkillID, len(row.Bar))
	for i, id := range row.Bar {
		bar[i] = build.SkillID(id)
	}
	fit := skill.FitBar(h.d.Skill, build.Loadout{Node: build.Node(to), Class: class, Manual: build.ManualID(next.Manual),
		SkillBar: bar})
	next.Bar = make([]string, len(fit))
	for i, id := range fit {
		next.Bar[i] = string(id)
	}
	if sameLoadout(row, next) {
		return nil
	}
	next.Version = row.Version + 1
	return loadoutdb.Save(ctx, w.Tx, w.Cmd.Actor, next, w.Now)
}

func sameLoadout(a, b loadoutdb.Row) bool {
	return a.Manual == b.Manual && a.TrialUsed == b.TrialUsed && a.FreeRealm == b.FreeRealm &&
		a.CooldownUntil.Equal(b.CooldownUntil) && slices.Equal(a.Bar, b.Bar)
}
