package loot_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// gmPlan is plan(d, owner) of a monster a GM session spawned.
func gmPlan(d uint64, owner int64) lootplan.Plan {
	p := plan(d, owner)
	p.Source.GMSpawned = true
	return withHash(p)
}

// ISS-411② (总指挥 2026-12-31): a GM-spawned monster's death is a test
// settlement whoever kills it. A regular account's kill drops test-marked
// instances, and no spirit stone, cultivation or kill-objective progress
// reaches the regular character (a regular wallet takes no test credit).
func TestGMSpawnedKillByRegularAccountIsTest(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	res := v.settle(t, gmPlan(4100, charA))
	if !v.marked(t, equipItem(4100)) || !v.marked(t, matItem(4100)) {
		t.Fatal("drops of a GM-spawned monster are not test-marked")
	}
	if b := v.int(t, `SELECT balance FROM wallets WHERE wallet_id = $1`, walletA); b != 0 {
		t.Errorf("regular wallet balance %d after a GM-spawned kill, want 0", b)
	}
	if n := v.int(t, `SELECT count(*) FROM wallet_entries WHERE business_id = '4100'`); n != 0 {
		t.Errorf("%d wallet entries for a GM-spawned kill of a regular account", n)
	}
	if n := v.int(t, `SELECT count(*) FROM cultivation_entries WHERE business_id = '4100'`); n != 0 {
		t.Errorf("%d cultivation entries for a GM-spawned kill of a regular account", n)
	}
	if len(res.Wallet) != 0 || len(res.Cultivation) != 0 {
		t.Errorf("result credits %+v %+v", res.Wallet, res.Cultivation)
	}
	if len(v.hook.calls) != 1 || len(v.hook.calls[0].Eligible) != 0 {
		t.Errorf("kill hook calls %+v, want one without regular characters", v.hook.calls)
	}
	again := v.settle(t, gmPlan(4100, charA))
	if !again.Replayed || again.PlanMismatch || len(again.Wallet) != 0 || len(again.Cultivation) != 0 {
		t.Errorf("replay %+v", again)
	}
}

// A test account's kill of a GM-spawned monster is as before: marked drops,
// its stone and cultivation (test by the account), its objectives counted.
func TestGMSpawnedKillByTestAccount(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.exec0(t, `UPDATE accounts SET is_test = true WHERE account_id = $1`, acctA)
	v.settle(t, gmPlan(4101, charA))
	if !v.marked(t, equipItem(4101)) || !v.marked(t, matItem(4101)) {
		t.Fatal("drops are not test-marked")
	}
	if b := v.int(t, `SELECT balance FROM wallets WHERE wallet_id = $1`, walletA); b != 5 {
		t.Errorf("test wallet balance %d, want 5", b)
	}
	if n := v.int(t, `SELECT count(*) FROM cultivation_entries WHERE business_id = '4101' AND character_id = $1`, charA); n != 1 {
		t.Errorf("%d cultivation entries, want 1", n)
	}
	if len(v.hook.calls) != 1 || len(v.hook.calls[0].Eligible) != 1 || v.hook.calls[0].Eligible[0] != charA {
		t.Errorf("kill hook calls %+v", v.hook.calls)
	}
}

// A natural monster's kill by a regular account stays regular.
func TestNaturalKillByRegularAccountUnmarked(t *testing.T) {
	t.Parallel()
	v := newEnv(t)
	v.settle(t, plan(4102, charA))
	if v.marked(t, equipItem(4102)) || v.marked(t, matItem(4102)) {
		t.Fatal("a natural kill's drops are marked")
	}
	if b := v.int(t, `SELECT balance FROM wallets WHERE wallet_id = $1`, walletA); b != 5 {
		t.Errorf("balance %d, want 5", b)
	}
}
