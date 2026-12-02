package walletdb_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/wallet"
)

// BenchmarkWalletPost: one posting in its own transaction (lock, funds
// check, entry, balance). P2-B02 completion standard: ≤ 2 ms per
// transaction against the dev machine database.
func BenchmarkWalletPost(b *testing.B) {
	e := newEnv(b)
	ctx := context.Background()
	w := e.open(b, liveChar)
	i := 0
	for b.Loop() {
		if _, err := e.l.Post(ctx, posting(w.ID, wallet.Credit, 1, fmt.Sprintf("bench-%d", i))); err != nil {
			b.Fatal(err)
		}
		i++
	}
}
