package account_test

import (
	"context"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
)

// testInitialAssets mirrors what cmd/shj-gameserver builds from
// account/inventory_rules (the capacities here are test values).
var testInitialAssets = account.InitialAssets{
	Containers: []account.InitialContainer{{Kind: "BAG", Capacity: 60}, {Kind: "QUEST_BAG", Capacity: 40},
		{Kind: "EQUIPPED", Capacity: 8}, {Kind: "CHAR_WAREHOUSE", Capacity: 120}, {Kind: "ACCOUNT_WAREHOUSE", Capacity: 40}},
	Currencies: []string{"spirit_stone"},
}

// P2-B05 / CORE-001 初始资产一次性成立：建角事务里同时建背包、任务容器、穿戴位、角色仓库与钱包，
// 账号仓库按账号只建一个；同一建角请求重复提交不重复创建。
func TestCreateCharacterCreatesInitialAssetsOnce(t *testing.T) {
	t.Parallel()
	s := newStack(t, nil)
	ctx := context.Background()
	if err := s.register(t, "bagger", "r-bagger", "198.51.100.1"); err != nil {
		t.Fatal(err)
	}
	p := s.principal(t, s.loginOK(t, "bagger").Session.Token)
	in := account.CreateCharacterInput{RequestID: "bag-1", Name: "青囊", ClassID: "qmj", PresetID: "default"}
	first, err := s.svc.CreateCharacter(ctx, p, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.CreateCharacter(ctx, p, in); err != nil {
		t.Fatal(err)
	}
	second, err := s.svc.CreateCharacter(ctx, p, account.CreateCharacterInput{RequestID: "bag-2", Name: "白囊",
		ClassID: "qmj", PresetID: "default"})
	if err != nil {
		t.Fatal(err)
	}
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := s.f.Pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, c := range []int64{first.ID, second.ID} {
		if n := count(`SELECT count(*) FROM containers WHERE owner_character_id = $1`, c); n != 4 {
			t.Errorf("character %d: %d character containers, want 4", c, n)
		}
		if n := count(`SELECT capacity FROM containers WHERE owner_character_id = $1 AND kind = 'BAG'`, c); n != 60 {
			t.Errorf("character %d: bag capacity %d, want 60", c, n)
		}
		if n := count(`SELECT count(*) FROM wallets WHERE owner_character_id = $1 AND currency_id = 'spirit_stone'
			AND balance = 0`, c); n != 1 {
			t.Errorf("character %d: %d spirit stone wallets, want 1", c, n)
		}
	}
	if n := count(`SELECT count(*) FROM containers WHERE owner_account_id = $1 AND kind = 'ACCOUNT_WAREHOUSE'
		AND capacity = 40`, p.AccountID); n != 1 {
		t.Errorf("%d account warehouses, want 1", n)
	}
}
