package persist_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// P2-B09c (总指挥 2026-12-15): a grant's amount is what reached the
// character; offered_amount is what the grant offered before a boundary
// or the last node cut it. A grant offers something and never less than
// it posts (a fully capped grant posts 0); a spend offers exactly its own
// (negative) amount.

const (
	codeNotNull      = "23502" // not_null_violation
	offeredMigration = "_cultivation_entries_offered.sql"
)

func TestCultivationOfferedConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	grant := func(id, amount int64, offered any) error {
		return exec(t, f, `INSERT INTO cultivation_entries (entry_id, character_id, amount, offered_amount, base_amount,
			multipliers, before, after, node_before, node_after, business_type, business_id, leg, source_class,
			request_id, root_event_id, config_hash, created_at)
			VALUES ($1, $2, $3, $4, 50, '{}', $5, 3500, 4, 4, 'KILL_SETTLEMENT', $6, 'char:11:kill',
			'NATURAL', 'drop:7', 'drop:7', 'c', $7)`, id, charA, amount, offered, 3500-amount, fmt.Sprint(id), s03t0)
	}
	spend := func(id, amount int64, offered any) error {
		return exec(t, f, `INSERT INTO cultivation_entries (entry_id, character_id, amount, offered_amount, base_amount,
			multipliers, before, after, node_before, node_after, business_type, business_id, leg, source_class,
			request_id, root_event_id, config_hash, created_at)
			VALUES ($1, $2, $3, $4, 0, '{}', $5, 0, 4, 5, 'BREAKTHROUGH', $6, 'char:11:breakthrough',
			'SINK', 'b', 'b', 'c', $7)`, id, charA, amount, offered, -amount, fmt.Sprint(id), s03t0)
	}
	wantCode(t, "grant without offered_amount", grant(1, 10, nil), codeNotNull)
	wantCode(t, "grant offering less than it posts", grant(2, 10, int64(9)), codeCheck)
	wantCode(t, "grant offering nothing", grant(3, 0, int64(0)), codeCheck)
	wantCode(t, "grant with a negative offer", grant(4, 0, int64(-5)), codeCheck)
	wantOK(t, "uncapped grant", grant(5, 10, int64(10)))
	wantOK(t, "partly capped grant", grant(6, 10, int64(700)))
	wantOK(t, "fully capped grant", grant(7, 0, int64(50)))
	wantCode(t, "spend offering something else", spend(8, -3500, int64(0)), codeCheck)
	wantCode(t, "spend offering its absolute value", spend(9, -3500, int64(3500)), codeCheck)
	wantOK(t, "spend", spend(10, -3500, int64(-3500)))
	wantCode(t, "zero spend", spend(11, 0, int64(0)), codeCheck)
	wantCode(t, "offered_amount is not rewritten", exec(t, f, `UPDATE cultivation_entries SET offered_amount = 1`),
		codeRestrict)
}

// P2-B09c a): a threshold resettle cut by a boundary or the last node is a
// negative ADJUST entry of business THRESHOLD_RESETTLE, base 0, offering
// its own amount, moving the in-node value by exactly its amount. ADJUST is
// never a grant and never another business; SINK stays BREAKTHROUGH's.
func TestCultivationAdjustConstraints(t *testing.T) {
	t.Parallel()
	f := persisttest.New(t)
	seedOwners(t, f)
	ins := func(id int64, business, class string, amount, base, before, after int64) error {
		return exec(t, f, `INSERT INTO cultivation_entries (entry_id, character_id, amount, offered_amount, base_amount,
			multipliers, before, after, node_before, node_after, business_type, business_id, leg, source_class,
			request_id, root_event_id, config_hash, created_at)
			VALUES ($1, $2, $3, $3, $4, '{}', $5, $6, 4, 4, $7, $8, 'char:11:resettle', $9, 'r', 'r', 'c', $10)`,
			id, charA, amount, base, before, after, business, fmt.Sprint(id), class, s03t0)
	}
	wantOK(t, "threshold resettle cut", ins(1, "THRESHOLD_RESETTLE", "ADJUST", -1000, 0, 3000, 2000))
	wantCode(t, "adjust grant", ins(2, "THRESHOLD_RESETTLE", "ADJUST", 1000, 0, 2000, 3000), codeCheck)
	wantCode(t, "adjust by another business", ins(3, "BREAKTHROUGH", "ADJUST", -1000, 0, 3000, 2000), codeCheck)
	wantCode(t, "resettle cut as a sink", ins(4, "THRESHOLD_RESETTLE", "SINK", -1000, 0, 3000, 2000), codeCheck)
	wantCode(t, "resettle cut from a source class", ins(5, "THRESHOLD_RESETTLE", "NATURAL", -1000, 0, 3000, 2000), codeCheck)
	wantCode(t, "adjust with a base amount", ins(6, "THRESHOLD_RESETTLE", "ADJUST", -1000, 1000, 3000, 2000), codeCheck)
	wantCode(t, "adjust that does not add up", ins(7, "THRESHOLD_RESETTLE", "ADJUST", -1000, 0, 3000, 2500), codeCheck)
	wantCode(t, "zero adjust", ins(8, "THRESHOLD_RESETTLE", "ADJUST", 0, 0, 2000, 2000), codeCheck)
}

// Rows written before the migration offered what they posted: the
// migration sets offered_amount = amount on them (grants and spends),
// marks them legacy (b): not judged by the reconciliation) and leaves the
// table append-only; rows written after are not legacy.
func TestCultivationOfferedBackfill(t *testing.T) {
	t.Parallel()
	migs, err := persist.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	at := -1
	for i, m := range migs {
		if strings.HasSuffix(m.Name, offeredMigration) {
			at = i
		}
	}
	if at < 0 {
		t.Fatalf("no migration *%s", offeredMigration)
	}
	f := persisttest.NewWithMigrations(t, migs[:at])
	seedOwners(t, f)
	mustExec(t, f, `INSERT INTO cultivation_entries (entry_id, character_id, amount, base_amount, multipliers,
		before, after, node_before, node_after, business_type, business_id, leg, source_class, request_id,
		root_event_id, config_hash, created_at) VALUES
		(1, $1, 3500, 3500, '{}', 0, 3500, 4, 4, 'KILL_SETTLEMENT', '7', 'char:11:kill', 'NATURAL', 'drop:7', 'drop:7', 'c', $2),
		(2, $1, -3500, 0, '{}', 3500, 0, 4, 5, 'BREAKTHROUGH', 'b', 'char:11:breakthrough', 'SINK', 'b', 'b', 'c', $2)`,
		charA, s03t0)
	ctx, cancel := context.WithTimeout(context.Background(), persisttest.Timeout)
	defer cancel()
	if n, err := persist.Migrate(ctx, f.Pool, migs); err != nil || n != len(migs)-at {
		t.Fatalf("forward run applied %d of %d: %v", n, len(migs)-at, err)
	}
	for id, want := range map[int64]int64{1: 3500, 2: -3500} {
		var amount, offered int64
		var legacy bool
		if err := f.Pool.QueryRow(ctx, `SELECT amount, offered_amount, legacy FROM cultivation_entries WHERE entry_id = $1`, id).
			Scan(&amount, &offered, &legacy); err != nil || amount != want || offered != want || !legacy {
			t.Errorf("entry %d: amount %d offered %d legacy %v (%v), want both %d and legacy", id, amount, offered, legacy,
				err, want)
		}
	}
	mustExec(t, f, `INSERT INTO cultivation_entries (entry_id, character_id, amount, offered_amount, base_amount,
		multipliers, before, after, node_before, node_after, business_type, business_id, leg, source_class, request_id,
		root_event_id, config_hash, created_at)
		VALUES (3, $1, 10, 10, 10, '{}', 0, 10, 5, 5, 'KILL_SETTLEMENT', '8', 'char:11:kill', 'NATURAL', 'drop:8', 'drop:8', 'c', $2)`,
		charA, s03t0)
	var legacy bool
	if err := f.Pool.QueryRow(ctx, `SELECT legacy FROM cultivation_entries WHERE entry_id = 3`).Scan(&legacy); err != nil || legacy {
		t.Errorf("entry written after the migration: legacy %v (%v), want false", legacy, err)
	}
	wantCode(t, "backfilled rows are not rewritten", exec(t, f, `UPDATE cultivation_entries SET offered_amount = 0`),
		codeRestrict)
}
