package walletdb_test

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
	"github.com/nlmayday/shanghaijing/server/internal/persist/accountdb"
	"github.com/nlmayday/shanghaijing/server/internal/persist/walletdb"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
	"github.com/nlmayday/shanghaijing/server/internal/platform/id"
)

// P2-B02 performance: database round trips of one WalletPost (Ledger.Post
// of one posting). Each traced query or prepare is one round trip.

// maxPostRoundTrips: the round trips of one posting after the B02 work —
// test mark (1, before the transaction), BEGIN, wallet lock, entry and
// balance (one statement), COMMIT. Before it the posting took 7 (owner and
// test flag were two reads, entry and balance two statements).
const maxPostRoundTrips = 5

type tracedQuery struct {
	label string
	took  time.Duration
}

// tracer records every query and prepare a pool sends.
type tracer struct {
	mu      sync.Mutex
	queries []tracedQuery
}

type traceKey struct{}

func (tr *tracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, traceKey{}, tracedQuery{label: labelOf(d.SQL), took: time.Duration(time.Now().UnixNano())})
}

func (tr *tracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	tr.end(ctx)
}

func (tr *tracer) TracePrepareStart(ctx context.Context, _ *pgx.Conn, d pgx.TracePrepareStartData) context.Context {
	return context.WithValue(ctx, traceKey{}, tracedQuery{label: "prepare " + labelOf(d.SQL), took: time.Duration(time.Now().UnixNano())})
}

func (tr *tracer) TracePrepareEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TracePrepareEndData) {
	tr.end(ctx)
}

func (tr *tracer) end(ctx context.Context) {
	q, ok := ctx.Value(traceKey{}).(tracedQuery)
	if !ok {
		return
	}
	q.took = time.Duration(time.Now().UnixNano()) - q.took
	tr.mu.Lock()
	tr.queries = append(tr.queries, q)
	tr.mu.Unlock()
}

func (tr *tracer) reset() {
	tr.mu.Lock()
	tr.queries = nil
	tr.mu.Unlock()
}

func (tr *tracer) snapshot() []tracedQuery {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return append([]tracedQuery(nil), tr.queries...)
}

// labelOf names a statement of the posting path.
func labelOf(sql string) string {
	s := strings.Join(strings.Fields(sql), " ")
	switch {
	case s == "begin" || s == "commit" || s == "rollback":
		return s
	case strings.Contains(s, "FOR UPDATE"):
		return "lock_wallet"
	case strings.HasPrefix(s, "WITH") && strings.Contains(s, "INSERT INTO wallet_entries"):
		return "entry_and_balance"
	case strings.HasPrefix(s, "INSERT INTO wallet_entries"):
		return "insert_entry"
	case strings.HasPrefix(s, "UPDATE wallets"):
		return "update_balance"
	case strings.Contains(s, "is_test") && strings.Contains(s, "wallets"):
		return "wallet_test_marks"
	case strings.Contains(s, "is_test"):
		return "is_test_account"
	case strings.Contains(s, "COALESCE(w.owner_account_id, c.account_id)"):
		return "wallet_account"
	}
	if len(s) > 40 {
		s = s[:40]
	}
	return s
}

// newTracedEnv is newEnv whose ledger runs on a second pool of the same
// schema that records every round trip.
func newTracedEnv(t testing.TB) (env, *tracer) {
	t.Helper()
	e := newEnv(t)
	tr := &tracer{}
	cfg := e.f.Pool.Config()
	cfg.ConnConfig.Tracer = tr
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	cur, err := wallet.CurrenciesFromRows([]map[string]any{{"id": stone, "scope": "CHARACTER"}})
	if err != nil {
		t.Fatal(err)
	}
	l, err := wallet.NewLedger(wallet.Deps{Store: walletdb.New(pool), Clock: clock.NewFake(t0), IDs: id.NewSequence(500000),
		Currencies: cur, TestAccounts: accountdb.New(pool), Events: e.rec})
	if err != nil {
		t.Fatal(err)
	}
	e.l = l
	return e, tr
}

func TestWalletPostRoundTrips(t *testing.T) {
	t.Parallel()
	e, tr := newTracedEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	// Warm up: the first use of each statement on a connection also prepares it.
	if _, err := e.l.Post(ctx, posting(w.ID, wallet.Credit, 1, "rt-warm")); err != nil {
		t.Fatal(err)
	}
	tr.reset()
	if _, err := e.l.Post(ctx, posting(w.ID, wallet.Credit, 1, "rt-1")); err != nil {
		t.Fatal(err)
	}
	qs := tr.snapshot()
	var names []string
	for _, q := range qs {
		names = append(names, q.label)
	}
	t.Logf("round trips of one posting: %d %v", len(qs), names)
	if len(qs) > maxPostRoundTrips {
		t.Errorf("one posting took %d round trips %v, want at most %d", len(qs), names, maxPostRoundTrips)
	}
	if got := e.balance(t, w.ID); got != 2 {
		t.Errorf("balance = %d, want 2", got)
	}
}

// The merged entry-and-balance statement keeps the ledger's invariants:
// the same posting submitted concurrently writes one entry and moves the
// balance once.
func TestConcurrentSamePostingWritesOnce(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	const n = 8
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { _, errs[i] = e.l.Post(ctx, posting(w.ID, wallet.Credit, 7, "same-1")) })
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, wallet.ErrDuplicateLeg):
		default:
			t.Errorf("unexpected %v", err)
		}
	}
	if ok != 1 {
		t.Errorf("%d of %d identical postings succeeded, want 1", ok, n)
	}
	es, err := e.l.Entries(ctx, w.ID)
	if err != nil || len(es) != 1 {
		t.Fatalf("entries = %d (%v), want 1", len(es), err)
	}
	if es[0].RequestID != "req-same-1" || es[0].Source != wallet.SourceStore || es[0].BalanceAfter != 7 {
		t.Errorf("entry = %+v", es[0])
	}
	if got := e.balance(t, w.ID); got != 7 {
		t.Errorf("balance = %d, want 7", got)
	}
}

// A debit over the balance is refused under the lock and leaves neither an
// entry nor a balance change.
func TestInsufficientDebitWritesNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	if _, err := e.l.Post(ctx, posting(w.ID, wallet.Credit, 3, "fund")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.l.Post(ctx, posting(w.ID, wallet.Debit, 5, "over")); !errors.Is(err, wallet.ErrInsufficientFunds) {
		t.Fatalf("debit over balance: got %v, want ErrInsufficientFunds", err)
	}
	es, err := e.l.Entries(ctx, w.ID)
	if err != nil || len(es) != 1 {
		t.Fatalf("entries = %d (%v), want 1", len(es), err)
	}
	if got := e.balance(t, w.ID); got != 3 {
		t.Errorf("balance = %d, want 3", got)
	}
}

// WriteEntry is one atomic step: a rejected entry (duplicate leg, or a
// negative balance the database refuses) leaves the balance as it was even
// when the caller rolls back only to a savepoint and commits the rest.
func TestRejectedWriteEntryLeavesBalance(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := context.Background()
	w := e.open(t, liveChar)
	if _, err := e.l.Post(ctx, posting(w.ID, wallet.Credit, 10, "base")); err != nil {
		t.Fatal(err)
	}
	es, err := e.l.Entries(ctx, w.ID)
	if err != nil || len(es) != 1 {
		t.Fatalf("entries = %d (%v)", len(es), err)
	}
	dup := es[0]
	dup.ID, dup.BalanceBefore, dup.BalanceAfter = 990001, 10, 20
	neg := es[0]
	neg.ID, neg.BusinessID, neg.Direction, neg.Amount, neg.BalanceBefore, neg.BalanceAfter =
		990002, "neg", wallet.Debit, 11, 10, -1
	for _, c := range []struct {
		name string
		e    wallet.Entry
		dup  bool
	}{{"duplicate leg", dup, true}, {"negative balance", neg, false}} {
		e.inTx(t, func(tx pgx.Tx) error {
			sp, err := tx.Begin(ctx)
			if err != nil {
				return err
			}
			werr := walletdb.WithTx(sp).WriteEntry(ctx, c.e)
			if werr == nil || (c.dup && !errors.Is(werr, wallet.ErrDuplicateLeg)) {
				t.Errorf("%s: got %v", c.name, werr)
			}
			return sp.Rollback(ctx)
		})
	}
	if got := e.balance(t, w.ID); got != 10 {
		t.Errorf("balance = %d, want 10", got)
	}
	if es, err := e.l.Entries(ctx, w.ID); err != nil || len(es) != 1 {
		t.Errorf("entries = %d (%v), want 1", len(es), err)
	}
}

func TestPostToMissingWalletIsNotFound(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if _, err := e.l.Post(context.Background(), posting(424242, wallet.Credit, 1, "nowhere")); !errors.Is(err, wallet.ErrWalletNotFound) {
		t.Errorf("post to missing wallet: got %v, want ErrWalletNotFound", err)
	}
}

// BenchmarkWalletPostProfile is BenchmarkWalletPost on a traced pool: it
// reports the round trips of one posting and the mean time of each kind
// of statement (P2-B02 profile; the tracer adds a little time of its own).
func BenchmarkWalletPostProfile(b *testing.B) {
	e, tr := newTracedEnv(b)
	ctx := context.Background()
	w := e.open(b, liveChar)
	if _, err := e.l.Post(ctx, posting(w.ID, wallet.Credit, 1, "prof-warm")); err != nil {
		b.Fatal(err)
	}
	tr.reset()
	i, n := 0, 0
	for b.Loop() {
		if _, err := e.l.Post(ctx, posting(w.ID, wallet.Credit, 1, fmt.Sprintf("prof-%d", i))); err != nil {
			b.Fatal(err)
		}
		i++
		n++
	}
	qs := tr.snapshot()
	sum := map[string]time.Duration{}
	for _, q := range qs {
		sum[q.label] += q.took
	}
	labels := make([]string, 0, len(sum))
	for l := range sum {
		labels = append(labels, l)
	}
	sort.Strings(labels)
	b.ReportMetric(float64(len(qs))/float64(n), "rt/op")
	for _, l := range labels {
		b.ReportMetric(float64(sum[l].Microseconds())/float64(n), "us_"+strings.ReplaceAll(l, " ", "_")+"/op")
	}
}
