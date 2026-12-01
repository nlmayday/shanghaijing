// Package eligibility decides whether an asset may leave its owner through
// a player-to-player entry: market listing, market purchase, direct trade,
// mail attachment (P2-B17; DEC-2026-151①; AGENTS.md §4 last product red
// line). The call sites land with the market, trade and mail tasks (P5);
// this package only holds the judgement and its tests.
//
// Two independent conditions reject, each with its own reason so the client
// can tell them apart: the owner account carries the test mark
// (TEST_ACCOUNT), or the instance's source class is GM or TEST
// (TEST_ASSET). Either one is enough. Assets never change on rejection.
package eligibility

import (
	"context"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// Entry is a player-to-player transfer entry point.
type Entry uint8

// Entries. All four follow the same rule.
const (
	EntryUnspecified Entry = iota
	EntryMarketList
	EntryMarketBuy
	EntryTradeOffer
	EntryMailAttachment
)

// Reason is why a transfer is refused; ReasonNone allows it.
type Reason uint8

// Reasons.
const (
	ReasonNone Reason = iota
	ReasonTestAccount
	ReasonTestAsset
	ReasonUnknownEntry
	ReasonUnknownSource
)

var reasonCodes = map[Reason]pb.ErrorCode{
	ReasonTestAccount:   pb.ErrorCode_ERROR_CODE_TEST_ACCOUNT,
	ReasonTestAsset:     pb.ErrorCode_ERROR_CODE_TEST_ASSET,
	ReasonUnknownEntry:  pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
	ReasonUnknownSource: pb.ErrorCode_ERROR_CODE_INTERNAL,
}

// Code maps a reason to the player-facing error code; UNSPECIFIED when
// allowed.
func (r Reason) Code() pb.ErrorCode { return reasonCodes[r] }

// Instance is what the judgement needs about one asset.
type Instance struct {
	// OwnerIsTest comes from TestAccounts.IsTestAccount of the owner account.
	OwnerIsTest bool
	Source      pb.SourceClass
}

// Transfer judges one instance at one entry. It fails closed: an unknown
// entry or source class is refused. The owner's test mark is checked first,
// so a test account's instance reports TEST_ACCOUNT whatever its source.
func Transfer(e Entry, in Instance) Reason {
	if e < EntryMarketList || e > EntryMailAttachment {
		return ReasonUnknownEntry
	}
	if in.OwnerIsTest {
		return ReasonTestAccount
	}
	switch in.Source {
	case pb.SourceClass_SOURCE_CLASS_GM, pb.SourceClass_SOURCE_CLASS_TEST:
		return ReasonTestAsset
	case pb.SourceClass_SOURCE_CLASS_UNSPECIFIED:
		return ReasonUnknownSource
	}
	if _, known := pb.SourceClass_name[int32(in.Source)]; !known {
		return ReasonUnknownSource
	}
	return ReasonNone
}

// Counterparty judges the two accounts of a trade, purchase or mail: any
// test account on either side refuses, two test accounts included.
func Counterparty(aIsTest, bIsTest bool) Reason {
	if aIsTest || bIsTest {
		return ReasonTestAccount
	}
	return ReasonNone
}

// TestAccounts reads the account test mark. persist/accountdb implements
// it; it is the only way the mark is read (P2-B17).
type TestAccounts interface {
	IsTestAccount(ctx context.Context, accountID int64) (bool, error)
}
