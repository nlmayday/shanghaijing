package wallet

import (
	"errors"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// fieldOf is an event's string field.
func fieldOf(ev telemetry.Event, key string) (string, bool) {
	for _, f := range ev.Fields {
		if f.Key == key {
			return f.Str, true
		}
	}
	return "", false
}

func salePosting() Posting {
	p := goodPosting()
	p.Direction, p.BusinessType, p.Source, p.Origin = Credit, "SHOP_SELL", SourceVendorSale, "NATURAL"
	return p
}

// ISS-306①: proceeds of a sale to an NPC are the class VENDOR_SALE and
// carry the sold instance's own source class (Origin), so they can be read
// apart (出售变现) and still be counted into the instance's account (普通怪
// 600r). Only VENDOR_SALE carries an origin; VENDOR_SALE is a credit.
func TestVendorSalePosting(t *testing.T) {
	if err := salePosting().Validate(); err != nil {
		t.Fatalf("vendor sale rejected: %v", err)
	}
	if !SourceVendorSale.Valid() || SourceVendorSale.TestMarked() {
		t.Errorf("VENDOR_SALE: valid %v, test-marked %v", SourceVendorSale.Valid(), SourceVendorSale.TestMarked())
	}
	cases := map[string]func(*Posting){
		"sale without origin":    func(p *Posting) { p.Origin = "" },
		"sale debit":             func(p *Posting) { p.Direction = Debit },
		"origin on natural loot": func(p *Posting) { p.Source = SourceNatural },
		"origin is a sale":       func(p *Posting) { p.Origin = string(SourceVendorSale) },
	}
	for name, mutate := range cases {
		p := salePosting()
		mutate(&p)
		if err := p.Validate(); !errors.Is(err, ErrVendorSaleClass) {
			t.Errorf("%s: got %v, want ErrVendorSaleClass", name, err)
		}
	}
}

// The buyback reverses the sale entry in its own class with its origin
// (no new output, no sink), and only a VENDOR_SALE entry is reversed as
// VENDOR_SALE.
func TestVendorSaleReversalKeepsClassAndOrigin(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	w := f.open(t, mLiveCh)
	sale := mp(w.ID, Credit, 7, "sale")
	sale.Source, sale.Origin = SourceVendorSale, "STARTER"
	orig, err := f.l.Post(ctx, sale)
	if err != nil {
		t.Fatal(err)
	}
	if orig[0].Source != SourceVendorSale || orig[0].Origin != "STARTER" {
		t.Fatalf("sale entry %+v", orig[0].Entry)
	}
	if _, err := f.l.Reverse(ctx, Reversal{EntryID: orig[0].ID, Source: SourceNatural, RequestID: "b0",
		RootEventID: "b0"}); !errors.Is(err, ErrVendorSaleClass) {
		t.Errorf("VENDOR_SALE reversed as NATURAL: got %v, want ErrVendorSaleClass", err)
	}
	rev, err := f.l.Reverse(ctx, Reversal{EntryID: orig[0].ID, Source: SourceVendorSale, RequestID: "b1", RootEventID: "b1"})
	if err != nil {
		t.Fatal(err)
	}
	if rev.Direction != Debit || rev.Source != SourceVendorSale || rev.Origin != "STARTER" ||
		rev.ReversesEntryID != orig[0].ID || rev.Amount != 7 || rev.BalanceAfter != 0 {
		t.Errorf("VENDOR_SALE reversal = %+v", rev.Entry)
	}
	if f, ok := fieldOf(entryEvent(rev), "origin_source_class"); !ok || f != "STARTER" {
		t.Errorf("event origin_source_class %q (%v)", f, ok)
	}
	fund := mp(w.ID, Credit, 3, "fund")
	got, err := f.l.Post(ctx, fund)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.l.Reverse(ctx, Reversal{EntryID: got[0].ID, Source: SourceVendorSale, RequestID: "b2",
		RootEventID: "b2"}); !errors.Is(err, ErrVendorSaleClass) {
		t.Errorf("STORE credit reversed as VENDOR_SALE: got %v, want ErrVendorSaleClass", err)
	}
	if _, ok := fieldOf(entryEvent(got[0]), "origin_source_class"); ok {
		t.Error("origin_source_class on a non-sale entry event")
	}
}
