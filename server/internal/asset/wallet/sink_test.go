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
}
