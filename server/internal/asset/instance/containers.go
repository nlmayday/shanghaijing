package instance

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// checkShape refuses a place whose fields do not fit its location before
// the database has to (its CHECKs stay the last line, persist README §8.6).
func checkShape(p Place) error {
	if !p.Location.Known() {
		return fmt.Errorf("%w: %q", ErrUnknownLocation, p.Location)
	}
	switch {
	case p.Location.Terminal():
		if p.ContainerID != 0 || p.RefID != 0 {
			return fmt.Errorf("%w: terminal place with container or reference", ErrBadInput)
		}
	case p.Location.InContainer():
		equipped := p.Location == LocEquipped
		if p.ContainerID <= 0 || p.RefID != 0 || equipped != (p.EquipSlot != "") || equipped == (p.Slot >= 0) {
			return fmt.Errorf("%w: %s needs a container and exactly one slot", ErrSlotInvalid, p.Location)
		}
	default:
		if p.RefID <= 0 || p.ContainerID != 0 || p.Slot >= 0 || p.EquipSlot != "" {
			return fmt.Errorf("%w: %s needs a reference and no slot", ErrSlotInvalid, p.Location)
		}
	}
	if p.OwnerChar != 0 && p.OwnerAccount != 0 {
		return fmt.Errorf("%w: two owners", ErrBadInput)
	}
	return nil
}

// checkOwnerChange keeps ownership where it is: a move may give an
// ownerless instance (ground) an owner, or pass it between a character and
// that character's own account (account warehouse). Any other change of
// owner is a transfer that only market, trade and mail may make, through
// their own edges.
func checkOwnerChange(ctx context.Context, st Store, from, to Place) error {
	if from.OwnerChar == to.OwnerChar && from.OwnerAccount == to.OwnerAccount {
		return nil
	}
	if from.OwnerChar == 0 && from.OwnerAccount == 0 {
		return nil
	}
	char, acct := from.OwnerChar, to.OwnerAccount
	if char == 0 {
		char, acct = to.OwnerChar, from.OwnerAccount
	}
	if char != 0 && acct != 0 {
		got, err := st.AccountOf(ctx, char)
		if err != nil {
			return fmt.Errorf("instance: owner check: %w", err)
		}
		if got == acct {
			return nil
		}
	}
	return fmt.Errorf("%w: owner change %q -> %q is a transfer", ErrSlotInvalid, owner(from), owner(to))
}

// touchContainers locks every container the change touches in ascending ID
// order (receiving positions are type 90, after instances), bumps their
// version and checks the target slot: inside the current capacity, a
// container of the place's kind and owner, and free of any instance other
// than self.
func touchContainers(ctx context.Context, st Store, now time.Time, self int64, target Place, others ...Place) error {
	var ids []int64
	for _, p := range append(others, target) {
		if p.ContainerID != 0 {
			ids = append(ids, p.ContainerID)
		}
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) == 0 {
		return nil
	}
	got, err := st.Containers(ctx, ids, now)
	if err != nil {
		return fmt.Errorf("instance: lock containers: %w", err)
	}
	for _, cid := range ids {
		if _, ok := got[cid]; !ok {
			return fmt.Errorf("%w: container %d missing", ErrSlotInvalid, cid)
		}
	}
	if target.ContainerID == 0 {
		return nil
	}
	if err := fitsContainer(target, got[target.ContainerID]); err != nil {
		return err
	}
	taken, err := st.SlotTaken(ctx, self, target)
	if err != nil {
		return fmt.Errorf("instance: slot check: %w", err)
	}
	if taken {
		return fmt.Errorf("%w: container %d slot %d %q occupied", ErrSlotInvalid, target.ContainerID, target.Slot, target.EquipSlot)
	}
	return nil
}

func fitsContainer(p Place, c Container) error {
	switch {
	case c.Kind != p.ContainerKind:
		return fmt.Errorf("%w: container %d is %s, not %s", ErrSlotInvalid, p.ContainerID, c.Kind, p.ContainerKind)
	case c.OwnerChar != p.OwnerChar || c.OwnerAccount != p.OwnerAccount:
		return fmt.Errorf("%w: container %d belongs to someone else", ErrSlotInvalid, p.ContainerID)
	case p.Slot >= c.Capacity:
		return fmt.Errorf("%w: slot %d outside capacity %d", ErrSlotInvalid, p.Slot, c.Capacity)
	}
	return nil
}
