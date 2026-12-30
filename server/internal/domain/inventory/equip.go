package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	platformid "github.com/nlmayday/shanghaijing/server/internal/platform/id"
	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// Equipping and unequipping (P2-B07; 07 §2, 15 §6.2, 05_technology/02 §3;
// docs/architecture/combat-and-items.md rule I2). Both are one move of the
// instance between a bag slot and an equip slot (the registered BAG ↔
// EQUIPPED edge), in the command's transaction under the character lock.
// The handlers live beside the bag commands because they share the bag's
// transaction tools (target parsing, locking, views, error mapping).
//
// Equip takes a piece from the bag only (a warehouse piece is withdrawn
// first) into an equip slot of its part: the named one, or the part's
// first free slot, or its first slot when all are taken. A piece already
// in that slot goes back to the bag slot the new piece left, in the same
// transaction (instance.SwapIn; 总指挥 2026-12-14, P2-B07 contract change),
// so a full bag does not refuse a replacement.
// Wearing changes no binding. The combat-state refusal (DEC-2026-054) is
// the map loop's precheck: the kernel never reads world state.
//
// The equipped container's version rises with every move in or out of it;
// it is the version of the world's equipment snapshot (rule I2: 装配版本号).

// EventEquipped is the BUSINESS event of an equip commit (06_data/03 §5).
const EventEquipped = "asset.instance.equipped"

// microPerBPS converts aptitude_micro (parts per million) to basis points.
const microPerBPS = 100

// equipKinds are the containers an equip change touches.
var equipKinds = []pb.ContainerKind{pb.ContainerKind_CONTAINER_KIND_BAG, pb.ContainerKind_CONTAINER_KIND_EQUIPPED}

// equipCodes are the refusals of ITEM_EQUIP and ITEM_UNEQUIP.
var equipCodes = []pb.ErrorCode{pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND, pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION,
	pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID, pb.ErrorCode_ERROR_CODE_BAG_FULL, pb.ErrorCode_ERROR_CODE_ASSET_TERMINAL,
	pb.ErrorCode_ERROR_CODE_EQUIP_REQUIREMENT_UNMET, pb.ErrorCode_ERROR_CODE_EQUIP_SLOT_MISMATCH}

// RegisterEquip adds ITEM_EQUIP and ITEM_UNEQUIP to reg. items are the item
// parameters (slots, templates, class restrictions); d.Store and d.Views
// default to the database as for Register.
func RegisterEquip(reg *tx.Registry, d Deps, items item.Params) error {
	if len(items.Slots) == 0 || len(items.Templates) == 0 {
		return errors.New("inventory: RegisterEquip needs the item slots and templates")
	}
	if d.Store == nil {
		d.Store = dbStore
	}
	if d.Views == nil {
		d.Views = dbViews
	}
	h := equipHandlers{handlers: handlers{d: d}, items: items}
	moved := []string{instance.EventMoved}
	for _, x := range []tx.Handler{
		{Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_EQUIP, Events: append(moved, EventEquipped), Codes: equipCodes, Run: h.equip},
		{Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_UNEQUIP, Events: moved, Codes: equipCodes, Run: h.unequip},
	} {
		x.Scope, x.Locks = tx.ScopeCharacter, bagLocks
		if err := reg.Register(x); err != nil {
			return err
		}
	}
	return nil
}

type equipHandlers struct {
	handlers
	items item.Params
}

// PieceInput is the rules/item input of a stored equipment instance
// (rule I1: only the generation input is stored).
func PieceInput(templateID string, id int64, e instance.Equipment) build.EquipmentInstance {
	affixes := make([]build.Affix, len(e.Affixes))
	for i, a := range e.Affixes {
		affixes[i] = build.Affix{AffixID: build.AffixID(a.AffixID), Tier: a.Tier, Value: a.Value}
	}
	return build.EquipmentInstance{TemplateID: build.TemplateID(templateID), ItemLevel: e.ItemLevel, Node: build.Node(e.Node),
		Slot: build.SlotID(e.SlotID), Grade: build.Grade(e.QualityID), Aptitude: num.BPS(e.AptitudeMicro / microPerBPS),
		Affixes: affixes, BaseShare: num.BPS(e.BaseShare), SetID: build.SetID(e.SetID), UniqueID: build.UniqueID(e.UniqueID),
		EnhanceLevel: e.EnhanceLevel, InstanceID: platformid.ID(id)}
}

// containerRow is a container read without its lock.
type containerRow = itemdb.ContainerRow

func (h equipHandlers) equip(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetItemEquip()
	if b == nil {
		return invalid()
	}
	return h.equipPiece(ctx, w, b.GetInstanceId(), b.GetEquipSlot())
}

// equipPiece puts the bag piece instance on, into the named equip slot or
// the one chooseSlot picks: ITEM_EQUIP's body, and GM_EQUIP_ITEM's payload
// (gmequip.go) after its test-account check.
func (h equipHandlers) equipPiece(ctx context.Context, w *tx.Work, instanceID, named string) (tx.Outcome, error) {
	c := h.begin(w)
	id, ok := c.target(instanceID)
	if !ok || len(w.Cmd.TargetIDs) != 1 {
		return invalid()
	}
	it, refused, err := c.lockOwned(ctx, id)
	if refused != nil || err != nil {
		return deref(refused), err
	}
	switch {
	case it.Kind != instance.KindEquipment:
		return reject(pb.ErrorCode_ERROR_CODE_EQUIP_SLOT_MISMATCH)
	case it.Place.Location != instance.LocBag:
		return reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	}
	if v, has := c.expected()[id]; has && v != it.Version {
		return c.fail(ctx, &instance.VersionError{Expected: v, Current: it}, equipKinds...)
	}
	eq, err := c.st.LoadEquipment(ctx, id)
	if err != nil {
		return c.fail(ctx, err)
	}
	if code, err := h.wearable(ctx, c, it.TemplateID, eq.ItemLevel); code != 0 || err != nil {
		return tx.Reject(code), err
	}
	slots, _ := item.EquipSlots(h.items, build.TemplateID(it.TemplateID))
	if named != "" && !slices.Contains(slots, named) {
		return reject(pb.ErrorCode_ERROR_CODE_EQUIP_SLOT_MISMATCH)
	}
	return h.wear(ctx, c, it, eq, slots, named)
}

// wearable checks the template against the wearer's class and node:
// EQUIP_SLOT_MISMATCH for a template the configuration does not know as
// equipment, EQUIP_REQUIREMENT_UNMET for a class or node refusal.
func (h equipHandlers) wearable(ctx context.Context, c *cmdCtx, template string, level int) (pb.ErrorCode, error) {
	class, node, err := c.st.Wearer(ctx, c.w.Cmd.Actor)
	if err != nil {
		return 0, err
	}
	err = item.WearCheck(h.items, build.TemplateID(template), level, build.ClassID(class), build.Node(node))
	switch {
	case err == nil:
		return 0, nil
	case errors.Is(err, item.ErrUnknown):
		return pb.ErrorCode_ERROR_CODE_EQUIP_SLOT_MISMATCH, nil
	case errors.Is(err, item.ErrWearClass), errors.Is(err, item.ErrWearNode), errors.Is(err, item.ErrBadInput):
		return pb.ErrorCode_ERROR_CODE_EQUIP_REQUIREMENT_UNMET, nil
	}
	return 0, err
}

// wear moves it into the chosen equip slot, the slot's piece back to the
// bag first.
func (h equipHandlers) wear(ctx context.Context, c *cmdCtx, it instance.Item, eq instance.Equipment, slots []string, named string) (tx.Outcome, error) {
	worn, _, wornRow, refused, err := h.containers(ctx, c)
	if refused != nil || err != nil {
		return deref(refused), err
	}
	slot := chooseSlot(slots, named, worn)
	var replaced instance.Item
	if occ, taken := worn[slot]; taken {
		// Replacing swaps in place (总指挥 2026-12-14, P2-B07 contract
		// change): the piece comes from a bag slot (equip only takes bag
		// pieces), so the occupant goes back to that very slot and a full
		// bag never refuses it. The character lock serializes every command
		// touching its worn pieces.
		if _, replaced, err = instance.SwapIn(ctx, c.st, c.op, it.ID, it.Version, occ.ID, occ.Version); err != nil {
			return c.fail(ctx, err, equipKinds...)
		}
	} else if _, err := instance.Move(ctx, c.st, c.op, it.ID, it.Version, instance.Equipped(wornRow.ID, slot, c.w.Cmd.Actor)); err != nil {
		return c.fail(ctx, err, equipKinds...)
	}
	ev, err := h.equippedEvent(ctx, c, it, eq, slot, replaced)
	if err != nil {
		return tx.Outcome{}, err
	}
	c.w.Emit(ev)
	return c.done(ctx, equipKinds...)
}

// containers reads the actor's worn pieces by equip slot, its bag and its
// equipped container.
func (h equipHandlers) containers(ctx context.Context, c *cmdCtx) (map[string]instance.Item, containerRow, containerRow, *tx.Outcome, error) {
	bagRow, bagFound, err := c.st.ContainerOf(ctx, c.w.Cmd.Actor, c.w.Cmd.Account, kindName(pb.ContainerKind_CONTAINER_KIND_BAG))
	if err != nil {
		return nil, bagRow, bagRow, nil, err
	}
	wornRow, wornFound, err := c.st.ContainerOf(ctx, c.w.Cmd.Actor, c.w.Cmd.Account, kindName(pb.ContainerKind_CONTAINER_KIND_EQUIPPED))
	if err != nil || !bagFound || !wornFound {
		out := notFound(bagFound && wornFound)
		return nil, bagRow, wornRow, &out, err
	}
	items, err := c.st.ItemsIn(ctx, wornRow.ID)
	if err != nil {
		return nil, bagRow, wornRow, nil, err
	}
	worn := make(map[string]instance.Item, len(items))
	for _, w := range items {
		worn[w.Place.EquipSlot] = w
	}
	return worn, bagRow, wornRow, nil, nil
}

// chooseSlot is the named slot, else the part's first free slot, else its
// first slot.
func chooseSlot(slots []string, named string, worn map[string]instance.Item) string {
	if named != "" {
		return named
	}
	for _, s := range slots {
		if _, taken := worn[s]; !taken {
			return s
		}
	}
	return slots[0]
}

func (h equipHandlers) unequip(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetItemUnequip()
	c := h.begin(w)
	if b == nil || b.GetEquipSlot() == "" || len(w.Cmd.TargetIDs) != 1 {
		return invalid()
	}
	worn, bagRow, _, refused, err := h.containers(ctx, c)
	if refused != nil || err != nil {
		return deref(refused), err
	}
	occ, ok := worn[b.GetEquipSlot()]
	if !ok {
		return reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	}
	if occ.ID != w.Cmd.TargetIDs[0] {
		return invalid()
	}
	it, refusedLock, err := c.lockOwned(ctx, occ.ID)
	if refusedLock != nil || err != nil {
		return deref(refusedLock), err
	}
	if v, has := c.expected()[it.ID]; has && v != it.Version {
		return c.fail(ctx, &instance.VersionError{Expected: v, Current: it}, equipKinds...)
	}
	free, err := c.freeSlots(ctx, bagRow)
	if err != nil {
		return tx.Outcome{}, err
	}
	to, code := bagTarget(free, b.ToSlot)
	if code != 0 {
		return reject(code)
	}
	if _, err := instance.Move(ctx, c.st, c.op, it.ID, it.Version, c.slotPlace(pb.ContainerKind_CONTAINER_KIND_BAG, bagRow.ID, to)); err != nil {
		return c.fail(ctx, err, equipKinds...)
	}
	return c.done(ctx, equipKinds...)
}

// bagTarget is the named bag slot when it is free (BAG_SLOT_INVALID
// otherwise), else the first free slot (BAG_FULL when none).
func bagTarget(free []int, named *uint32) (int, pb.ErrorCode) {
	if named != nil {
		if !slices.Contains(free, int(*named)) {
			return 0, pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID
		}
		return int(*named), 0
	}
	if len(free) == 0 {
		return 0, pb.ErrorCode_ERROR_CODE_BAG_FULL
	}
	return free[0], 0
}

// equippedEvent is asset.instance.equipped: the piece, the equip slot, the
// piece it replaced (empty when none) and a hash of the stat difference the
// change makes on the equipment sources (new piece minus replaced piece,
// both through rules/item).
func (h equipHandlers) equippedEvent(ctx context.Context, c *cmdCtx, it instance.Item, eq instance.Equipment, slot string,
	replaced instance.Item) (telemetry.Event, error) {
	delta, err := h.pieceStats(it.TemplateID, it.ID, eq, 1, nil)
	if err != nil {
		return telemetry.Event{}, err
	}
	replacedID := ""
	if replaced.ID != 0 {
		old, err := c.st.LoadEquipment(ctx, replaced.ID)
		if err != nil {
			return telemetry.Event{}, err
		}
		if delta, err = h.pieceStats(replaced.TemplateID, replaced.ID, old, -1, delta); err != nil {
			return telemetry.Event{}, err
		}
		replacedID = strconv.FormatInt(replaced.ID, 10)
	}
	return telemetry.Event{Name: EventEquipped, Class: telemetry.ClassBusiness, OccurredUnixMs: c.w.Now.UnixMilli(),
		Character: c.w.Cmd.Actor, Account: c.w.Cmd.Account, RequestID: c.w.Cmd.RequestID, TestMarked: it.TestMarked(),
		RootEventID: c.w.RootEventID, Fields: []telemetry.Field{
			telemetry.String("instance_id", strconv.FormatInt(it.ID, 10)), telemetry.String("slot", slot),
			telemetry.String("replaced_id", replacedID), telemetry.String("stat_delta_hash", deltaHash(delta))}}, nil
}

// pieceStats adds sign × a piece's stat sources (rules/item, no
// enhancement bonus in P2) into into, by stat.
func (h equipHandlers) pieceStats(template string, id int64, eq instance.Equipment, sign int64, into map[attr.StatID]int64) (map[attr.StatID]int64, error) {
	src, err := item.InstanceSources(h.items, PieceInput(template, id, eq), 0)
	if err != nil {
		return nil, fmt.Errorf("inventory: sources of %d: %w", id, err)
	}
	if into == nil {
		into = map[attr.StatID]int64{}
	}
	for _, s := range src {
		into[s.Stat] += sign * s.Raw
	}
	return into, nil
}

// deltaHash is the first 16 hex digits of sha256 over the non-zero
// "stat=value" pairs in stat order.
func deltaHash(d map[attr.StatID]int64) string {
	keys := make([]string, 0, len(d))
	for k, v := range d {
		if v != 0 {
			keys = append(keys, fmt.Sprintf("%s=%d", k, v))
		}
	}
	slices.Sort(keys)
	sum := sha256.Sum256([]byte(strings.Join(keys, ";")))
	return hex.EncodeToString(sum[:8])
}
