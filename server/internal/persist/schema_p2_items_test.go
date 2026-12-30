package persist_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-S03 completion standard: the database alone rejects an item instance in
// two places (05_technology/02 §3 invariant 1). One row per instance holds its
// only location; CHECKs make the row name exactly one kind of place; unique
// indexes stop two instances sharing one slot or one ground drop.
func TestItemHasExactlyOneLocation(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	wantOK(t, "item in bag slot 0", insertItem(t, f, bagItem(1001, 0)))

	inWarehouse := bagItem(1001, 0)
	inWarehouse.location, inWarehouse.container, inWarehouse.ckind = "CHAR_WAREHOUSE", whA, "CHAR_WAREHOUSE"
	wantCode(t, "same instance written again into the warehouse", insertItem(t, f, inWarehouse), codeUnique)

	wantCode(t, "a second location by UPDATE: bag slot plus ground drop",
		exec(t, f, `UPDATE items SET location_ref_id = 9001 WHERE item_id = 1001`), codeCheck)
	wantCode(t, "a second location by UPDATE: ground without leaving the container",
		exec(t, f, `UPDATE items SET location = 'GROUND', location_ref_id = 9001 WHERE item_id = 1001`), codeCheck)

	both := bagItem(1002, 1)
	both.ref = int64(9002)
	wantCode(t, "new row in a bag slot and on the ground", insertItem(t, f, both), codeCheck)

	ground := groundItem(1003, 9003)
	ground.container, ground.ckind, ground.slot = bagA, "BAG", 2
	wantCode(t, "ground drop that also names a container", insertItem(t, f, ground), codeCheck)

	wantCode(t, "two instances in one bag slot", insertItem(t, f, bagItem(1004, 0)), codeUnique)

	wantOK(t, "item on ground drop 9005", insertItem(t, f, groundItem(1005, 9005)))
	wantCode(t, "two instances on one ground drop", insertItem(t, f, groundItem(1006, 9005)), codeUnique)

	unknown := bagItem(1007, 3)
	unknown.location = "BACKPACK"
	wantCode(t, "unknown location value", insertItem(t, f, unknown), codeCheck)

	destroyed := bagItem(1008, 4)
	destroyed.location = "DESTROYED"
	wantCode(t, "terminal instance that still names a container", insertItem(t, f, destroyed), codeCheck)

	noRef := groundItem(1009, 0)
	noRef.ref = nil
	wantCode(t, "ground drop without its drop reference", insertItem(t, f, noRef), codeCheck)

	slotOnGround := groundItem(1010, 9010)
	slotOnGround.slot = 5
	wantCode(t, "ground drop carrying a bag slot number", insertItem(t, f, slotOnGround), codeCheck)
}

// The container on the row must be of the location's kind and belong to the
// instance's owner; equip slots are unique per character.
func TestItemContainerMatchesLocationAndOwner(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)

	wrongKind := bagItem(2001, 0)
	wrongKind.container, wrongKind.ckind = whA, "CHAR_WAREHOUSE"
	wantCode(t, "BAG location in a warehouse container", insertItem(t, f, wrongKind), codeCheck)

	lying := bagItem(2002, 0)
	lying.ckind = "QUEST_BAG"
	wantCode(t, "container_kind that is not the container's kind", insertItem(t, f, lying), codeForeignKey)

	stranger := bagItem(2003, 0)
	stranger.container = bagB
	wantCode(t, "instance of A in B's bag", insertItem(t, f, stranger), codeForeignKey)

	noOwner := bagItem(2004, 0)
	noOwner.ownerChar = nil
	wantCode(t, "bag instance without owner", insertItem(t, f, noOwner), codeCheck)

	twoOwners := bagItem(2005, 0)
	twoOwners.ownerAcct = acctA
	wantCode(t, "instance with character and account owner", insertItem(t, f, twoOwners), codeCheck)

	weapon := item{id: 2006, kind: "EQUIPMENT", amount: 1, location: "EQUIPPED", container: eqA, ckind: "EQUIPPED",
		equipSlot: "weapon", ownerChar: charA, root: "kill:1"}
	wantOK(t, "weapon equipped", insertItem(t, f, weapon))
	weapon.id = 2007
	wantCode(t, "second weapon in the same equip slot", insertItem(t, f, weapon), codeUnique)
	weapon.id, weapon.equipSlot, weapon.slot = 2008, nil, 0
	wantCode(t, "equipped instance without equip slot", insertItem(t, f, weapon), codeCheck)

	shared := item{id: 2009, kind: "STACK", amount: 5, location: "ACCOUNT_WAREHOUSE", container: acctWh,
		ckind: "ACCOUNT_WAREHOUSE", slot: 0, ownerAcct: acctA, root: "shop:1"}
	wantOK(t, "stack in the account warehouse", insertItem(t, f, shared))
}

// Row-level shape of an instance: equipment is a single piece, stacks are
// positive, every instance points to its generating root event, and the
// test mark follows the source class.
func TestItemRowShape(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)

	two := bagItem(3001, 0)
	two.amount = 2
	wantCode(t, "equipment with amount 2", insertItem(t, f, two), codeCheck)

	empty := bagItem(3002, 0)
	empty.kind, empty.amount = "STACK", 0
	wantCode(t, "stack with amount 0", insertItem(t, f, empty), codeCheck)

	orphan := bagItem(3003, 0)
	orphan.root = ""
	wantCode(t, "instance without root event", insertItem(t, f, orphan), codeCheck)

	wantOK(t, "plain instance", insertItem(t, f, bagItem(3004, 1)))
	wantCode(t, "bound instance without bound owner",
		exec(t, f, `UPDATE items SET binding = 'CHARACTER' WHERE item_id = 3004`), codeCheck)
	wantCode(t, "negative version", exec(t, f, `UPDATE items SET version = -1 WHERE item_id = 3004`), codeCheck)

	mustExec(t, f, `UPDATE items SET source_class = 'TEST' WHERE item_id = 3004`)
	var marked bool
	if err := f.Pool.QueryRow(t.Context(), `SELECT test_marked FROM items WHERE item_id = 3004`).Scan(&marked); err != nil || !marked {
		t.Errorf("TEST source must be test-marked: %v %v", marked, err)
	}
	// ISS-407 (00058): test_marked is stored; a GM or TEST source keeps it
	// set whatever an UPDATE writes, and clearing any mark is refused
	// (schema_iss407_test.go).
	mustExec(t, f, `UPDATE items SET test_marked = false WHERE item_id = 3004`)
	if err := f.Pool.QueryRow(t.Context(), `SELECT test_marked FROM items WHERE item_id = 3004`).Scan(&marked); err != nil || !marked {
		t.Errorf("TEST source lost its mark: %v %v", marked, err)
	}
}
