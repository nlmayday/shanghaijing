package inventory_test

import (
	"errors"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/schema"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/clock"
)

// formal holds the formal data/config, loaded once per test binary: loading
// it took 5-15 s under -race and machine load, and the package's tests
// loaded it 29 times. A Snapshot is read-only (its accessors hand out deep
// copies of rows and parameters), so the tests share one.
var formal struct {
	once sync.Once
	snap *gamedata.Snapshot
	err  error
}

func formalSnapshot(t *testing.T) *gamedata.Snapshot {
	t.Helper()
	formal.once.Do(func() {
		_, file, _, ok := runtime.Caller(0)
		if !ok {
			formal.err = errors.New("no caller")
			return
		}
		data := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "data")
		reg, err := schema.Load(filepath.Join(data, "schema"))
		if err != nil {
			formal.err = err
			return
		}
		l := &gamedata.Loader{Schemas: reg, Clock: clock.NewFake(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))}
		formal.snap, formal.err = l.Load(filepath.Join(data, "config"))
	})
	if formal.err != nil {
		t.Fatal(formal.err)
	}
	return formal.snap
}

// P2-B05：容量读 account/inventory_rules（15§6.1、§7）：背包基础 60、筑基金丹元婴各 +10 至 90，
// 角色仓库 120、各 +20 至 180，账号仓库 40；穿戴位数等于部位表行数。
func TestRulesFromFormalConfig(t *testing.T) {
	r, err := inventory.BindRules(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		kind string
		node int
		want int
	}{
		{"BAG", 1, 60}, {"BAG", 4, 60}, {"BAG", 5, 70}, {"BAG", 9, 80}, {"BAG", 13, 90}, {"BAG", 20, 90},
		{"CHAR_WAREHOUSE", 1, 120}, {"CHAR_WAREHOUSE", 5, 140}, {"CHAR_WAREHOUSE", 13, 180},
		{"ACCOUNT_WAREHOUSE", 1, 40}, {"EQUIPPED", 1, 8}, {"QUEST_BAG", 1, 40},
	}
	for _, c := range cases {
		if got := r.Capacity(c.kind, c.node); got != c.want {
			t.Errorf("%s at node %d: capacity %d, want %d", c.kind, c.node, got, c.want)
		}
	}
	if got := r.Limit("BAG"); got != 120 {
		t.Errorf("bag limit %d, want 120", got)
	}
	if got := r.Limit("CHAR_WAREHOUSE"); got != 240 {
		t.Errorf("warehouse limit %d, want 240", got)
	}
	if got := r.Limit("ACCOUNT_WAREHOUSE"); got != 80 {
		t.Errorf("account warehouse limit %d, want 80", got)
	}
	// 15§6.2：解锁后 30 秒内不能做不可逆操作。
	if r.UnlockCooldown != 30*time.Second {
		t.Errorf("unlock cooldown %v, want 30s", r.UnlockCooldown)
	}
}

// 容量来源之和等于容量；下一次扩容给最近的突破节点，没有后续突破时给付费余量（P2-S07b）。
func TestCapacitySourcesAndNextExpansion(t *testing.T) {
	r, err := inventory.BindRules(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	src := r.Sources("BAG", 9)
	sum := uint32(0)
	for _, s := range src {
		sum += s.GetSlots()
	}
	if sum != 80 || len(src) != 2 || src[0].GetKind() != pb.CapacitySourceKind_CAPACITY_SOURCE_KIND_BASE ||
		src[1].GetSlots() != 20 {
		t.Errorf("bag sources at node 9: %v", src)
	}
	next := r.Next("BAG", 9)
	if next.GetKind() != pb.ExpansionKind_EXPANSION_KIND_REALM_BREAKTHROUGH || next.GetNode() != 13 || next.GetBonusSlots() != 10 {
		t.Errorf("bag next at node 9: %v", next)
	}
	next = r.Next("BAG", 13)
	if next.GetKind() != pb.ExpansionKind_EXPANSION_KIND_PAID_CONVENIENCE || next.GetBonusSlots() != 30 {
		t.Errorf("bag next at node 13: %v", next)
	}
	if r.Sources("EQUIPPED", 1) != nil || r.Next("QUEST_BAG", 1) != nil {
		t.Error("equipped and quest bag have no capacity sources or expansion")
	}
}

// 建角初始资产：五种容器各一个、角色维度币种各一个钱包（CORE-001）。
func TestInitialAssets(t *testing.T) {
	r, err := inventory.BindRules(formalSnapshot(t))
	if err != nil {
		t.Fatal(err)
	}
	a := r.InitialAssets()
	kinds := map[string]int{}
	for _, c := range a.Containers {
		kinds[c.Kind] = c.Capacity
	}
	want := map[string]int{"BAG": 60, "QUEST_BAG": 40, "EQUIPPED": 8, "CHAR_WAREHOUSE": 120, "ACCOUNT_WAREHOUSE": 40}
	if len(kinds) != len(want) {
		t.Errorf("initial containers %v, want %v", kinds, want)
	}
	for k, v := range want {
		if kinds[k] != v {
			t.Errorf("initial %s capacity %d, want %d", k, kinds[k], v)
		}
	}
	found := false
	for _, c := range a.Currencies {
		if c == "xuan_jade" {
			t.Error("account-scope currency xuan_jade must not get a character wallet")
		}
		found = found || c == "spirit_stone"
	}
	if !found {
		t.Errorf("currencies %v miss spirit_stone", a.Currencies)
	}
}
