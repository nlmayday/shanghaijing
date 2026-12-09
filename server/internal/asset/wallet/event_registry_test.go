package wallet

import (
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// wallet.entry.posted（06_data/03 §6）在 events.yaml 登记：P2-B02 起 entryEvent 实际发出的
// 字段名与类型都已登记，角色钱包与账号钱包的分录都通过登记校验（主体是账号，两者都带），
// 登记类型是 BUSINESS，正式 sink 不拒收、不丢弃。
func TestEntryPostedRegistered(t *testing.T) {
	r, err := telemetry.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	base := Entry{ID: 1, WalletID: 2, Currency: "spirit_stone", Direction: Credit, Amount: 30, BalanceBefore: 70,
		BalanceAfter: 100, BusinessType: "GM_GRANT", BusinessID: "g1", Leg: "char:7", Source: SourceGM,
		RequestID: "g1", RootEventID: "gm:g1", ConfigHash: "h", CreatedAt: at}
	for name, p := range map[string]Posted{
		"character": {Entry: base, OwnerKind: OwnerCharacter, OwnerID: 7, AccountID: 5, MapID: "w01"},
		"account":   {Entry: base, OwnerKind: OwnerAccount, OwnerID: 5, AccountID: 5},
		// P2-B12 的消耗分录：去向分类 SINK、扣款。
		"sink": {Entry: sinkEntry(base), OwnerKind: OwnerCharacter, OwnerID: 7, AccountID: 5, MapID: "w01"},
	} {
		ev := entryEvent(p)
		if err := r.Validate(&ev); err != nil {
			t.Errorf("%s wallet: %v", name, err)
		}
	}
	if spec, ok := r.Lookup(EventEntryPosted); !ok || spec.Class != telemetry.ClassBusiness {
		t.Errorf("%s not registered as BUSINESS", EventEntryPosted)
	}
}

func sinkEntry(e Entry) Entry {
	e.Direction, e.Source, e.BusinessType, e.BalanceBefore, e.BalanceAfter = Debit, SourceSink, "TELEPORT", 100, 70
	return e
}
