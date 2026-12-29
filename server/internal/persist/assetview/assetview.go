// Package assetview reads a character's read-only asset view from
// PostgreSQL (P2-B04; 05_technology/02 §1.1: a map loop never takes another
// loop's memory as a view, it reloads from the database). The map loop adds
// its pending marks and reservations on top (world/assets).
//
// Produced kinds: CONTAINERS (the five containers, an absent one listed
// with capacity 0 until P2-B05 creates it, with every slot's stack or
// instance, equipment instances with their generation inputs) and WALLETS
// (the wallet rows that exist). Configuration-derived fields (name keys,
// categories, store blocks, capacity breakdown) are filled where the view
// is answered (commitpool Deps.Decorate, domain/inventory Catalog); display
// stats by P2-B07; BUYBACK,
// PENDING_CLAIMS and SETTINGS by P2-B10, P2-B06 and P2-B16.
package assetview

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Reader reads views over a pool, each in one read-only repeatable-read
// transaction (one consistent snapshot).
type Reader struct{ pool *pgxpool.Pool }

// New returns a Reader over pool.
func New(pool *pgxpool.Pool) *Reader { return &Reader{pool: pool} }

// containerKinds are the five containers a CONTAINERS view always lists.
var containerKinds = []pb.ContainerKind{pb.ContainerKind_CONTAINER_KIND_BAG, pb.ContainerKind_CONTAINER_KIND_QUEST_BAG,
	pb.ContainerKind_CONTAINER_KIND_EQUIPPED, pb.ContainerKind_CONTAINER_KIND_CHAR_WAREHOUSE,
	pb.ContainerKind_CONTAINER_KIND_ACCOUNT_WAREHOUSE}

// ReadView reads the requested kinds (empty: every kind this reader
// produces) of character's view; account owns the account warehouse and
// account wallets.
func (r *Reader) ReadView(ctx context.Context, character, account int64, kinds []pb.AssetViewKind) (*pb.AssetViewSync, error) {
	want := func(k pb.AssetViewKind) bool { return len(kinds) == 0 || slices.Contains(kinds, k) }
	v := &pb.AssetViewSync{Full: true}
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if want(pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS) {
			if err := readContainers(ctx, tx, character, account, v); err != nil {
				return err
			}
			v.KindsIncluded = append(v.KindsIncluded, pb.AssetViewKind_ASSET_VIEW_KIND_CONTAINERS)
		}
		if want(pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS) {
			if err := readWallets(ctx, tx, character, account, v); err != nil {
				return err
			}
			v.KindsIncluded = append(v.KindsIncluded, pb.AssetViewKind_ASSET_VIEW_KIND_WALLETS)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("assetview: character %d: %w", character, err)
	}
	return v, nil
}

// Querier is the part of a transaction the readers use; asset command
// handlers pass the executor's transaction (asset/tx.Querier).
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Containers reads the given container kinds of the character (account
// warehouse: of the account) with their items inside the caller's
// transaction, as an incremental view (full = false): the views a bag
// command returns after its change (P2-B05).
func Containers(ctx context.Context, q Querier, character, account int64, kinds []pb.ContainerKind) (*pb.AssetViewSync, error) {
	v := &pb.AssetViewSync{}
	if err := readContainersOf(ctx, q, character, account, kinds, v); err != nil {
		return nil, fmt.Errorf("assetview: character %d: %w", character, err)
	}
	return v, nil
}

// Wallets reads the character's and its account's wallets inside the
// caller's transaction, as an incremental view: what a debiting command
// returns after its change (P2-B12 teleport fee).
func Wallets(ctx context.Context, q Querier, character, account int64) (*pb.AssetViewSync, error) {
	v := &pb.AssetViewSync{}
	if err := readWallets(ctx, q, character, account, v); err != nil {
		return nil, fmt.Errorf("assetview: character %d: %w", character, err)
	}
	return v, nil
}

func readContainers(ctx context.Context, tx Querier, character, account int64, v *pb.AssetViewSync) error {
	return readContainersOf(ctx, tx, character, account, containerKinds, v)
}

func readContainersOf(ctx context.Context, tx Querier, character, account int64, kinds []pb.ContainerKind, v *pb.AssetViewSync) error {
	rows, err := tx.Query(ctx, `SELECT container_id, kind, capacity, version FROM containers
		WHERE owner_character_id = $1 OR owner_account_id = $2 ORDER BY container_id`, character, account)
	if err != nil {
		return fmt.Errorf("containers: %w", err)
	}
	defer rows.Close()
	byKind := map[pb.ContainerKind]*pb.ContainerView{}
	var ids []int64
	for rows.Next() {
		var id, version int64
		var kind string
		var capacity int32
		if err := rows.Scan(&id, &kind, &capacity, &version); err != nil {
			return fmt.Errorf("containers: %w", err)
		}
		k := pb.ContainerKind(pb.ContainerKind_value["CONTAINER_KIND_"+kind])
		if !slices.Contains(kinds, k) {
			continue
		}
		byKind[k] = &pb.ContainerView{Kind: k, ContainerId: strconv.FormatInt(id, 10), Capacity: uint32(capacity), Version: uint64(version)}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("containers: %w", err)
	}
	for _, k := range kinds {
		c := byKind[k]
		if c == nil {
			c = &pb.ContainerView{Kind: k}
			byKind[k] = c
		}
		v.Containers = append(v.Containers, c)
	}
	return readItems(ctx, tx, ids, byKind, v)
}

func readItems(ctx context.Context, tx Querier, ids []int64, byKind map[pb.ContainerKind]*pb.ContainerView, v *pb.AssetViewSync) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT i.item_id, i.kind, i.template_id, i.amount, i.binding, i.source_class, i.test_marked,
		i.expires_at, i.version, i.location, i.container_kind, i.slot, i.equip_slot, i.locked, i.created_at, i.source_region,
		i.source_event_id, i.source_monster_template_id, i.source_map_id, i.acquired_at, `+equipmentColumns+`
		FROM items i LEFT JOIN equipment_instances e ON e.item_id = i.item_id
		WHERE i.container_id = ANY($1) ORDER BY i.container_id, i.slot NULLS LAST, i.equip_slot, i.item_id`, ids)
	if err != nil {
		return fmt.Errorf("items: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var it itemRow
		if err := it.scan(rows); err != nil {
			return fmt.Errorf("items: %w", err)
		}
		if err := it.place(byKind[pb.ContainerKind(pb.ContainerKind_value["CONTAINER_KIND_"+it.containerKind])], v); err != nil {
			return fmt.Errorf("items: %w", err)
		}
	}
	return rows.Err()
}

// ItemsByID reads the given items wherever they are (the buyback escrow,
// P2-B11) as instance and stack views, without container slots.
func ItemsByID(ctx context.Context, tx Querier, ids []int64) (*pb.AssetViewSync, error) {
	v := &pb.AssetViewSync{}
	if len(ids) == 0 {
		return v, nil
	}
	rows, err := tx.Query(ctx, `SELECT i.item_id, i.kind, i.template_id, i.amount, i.binding, i.source_class, i.test_marked,
		i.expires_at, i.version, i.location, coalesce(i.container_kind, ''), i.slot, i.equip_slot, i.locked, i.created_at,
		i.source_region, i.source_event_id, i.source_monster_template_id, i.source_map_id, i.acquired_at, `+equipmentColumns+`
		FROM items i LEFT JOIN equipment_instances e ON e.item_id = i.item_id
		WHERE i.item_id = ANY($1) ORDER BY i.item_id`, ids)
	if err != nil {
		return nil, fmt.Errorf("items by id: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var it itemRow
		if err := it.scan(rows); err != nil {
			return nil, fmt.Errorf("items by id: %w", err)
		}
		if err := it.place(nil, v); err != nil {
			return nil, fmt.Errorf("items by id: %w", err)
		}
	}
	return v, rows.Err()
}

func readWallets(ctx context.Context, tx Querier, character, account int64, v *pb.AssetViewSync) error {
	rows, err := tx.Query(ctx, `SELECT currency_id, balance, version FROM wallets
		WHERE owner_character_id = $1 OR owner_account_id = $2 ORDER BY currency_id, wallet_id`, character, account)
	if err != nil {
		return fmt.Errorf("wallets: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		w := &pb.WalletView{}
		var version int64
		if err := rows.Scan(&w.CurrencyId, &w.Balance, &version); err != nil {
			return fmt.Errorf("wallets: %w", err)
		}
		w.Version = uint64(version)
		v.Wallets = append(v.Wallets, w)
	}
	return rows.Err()
}

// itemRow is one items row of a view.
type itemRow struct {
	id, amount, version                  int64
	kind, template, binding, source      string
	location, containerKind              string
	testMarked, locked                   bool
	expires, acquired                    *time.Time
	created                              time.Time
	slot                                 *int32
	equipSlot, region, event, mob, mapID *string
	eq                                   equipmentRow
}

func (it *itemRow) scan(rows pgx.Rows) error {
	return rows.Scan(append([]any{&it.id, &it.kind, &it.template, &it.amount, &it.binding, &it.source, &it.testMarked,
		&it.expires, &it.version, &it.location, &it.containerKind, &it.slot, &it.equipSlot, &it.locked, &it.created,
		&it.region, &it.event, &it.mob, &it.mapID, &it.acquired}, it.eq.targets()...)...)
}

// place adds the row to its container's slots and to the stacks or items.
func (it *itemRow) place(c *pb.ContainerView, v *pb.AssetViewSync) error {
	id := strconv.FormatInt(it.id, 10)
	if c != nil {
		s := &pb.ContainerSlot{ItemId: id, EquipSlot: str(it.equipSlot)}
		if it.slot != nil {
			s.Slot = uint32(*it.slot)
		}
		c.Slots = append(c.Slots, s)
	}
	binding := pb.Binding(pb.Binding_value["BINDING_"+it.binding])
	source := pb.SourceClass(pb.SourceClass_value["SOURCE_CLASS_"+it.source])
	loc := pb.ItemLocation(pb.ItemLocation_value["ITEM_LOCATION_"+it.location])
	if it.kind == "STACK" {
		st := &pb.StackView{StackId: id, TemplateId: it.template, Amount: it.amount, Binding: binding, SourceClass: source,
			Version: uint64(it.version), Location: loc, TestMarked: it.testMarked, Locked: it.locked}
		if it.expires != nil {
			st.ExpiresAtUnixMs = it.expires.UnixMilli()
		}
		v.Stacks = append(v.Stacks, st)
		return nil
	}
	iv := &pb.ItemInstanceView{InstanceId: id, TemplateId: it.template, Binding: binding, SourceClass: source,
		SourceRegion: str(it.region), SourceEventId: str(it.event), SourceMonsterTemplateId: str(it.mob), SourceMapId: str(it.mapID),
		CreatedAtUnixMs: it.created.UnixMilli(), Locked: it.locked, Version: uint64(it.version), TestMarked: it.testMarked,
		Location: loc}
	if it.acquired != nil {
		iv.AcquiredAtUnixMs = it.acquired.UnixMilli()
	}
	v.Items = append(v.Items, iv)
	return it.eq.apply(iv)
}

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
