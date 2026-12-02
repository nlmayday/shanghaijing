package persist_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/persist"
	"github.com/nlmayday/shanghaijing/server/internal/persist/persisttest"
)

// smoke_p2.sql (next to this file) is what deploy/smoke.sh runs on the dev host after a
// deploy. Here the same file runs on a temporary schema: on a fully migrated
// one it reports "none" missing, on one at 00006 (the P1 end) it names the
// P2 objects. The file is read-only by construction: catalog queries only,
// and no single quote, so the shell can wrap it in single quotes.
func smokeP2SQL(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("smoke_p2.sql")
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, l := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(l, "--") {
			lines = append(lines, l)
		}
	}
	sql := strings.Join(lines, " ")
	if strings.Contains(sql, "'") {
		t.Error("smoke_p2.sql contains a single quote")
	}
	upper := strings.ToUpper(sql)
	for _, verb := range []string{"INSERT ", "UPDATE ", "DELETE ", "DROP ", "ALTER ", "CREATE ", "TRUNCATE ", "GRANT "} {
		if strings.Contains(upper, verb) {
			t.Errorf("smoke_p2.sql contains %q", verb)
		}
	}
	return sql
}

func TestSmokeP2SQLOnMigratedSchema(t *testing.T) {
	t.Parallel()
	sql := smokeP2SQL(t)
	f := persisttest.New(t)
	var got string
	if err := f.Pool.QueryRow(context.Background(), sql).Scan(&got); err != nil || got != "none" {
		t.Fatalf("migrated schema: missing %q (%v), want none", got, err)
	}
}

func TestSmokeP2SQLOnP1Schema(t *testing.T) {
	t.Parallel()
	sql := smokeP2SQL(t)
	migs, err := persist.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	f := persisttest.NewWithMigrations(t, migs[:6])
	var got string
	if err := f.Pool.QueryRow(context.Background(), sql).Scan(&got); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"column:accounts.is_test", "table:items", "table:wallet_entries",
		"constraint:wallets_balance_non_negative", "constraint:items_one_location"} {
		if !strings.Contains(got, want) {
			t.Errorf("P1 schema: %q not reported missing in %q", want, got)
		}
	}
}
