package eligibility

import (
	"fmt"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

var entries = []Entry{EntryMarketList, EntryMarketBuy, EntryTradeOffer, EntryMailAttachment}

// P2-B17 rule table: account test mark (true, false) × instance source
// (natural, GM, TEST) × entry (market list, market buy, trade offer, mail
// attachment). Only "not a test account × not a test source" passes; a test
// account wins over a test source so the reason is TEST_ACCOUNT whenever the
// owner is a test account.
func TestTransferRuleTable(t *testing.T) {
	sources := []pb.SourceClass{pb.SourceClass_SOURCE_CLASS_NATURAL, pb.SourceClass_SOURCE_CLASS_GM, pb.SourceClass_SOURCE_CLASS_TEST}
	for _, isTest := range []bool{true, false} {
		for _, src := range sources {
			for _, e := range entries {
				want := ReasonNone
				switch {
				case isTest:
					want = ReasonTestAccount
				case src != pb.SourceClass_SOURCE_CLASS_NATURAL:
					want = ReasonTestAsset
				}
				name := fmt.Sprintf("test=%v/%s/entry%d", isTest, src, e)
				if got := Transfer(e, Instance{OwnerIsTest: isTest, Source: src}); got != want {
					t.Errorf("%s: %v, want %v", name, got, want)
				}
			}
		}
	}
}

// Every formal source class other than GM and TEST passes; an unknown entry
// or an unspecified or unknown source class is refused, never let through.
func TestTransferFailsClosed(t *testing.T) {
	for v, name := range pb.SourceClass_name {
		src := pb.SourceClass(v)
		got := Transfer(EntryMarketList, Instance{Source: src})
		switch src {
		case pb.SourceClass_SOURCE_CLASS_UNSPECIFIED:
			if got != ReasonUnknownSource {
				t.Errorf("%s: %v, want unknown source", name, got)
			}
		case pb.SourceClass_SOURCE_CLASS_GM, pb.SourceClass_SOURCE_CLASS_TEST:
			if got != ReasonTestAsset {
				t.Errorf("%s: %v, want test asset", name, got)
			}
		default:
			if got != ReasonNone {
				t.Errorf("%s: %v, want allowed", name, got)
			}
		}
	}
	if got := Transfer(EntryMarketList, Instance{Source: pb.SourceClass(99)}); got != ReasonUnknownSource {
		t.Errorf("unknown source value: %v", got)
	}
	if got := Transfer(EntryUnspecified, Instance{Source: pb.SourceClass_SOURCE_CLASS_NATURAL}); got != ReasonUnknownEntry {
		t.Errorf("unspecified entry: %v", got)
	}
	if got := Transfer(Entry(42), Instance{Source: pb.SourceClass_SOURCE_CLASS_NATURAL}); got != ReasonUnknownEntry {
		t.Errorf("unknown entry: %v", got)
	}
}

// Market, trade and mail refuse any test account on either side, including
// two test accounts with each other.
func TestCounterparty(t *testing.T) {
	cases := []struct {
		a, b bool
		want Reason
	}{
		{false, false, ReasonNone},
		{true, false, ReasonTestAccount},
		{false, true, ReasonTestAccount},
		{true, true, ReasonTestAccount},
	}
	for _, c := range cases {
		if got := Counterparty(c.a, c.b); got != c.want {
			t.Errorf("a=%v b=%v: %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// TEST_ACCOUNT and TEST_ASSET are distinct codes; allowed has no code.
func TestReasonCodes(t *testing.T) {
	want := map[Reason]pb.ErrorCode{
		ReasonNone:          pb.ErrorCode_ERROR_CODE_UNSPECIFIED,
		ReasonTestAccount:   pb.ErrorCode_ERROR_CODE_TEST_ACCOUNT,
		ReasonTestAsset:     pb.ErrorCode_ERROR_CODE_TEST_ASSET,
		ReasonUnknownEntry:  pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		ReasonUnknownSource: pb.ErrorCode_ERROR_CODE_INTERNAL,
	}
	for r, code := range want {
		if got := r.Code(); got != code {
			t.Errorf("reason %d: %v, want %v", r, got, code)
		}
	}
}
