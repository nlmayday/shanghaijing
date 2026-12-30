package wallet

import (
	"context"
	"errors"
	"testing"
)

// batchTests is a TestAccounts that also answers WalletOwnerTests (as
// persist/accountdb does): the ledger must then resolve every wallet's
// mark with that one read and not touch the store's owner lookup.
type batchTests struct {
	mapTests
	calls *int
	fail  bool
}

func (b batchTests) WalletOwnerTests(ctx context.Context, walletIDs []int64) (map[int64]bool, error) {
	*b.calls++
	if b.mapTests.store != nil && b.mapTests.store.inTx {
		return nil, errCalledInTx
	}
	if b.fail {
		return nil, errInjected
	}
	out := map[int64]bool{}
	for _, w := range walletIDs {
		acct, err := b.mapTests.store.WalletAccount(ctx, w)
		if errors.Is(err, ErrWalletNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[w] = b.flags[acct]
	}
	return out, nil
}

func TestTestMarksUseOneBatchedRead(t *testing.T) {
	f := newFixture(t)
	calls := 0
	f.l.tests = batchTests{mapTests: mapTests{flags: map[int64]bool{mTest: true}, store: f.s}, calls: &calls}
	live, test := f.open(t, mLiveCh), f.open(t, mTestCh)
	marks, err := f.l.TestMarks(context.Background(), live.ID, test.ID, live.ID)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("batched reads = %d, want 1", calls)
	}
	if len(marks) != 2 || marks[live.ID] || !marks[test.ID] {
		t.Errorf("marks = %v", marks)
	}
	// A posting still works end to end on the batched marks, outside the transaction.
	if _, err := f.l.Post(context.Background(), mp(test.ID, Credit, 5, "gm")); err != nil {
		t.Fatal(err)
	}
}

func TestBatchedTestMarksMissingWalletAndFailure(t *testing.T) {
	f := newFixture(t)
	calls := 0
	bt := batchTests{mapTests: mapTests{store: f.s}, calls: &calls}
	f.l.tests = bt
	live := f.open(t, mLiveCh)
	if _, err := f.l.TestMarks(context.Background(), live.ID, 424242); !errors.Is(err, ErrWalletNotFound) {
		t.Errorf("missing wallet: got %v, want ErrWalletNotFound", err)
	}
	bt.fail = true
	f.l.tests = bt
	if _, err := f.l.TestMarks(context.Background(), live.ID); !errors.Is(err, errInjected) {
		t.Errorf("read failure: got %v, want the injected error", err)
	}
}
