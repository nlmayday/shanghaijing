package wallet

import (
	"errors"
	"testing"
)

func feePosting() Posting {
	p := goodPosting()
	p.Direction, p.BusinessType, p.Source, p.SinkSubclass = Debit, "TELEPORT", SourceSink, SinkServiceFee
	return p
}

// ISS-280③: consumption is the destination class SINK with a subclass;
// an NPC service fee (teleport now) is SINK / SERVICE_FEE.
func TestSinkPosting(t *testing.T) {
	if err := feePosting().Validate(); err != nil {
		t.Fatalf("service fee rejected: %v", err)
	}
	if !SourceSink.Valid() || SourceSink.TestMarked() {
		t.Errorf("SINK: valid %v, test-marked %v", SourceSink.Valid(), SourceSink.TestMarked())
	}
	cases := map[string]func(*Posting){
		"sink without subclass":     func(p *Posting) { p.SinkSubclass = "" },
		"unknown subclass":          func(p *Posting) { p.SinkSubclass = "TIP" },
		"sink credit":               func(p *Posting) { p.Direction = Credit },
		"subclass on natural entry": func(p *Posting) { p.Source = SourceNatural },
	}
	for name, mutate := range cases {
		p := feePosting()
		mutate(&p)
		if err := p.Validate(); !errors.Is(err, ErrSinkClass) {
			t.Errorf("%s: got %v, want ErrSinkClass", name, err)
		}
	}
	// ISS-300①: an NPC shop purchase is SINK with its own subclass NPC_SHOP.
	shop := feePosting()
	shop.SinkSubclass = SinkNPCShop
	if err := shop.Validate(); err != nil || !SinkNPCShop.Valid() {
		t.Errorf("NPC_SHOP purchase rejected: %v", err)
	}
}

// ISS-300①: the reversal of a SINK entry stays in the same class and
// subclass (a SINK credit, which only a reversal may be: no new output),
// references the original entry, and cannot change to another class;
// another class cannot be reversed into SINK.
func TestSinkReversalKeepsClass(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	w := f.open(t, mLiveCh)
	if _, err := f.l.Post(ctx, mp(w.ID, Credit, 10, "fund")); err != nil {
		t.Fatal(err)
	}
	buy := mp(w.ID, Debit, 4, "buy")
	buy.Source, buy.SinkSubclass = SourceSink, SinkNPCShop
	orig, err := f.l.Post(ctx, buy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.l.Reverse(ctx, Reversal{EntryID: orig[0].ID, Source: SourceStore, RequestID: "u0",
		RootEventID: "u0"}); !errors.Is(err, ErrSinkClass) {
		t.Errorf("SINK reversed as STORE: got %v, want ErrSinkClass", err)
	}
	rev, err := f.l.Reverse(ctx, Reversal{EntryID: orig[0].ID, Source: SourceSink, RequestID: "u1", RootEventID: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	if rev.Direction != Credit || rev.Source != SourceSink || rev.SinkSubclass != SinkNPCShop ||
		rev.ReversesEntryID != orig[0].ID || rev.Amount != 4 || rev.BalanceAfter != 10 || rev.RequestID != "u1" {
		t.Errorf("SINK reversal = %+v", rev.Entry)
	}
	fund, _ := f.l.Entries(ctx, w.ID)
	if _, err := f.l.Reverse(ctx, Reversal{EntryID: fund[0].ID, Source: SourceSink, RequestID: "u2",
		RootEventID: "u2"}); !errors.Is(err, ErrSinkClass) {
		t.Errorf("STORE credit reversed as SINK: got %v, want ErrSinkClass", err)
	}
}
