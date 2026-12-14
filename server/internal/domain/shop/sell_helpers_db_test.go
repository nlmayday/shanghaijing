package shop_test

import (
	"context"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/domain/shop"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/persist/itemdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/lootdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/econ"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// Sale and buyback fixtures (P2-B11): equipment pieces put straight into
// the bag with their generation input and the vendor liability accrued at
// generation (ISS-292), and the sale and buyback commands.

// piece is one equipment instance of a test.
type piece struct {
	id          int64
	slot        int
	quality     string
	band        string
	liability   int64
	source      string // NATURAL by default
	entitlement bool   // tutorial gear (progression_entitlement)
	enhance     int
	setID       string
}

func basePiece(id int64, slot int, liability int64) piece {
	return piece{id: id, slot: slot, quality: "ling", band: "normal", liability: liability}
}

// equip creates the piece in its bag slot with an affix, then stores its
// vendor liability as the kill settlement does (lootdb.SetVendorLiability).
func (v *env) equip(t *testing.T, p piece) {
	t.Helper()
	ctx := context.Background()
	txn, err := v.f.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = txn.Rollback(ctx) }()
	src := p.source
	if src == "" {
		src = "NATURAL"
	}
	root := "drop:eq" + strconv.FormatInt(p.id, 10)
	op := &instance.Op{RequestID: "eq" + strconv.FormatInt(p.id, 10), RootEventID: root, BusinessType: "TEST_PUT",
		BusinessID: strconv.FormatInt(p.id, 10), ConfigHash: cfgHash, Character: char, Account: acct, Now: t0, IDs: v.ids}
	it := instance.Item{ID: p.id, Kind: instance.KindEquipment, TemplateID: "eq_weapon_lq", Amount: 1, Binding: instance.Unbound,
		Source: instance.Source{Class: src, MapID: "w01", Region: "qingqiu"}, RootEventID: root,
		Place: instance.InSlot(instance.LocBag, bag, "BAG", p.slot, char)}
	if p.entitlement {
		it.Binding, it.BoundOwnerID = instance.BoundToCharacter, char
	}
	eq := &instance.Equipment{ItemLevel: 10, Node: 1, SlotID: "weapon", QualityID: p.quality, AptitudeBandID: p.band,
		AptitudeMicro: 1000000, Affixes: []instance.Affix{{AffixID: "atk_flat", Tier: 1, Value: 7}}, BaseShare: 4500,
		SetID: p.setID, EnhanceLevel: p.enhance, ProgressionEntitlement: p.entitlement, RuleVersion: "gen-v1",
		SeedBranch: "RNG_GEN/1"}
	if _, err := instance.Create(ctx, itemdb.New(txn), op, it, eq); err != nil {
		t.Fatal(err)
	}
	if err := lootdb.SetVendorLiability(ctx, txn, p.id, p.liability); err != nil {
		t.Fatal(err)
	}
	if err := txn.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

// drain debits the wallet (a service fee elsewhere).
func (v *env) drain(t *testing.T, amount int64) {
	t.Helper()
	v.funds++
	ref := "drain" + strconv.Itoa(v.funds)
	if _, err := v.ledger.Post(context.Background(), wallet.Posting{WalletID: walletID, Direction: wallet.Debit,
		Amount: amount, BusinessType: "TEST_DRAIN", BusinessID: ref, Leg: "char:11:drain", Source: wallet.SourceSink,
		SinkSubclass: wallet.SinkServiceFee, RequestID: ref, RootEventID: ref}); err != nil {
		t.Fatal(err)
	}
}

func sell(req string, total int64, ids ...int64) *pb.AssetCommand {
	return sellAck(req, total, 0, ids...)
}

// sellAck is a sale whose player confirmed evicting ack buyback entries
// (ISS-306③).
func sellAck(req string, total int64, ack uint32, ids ...int64) *pb.AssetCommand {
	b := &pb.ShopSell{ExpectedTotal: total, NpcEntityId: 9, AcknowledgedEvictCount: ack}
	targets := make([]string, len(ids))
	for i, id := range ids {
		targets[i] = strconv.FormatInt(id, 10)
		b.Items = append(b.Items, &pb.ItemAmount{ItemId: targets[i], Amount: 1})
	}
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_SHOP_SELL, TargetIds: targets,
		Body: &pb.AssetCommand_ShopSell{ShopSell: b}}
}

func buyback(req, entry string, price int64) *pb.AssetCommand {
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_SHOP_BUYBACK,
		Body: &pb.AssetCommand_ShopBuyback{ShopBuyback: &pb.ShopBuyback{BuybackEntryId: entry, ExpectedPrice: price,
			NpcEntityId: 9, CurrencyId: stone}}}
}

func lock(req string, id int64) *pb.AssetCommand {
	s := strconv.FormatInt(id, 10)
	return &pb.AssetCommand{RequestId: req, Operation: pb.AssetOperation_ASSET_OPERATION_ITEM_LOCK, TargetIds: []string{s},
		Body: &pb.AssetCommand_ItemLock{ItemLock: &pb.ItemLock{ItemId: s}}}
}

// itemAt is an item's location and reference.
func (v *env) itemAt(t *testing.T, id int64) (loc string, ref int64) {
	t.Helper()
	var r *int64
	if err := v.f.Pool.QueryRow(context.Background(), `SELECT location, location_ref_id FROM items WHERE item_id = $1`, id).
		Scan(&loc, &r); err != nil {
		t.Fatal(err)
	}
	if r != nil {
		ref = *r
	}
	return loc, ref
}

// entry is one buyback_entries row.
type entry struct {
	id, item, price, liability, walletEntry int64
	state, reason                           string
	expires                                 time.Time
}

func (v *env) entries(t *testing.T) []entry {
	t.Helper()
	rows, err := v.f.Pool.Query(context.Background(), `SELECT buyback_entry_id, item_id, price, liability_settled,
		coalesce(sale_wallet_entry_id, 0), state, coalesce(close_reason, ''), expires_at
		FROM buyback_entries WHERE character_id = $1 ORDER BY fifo_seq`, char)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.id, &e.item, &e.price, &e.liability, &e.walletEntry, &e.state, &e.reason, &e.expires); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

func entryID(e entry) string { return strconv.FormatInt(e.id, 10) }

// itemEvents counts an instance's ledger rows (its history).
func (v *env) itemEvents(t *testing.T, id int64) int64 {
	t.Helper()
	return v.count(t, `SELECT count(*) FROM item_events WHERE item_id = $1`, id)
}

func (v *env) expirer(t *testing.T) *shop.Expirer {
	t.Helper()
	x, err := shop.NewExpirer(shop.ExpirerDeps{Pool: v.f.Pool, Clock: v.clk, IDs: v.ids, Events: v.events,
		ConfigHash: func() string { return cfgHash }, Batch: 10, Interval: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func (v *env) preview(t *testing.T, ids ...int64) *pb.ShopSellPreview {
	t.Helper()
	items := make([]*pb.ItemAmount, len(ids))
	for i, id := range ids {
		items[i] = &pb.ItemAmount{ItemId: strconv.FormatInt(id, 10), Amount: 1}
	}
	p, err := v.viewer.SellPreview(context.Background(), char, acct, items)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// formalVendorPrice is the vendor liability of a formal piece: slot
// weight, grade Q and realm through econ.VendorPrice (24 §7.1).
func formalVendorPrice(t *testing.T, slot, grade string, realm build.RealmID) int64 {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	data := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "data")
	reg, err := schema.Load(filepath.Join(data, "schema"))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := (&gamedata.Loader{Schemas: reg, Clock: clock.NewFake(t0)}).Load(filepath.Join(data, "config"))
	if err != nil {
		t.Fatal(err)
	}
	b := bind.Bind(snap)
	if b.Econ.Err != nil || b.Item.Err != nil {
		t.Fatal(b.Econ.Err, b.Item.Err)
	}
	var w num.BPS
	var q num.RatioFP
	for _, s := range b.Item.Params.Slots {
		if string(s.Slot) == slot {
			w = s.Weight
		}
	}
	for _, g := range b.Item.Params.Qualities {
		if string(g.Grade) == grade {
			q = g.Multiplier
		}
	}
	price, err := econ.VendorPrice(b.Econ.Params, w, q, realm)
	if err != nil {
		t.Fatal(err)
	}
	return price
}
