package persist_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B09b schema (00038, ISS-308②): the breakthrough spends cultivation
// through a negative cultivation entry. A negative amount is only the
// BREAKTHROUGH business with source class SINK, base 0, and moves the
// in-node value by exactly its amount; SINK is never a grant.
func TestCultivationSpendConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	ins := func(id int64, business, class string, amount, base, before, after int64) error {
		return exec(t, f, `INSERT INTO cultivation_entries (entry_id, character_id, amount, offered_amount, base_amount,
			multipliers, before, after, node_before, node_after, business_type, business_id, leg, source_class,
			request_id, root_event_id, config_hash, created_at)
			VALUES ($1, $2, $3, $3, $4, '{}', $5, $6, 4, 5, $7, 'req-b', 'char:11:breakthrough', $8, 'req-b', 'b:1', 'c', $9)`,
			id, charA, amount, base, before, after, business, class, s03t0)
	}
	wantCode(t, "spend from a source class", ins(1, "BREAKTHROUGH", "NATURAL", -3500, 0, 3500, 0), codeCheck)
	wantCode(t, "spend by another business", ins(2, "KILL_SETTLEMENT", "SINK", -3500, 0, 3500, 0), codeCheck)
	wantCode(t, "spend with a base amount", ins(3, "BREAKTHROUGH", "SINK", -3500, 3500, 3500, 0), codeCheck)
	wantCode(t, "spend that does not add up", ins(4, "BREAKTHROUGH", "SINK", -3500, 0, 3500, 100), codeCheck)
	wantCode(t, "sink grant", ins(5, "BREAKTHROUGH", "SINK", 3500, 0, 0, 3500), codeCheck)
	wantCode(t, "zero amount", ins(6, "BREAKTHROUGH", "SINK", 0, 0, 3500, 3500), codeCheck)
	wantOK(t, "breakthrough spend", ins(7, "BREAKTHROUGH", "SINK", -3500, 0, 3500, 0))
	wantCode(t, "the same breakthrough twice", ins(8, "BREAKTHROUGH", "SINK", -3500, 0, 3500, 0), codeUnique)
}
