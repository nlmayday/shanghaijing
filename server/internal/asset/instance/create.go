package instance

import (
	"context"
	"fmt"
	"time"
)

// sourceClasses are the twelve source_class values (06_data/03 §2) and
// STARTER, the starter weapon granted until the tutorial quests ship
// (ISS-305① 总指挥 2026-12-14; migration 00036).
var sourceClasses = map[string]bool{
	"NATURAL": true, "AUTO": true, "QUEST": true, "CRAFT": true, "STORE": true, "ACTIVITY": true, "SOCIAL": true,
	"PAYMENT": true, "GM": true, "COMPENSATION": true, "MIGRATION": true, "TEST": true, "STARTER": true,
}

func checkNew(it Item, eq *Equipment) error {
	if err := ValidRootEvent(it.RootEventID); err != nil {
		return err
	}
	switch {
	case it.ID <= 0 || it.TemplateID == "" || it.Amount <= 0:
		return fmt.Errorf("%w: item %d template %q amount %d", ErrBadInput, it.ID, it.TemplateID, it.Amount)
	case !sourceClasses[it.Source.Class]:
		return fmt.Errorf("%w: source class %q", ErrBadInput, it.Source.Class)
	case (it.Binding == Unbound) != (it.BoundOwnerID == 0):
		return fmt.Errorf("%w: binding %q with bound owner %d", ErrBadInput, it.Binding, it.BoundOwnerID)
	case it.Kind == KindEquipment && (eq == nil || it.Amount != 1):
		return fmt.Errorf("%w: equipment needs its generation input and amount 1", ErrBadInput)
	case it.Kind == KindStack && eq != nil:
		return fmt.Errorf("%w: a stack has no equipment generation input", ErrBadInput)
	case it.Kind != KindEquipment && it.Kind != KindStack:
		return fmt.Errorf("%w: kind %q", ErrBadInput, it.Kind)
	}
	return nil
}

// Create inserts a new instance (and, for equipment, its generation input)
// at a creatable place, writes the CREATED ledger row and queues
// asset.instance.created. The instance must point to a valid generating
// root event (§3 invariant 6); it starts at version 0.
func Create(ctx context.Context, st Store, op *Op, it Item, eq *Equipment) (Item, error) {
	if err := op.validate(); err != nil {
		return Item{}, err
	}
	if err := checkNew(it, eq); err != nil {
		return Item{}, err
	}
	if err := AllowedCreate(it.Place.Location); err != nil {
		return Item{}, err
	}
	if err := checkShape(it.Place); err != nil {
		return Item{}, err
	}
	it, err := markForOwner(ctx, st, it, it.Place)
	if err != nil {
		return Item{}, err
	}
	if err := touchContainers(ctx, st, op.Now, it.ID, it.Place); err != nil {
		return Item{}, err
	}
	it.Version = 0
	it.AcquiredAt = AcquiredAfter(Place{}, time.Time{}, it.Place, op.Now)
	if err := st.Insert(ctx, it, op.Now); err != nil {
		return Item{}, err
	}
	if eq != nil {
		if err := st.InsertEquipment(ctx, it.ID, *eq); err != nil {
			return Item{}, err
		}
	}
	if err := writeStep(ctx, st, op, step{itemID: it.ID, kind: evCreated, to: it.Place, amountTo: it.Amount}); err != nil {
		return Item{}, err
	}
	emitCreated(op, it, eq)
	return it, nil
}
