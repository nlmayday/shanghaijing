package persist_test

import (
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B11 schema (00035): NPC buyback entries.

func insertBuyback(t *testing.T, f *persisttest.Fixture, entry, item, seq int64, sale string, price int64, walletEntry any) error {
	t.Helper()
	return exec(t, f, `INSERT INTO buyback_entries (buyback_entry_id, character_id, item_id, fifo_seq, state, price,
		liability_settled, currency_id, sale_request_id, sale_wallet_entry_id, sold_at, expires_at)
		VALUES ($1, $2, $3, $4, 'BUYBACK_AVAILABLE', $5, $5, 'spirit_stone', $6, $7, $8, $9)`,
		entry, charA, item, seq, price, sale, walletEntry, s03t0, s03t0.Add(24*time.Hour))
}

// buyback_entries (00035): one entry per sale request and item, one live
// entry per item, FIFO sequence unique per character, a priced entry names
// its sale credit, closed entries are frozen and nothing is deleted.
func TestBuybackEntriesConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	seedWallet(t, f, 0)
	mustExec(t, f, `INSERT INTO wallet_entries (entry_id, wallet_id, currency_id, direction, amount, balance_before,
		balance_after, business_type, business_id, leg, source_class, request_id, root_event_id, config_hash, created_at)
		VALUES (9001, $1, 'spirit_stone', 'CREDIT', 2, 0, 2, 'SHOP_SELL', 's1', 'item:8001', 'NATURAL', 's1', 's1', 'h', $2)`,
		walletA, s03t0)
	for _, id := range []int64{8001, 8002} {
		wantOK(t, "item", insertItem(t, f, bagItem(id, int(id-8001))))
	}
	wantOK(t, "entry", insertBuyback(t, f, 1, 8001, 1, "s1", 2, int64(9001)))
	wantCode(t, "same sale and item again", insertBuyback(t, f, 2, 8001, 2, "s1", 2, int64(9001)), codeUnique)
	wantCode(t, "second live entry of the item", insertBuyback(t, f, 2, 8001, 2, "s2", 2, int64(9001)), codeUnique)
	wantCode(t, "same FIFO sequence", insertBuyback(t, f, 2, 8002, 1, "s2", 0, nil), codeUnique)
	wantCode(t, "priced without its credit", insertBuyback(t, f, 2, 8002, 2, "s2", 2, nil), codeCheck)
	wantCode(t, "negative price", insertBuyback(t, f, 2, 8002, 2, "s2", -1, nil), codeCheck)
	wantOK(t, "free entry (tutorial gear)", insertBuyback(t, f, 2, 8002, 2, "s2", 0, nil))
	wantCode(t, "bought back without its request", exec(t, f, `UPDATE buyback_entries SET state = 'BOUGHT_BACK',
		close_reason = 'BOUGHT_BACK', closed_at = $1 WHERE buyback_entry_id = 1`, s03t0), codeCheck)
	wantCode(t, "salvaged without reason", exec(t, f, `UPDATE buyback_entries SET state = 'EXPIRED_SALVAGED',
		closed_at = $1 WHERE buyback_entry_id = 2`, s03t0), codeCheck)
	wantCode(t, "price changed", exec(t, f, `UPDATE buyback_entries SET price = 1 WHERE buyback_entry_id = 2`), codeRestrict)
	wantOK(t, "bought back", exec(t, f, `UPDATE buyback_entries SET state = 'BOUGHT_BACK', close_reason = 'BOUGHT_BACK',
		buyback_request_id = 'b1', closed_at = $1 WHERE buyback_entry_id = 1`, s03t0))
	wantOK(t, "evicted", exec(t, f, `UPDATE buyback_entries SET state = 'EXPIRED_SALVAGED', close_reason = 'EVICTED',
		closed_at = $1 WHERE buyback_entry_id = 2`, s03t0))
	wantCode(t, "closed entry is frozen", exec(t, f, `UPDATE buyback_entries SET state = 'BUYBACK_AVAILABLE',
		close_reason = NULL, buyback_request_id = NULL, closed_at = NULL WHERE buyback_entry_id = 1`), codeRestrict)
	wantOK(t, "item sold again after buyback", insertBuyback(t, f, 3, 8001, 3, "s3", 2, int64(9001)))
	wantCode(t, "entries are not deleted", exec(t, f, `DELETE FROM buyback_entries WHERE buyback_entry_id = 2`), codeRestrict)
}
