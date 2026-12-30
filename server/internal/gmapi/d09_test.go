package gmapi

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// P2-D09 (tests first): the GM range's P2 methods on the GM debug service.

// fakeQuests records quest state sets and answers err when set.
type fakeQuests struct {
	mu   sync.Mutex
	reqs []*pb.SetTestQuestStateRequest
	ops  []string
	err  error
}

func (f *fakeQuests) SetTestQuestState(_ context.Context, by port.GMCaller, r *pb.SetTestQuestStateRequest) (*pb.SetTestQuestStateResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, proto.Clone(r).(*pb.SetTestQuestStateRequest))
	f.ops = append(f.ops, by.Operator)
	if f.err != nil {
		return nil, f.err
	}
	return &pb.SetTestQuestStateResponse{FromState: "ACTIVE", ToState: r.GetState(),
		Result: &pb.AssetCommandResult{RequestId: r.GetRequestId(), Result: pb.AssetResult_ASSET_RESULT_SUCCESS}}, nil
}

// fakeInspector answers a fixed view.
type fakeInspector struct{ reqs []string }

func (f *fakeInspector) InspectCharacter(_ context.Context, r *pb.InspectCharacterRequest) (*pb.InspectCharacterResponse, error) {
	if r.GetName() != "" {
		f.reqs = append(f.reqs, "name:"+r.GetName())
	} else {
		f.reqs = append(f.reqs, r.GetCharacterId())
	}
	return &pb.InspectCharacterResponse{CharacterId: r.GetCharacterId(), Node: 3, Cultivation: 40, TestAccount: true,
		Assets: &pb.AssetViewSync{Wallets: []*pb.WalletView{{CurrencyId: "spirit_stone", Balance: 500}}},
		Quests: []*pb.InspectQuest{{QuestId: "mq101", State: "ACTIVE"}}}, nil
}

func withQuests(q QuestStateSetter) func(*DebugConfig) { return func(c *DebugConfig) { c.Quests = q } }
func withInspector(i CharacterInspector) func(*DebugConfig) {
	return func(c *DebugConfig) { c.Inspector = i }
}

// Currencies and cultivation ride on GrantTestItems: a currency line needs
// an ID and a positive amount, cultivation is not negative, and a grant of
// only currency or only cultivation is a grant.
func TestD09GrantCurrencyAndCultivationShape(t *testing.T) {
	for name, c := range map[string]struct {
		body string
		ok   bool
	}{
		"currency only":    {`{"characterId":"11","requestId":"g1","currencies":[{"currencyId":"spirit_stone","amount":"500"}]}`, true},
		"cultivation only": {`{"characterId":"11","requestId":"g1","cultivation":"40"}`, true},
		"no currency id":   {`{"characterId":"11","requestId":"g1","currencies":[{"amount":"5"}]}`, false},
		"zero currency":    {`{"characterId":"11","requestId":"g1","currencies":[{"currencyId":"spirit_stone","amount":"0"}]}`, false},
		"negative cult":    {`{"characterId":"11","requestId":"g1","cultivation":"-1"}`, false},
	} {
		g := &fakeGranter{}
		f := newFixture(t, withGrants(g))
		rec := f.call("GrantTestItems", c.body)
		if (rec.Code == http.StatusOK) != c.ok || (len(g.reqs) == 1) != c.ok {
			t.Errorf("%s: status %d, %d grants", name, rec.Code, len(g.reqs))
		}
	}
}

// Red line ① (总指挥 2026-12-30): every write method answers a formal
// account's character 403 GM_NOT_TEST_ACCOUNT and writes one
// ops.action.executed with result REJECTED and that reason code.
func TestD09WriteMethodsRefuseFormalAccountAudited(t *testing.T) {
	refused := port.Errorf(pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT, "formal account")
	for method, c := range map[string]struct {
		mut  func(*DebugConfig)
		body string
	}{
		"GrantTestItems":    {withGrants(&fakeGranter{err: refused}), grantBody},
		"SetTestRealmNode":  {withRealmNodes(&fakeNodeSetter{err: refused}), `{"characterId":"11","requestId":"n1","node":3}`},
		"SetTestQuestState": {withQuests(&fakeQuests{err: refused}), `{"characterId":"11","requestId":"q1","questId":"mq101","state":"COMPLETABLE"}`},
	} {
		f := newFixture(t, c.mut)
		rec := f.call(method, c.body)
		if rec.Code != http.StatusForbidden || errorCode(t, rec) != pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT {
			t.Errorf("%s: status %d %s", method, rec.Code, rec.Body.String())
		}
		ops := opsEvents(f)
		if len(ops) != 1 || fieldStr(ops[0], "result") != "REJECTED" ||
			fieldStr(ops[0], "reason_code") != "ERROR_CODE_GM_NOT_TEST_ACCOUNT" || fieldStr(ops[0], "operation") != method ||
			!strings.HasPrefix(fieldStr(ops[0], "target"), "character:11") || !ops[0].TestMarked {
			t.Errorf("%s: ops events %+v", method, ops)
		}
	}
}

// TX-015 (无入口): with every optional method assembled, the route table is
// exactly the reviewed list, and no method sets a balance, a wallet or a
// cultivation value: currencies and cultivation enter only as ledger
// credits of GrantTestItems.
func TestD09NoDirectBalanceEntry(t *testing.T) {
	f := newFixture(t, withGrants(&fakeGranter{}), withRealmNodes(&fakeNodeSetter{}), withQuests(&fakeQuests{}),
		withInspector(&fakeInspector{}), withLoot(t), withBots(&fakeBots{}), withEquips(&fakeEquips{}))
	var got []string
	for m := range f.srv.routes {
		got = append(got, m)
	}
	slices.Sort(got)
	want := []string{"ClearCooldowns", "CloseRange", "DespawnEntity", "EquipTestItem", "GetDamagePerSecond", "GrantTestItems", "InspectCharacter",
		"OpenRange", "PlaceDummy", "ProvisionBotAccounts", "SampleLoot", "SetAttributes",
		"SetInvincible", "SetSpawnTuning", "SetTestQuestState", "SetTestRealmNode", "SpawnMonster", "SubscribeCombatLog",
		"SwitchManual", "Teleport", "UnlockSkills"}
	if !slices.Equal(got, want) {
		t.Errorf("routes\n%v\nwant (reviewed list; a new GM write needs a review against TX-015)\n%v", got, want)
	}
	setter := regexp.MustCompile(`(?i)(set|adjust|modify|change|edit|update).*(balance|wallet|currency|stone|cultivation|exp)`)
	for _, m := range got {
		if setter.MatchString(m) {
			t.Errorf("route %s looks like a direct balance setter (TX-015)", m)
		}
	}
}

// A quest state set is one call with the request as sent; the ops target
// names the quest and the edge taken. Shape: character, request ID, quest
// and target state are required.
func TestD09SetTestQuestState(t *testing.T) {
	q := &fakeQuests{}
	f := newFixture(t, withQuests(q))
	rec := f.call("SetTestQuestState", `{"characterId":"11","requestId":"q1","questId":"mq101","state":"COMPLETABLE"}`)
	if rec.Code != http.StatusOK || len(q.reqs) != 1 || q.ops[0] != testOperator {
		t.Fatalf("status %d %s, calls %v", rec.Code, rec.Body.String(), q.reqs)
	}
	var resp pb.SetTestQuestStateResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.GetToState() != "COMPLETABLE" {
		t.Errorf("response %v %v", &resp, err)
	}
	if ops := opsEvents(f); len(ops) != 1 || fieldStr(ops[0], "target") != "character:11 quest:mq101 ACTIVE->COMPLETABLE" {
		t.Errorf("ops %+v", ops)
	}
	for name, body := range map[string]string{
		"no character": `{"requestId":"q1","questId":"mq101","state":"ACTIVE"}`,
		"no request":   `{"characterId":"11","questId":"mq101","state":"ACTIVE"}`,
		"no quest":     `{"characterId":"11","requestId":"q1","state":"ACTIVE"}`,
		"no state":     `{"characterId":"11","requestId":"q1","questId":"mq101"}`,
	} {
		before := len(q.reqs)
		if rec := f.call("SetTestQuestState", body); rec.Code != http.StatusBadRequest || len(q.reqs) != before {
			t.Errorf("%s: status %d", name, rec.Code)
		}
	}
}

// The read-only query passes the character to the inspector and returns
// its view; it is audited like every call.
func TestD09InspectCharacter(t *testing.T) {
	in := &fakeInspector{}
	f := newFixture(t, withInspector(in))
	rec := f.call("InspectCharacter", `{"characterId":"11"}`)
	if rec.Code != http.StatusOK || len(in.reqs) != 1 {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var resp pb.InspectCharacterResponse
	if err := protojson.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.GetNode() != 3 ||
		resp.GetAssets().GetWallets()[0].GetBalance() != 500 || resp.GetQuests()[0].GetQuestId() != "mq101" {
		t.Errorf("response %v %v", &resp, err)
	}
	if ops := opsEvents(f); len(ops) != 1 || fieldStr(ops[0], "target") != "character:11" ||
		fieldStr(ops[0], "operation") != "InspectCharacter" {
		t.Errorf("ops %+v", ops)
	}
	if rec := f.call("InspectCharacter", `{"characterId":"x"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad character: status %d", rec.Code)
	}
	// By name (P2-D09 grant panel: 按角色名查角色 ID 与是否测试账号): name
	// or characterId, exactly one.
	if rec := f.call("InspectCharacter", `{"name":"验收甲"}`); rec.Code != http.StatusOK || len(in.reqs) != 2 ||
		in.reqs[1] != "name:验收甲" {
		t.Errorf("by name: status %d %s", rec.Code, rec.Body.String())
	}
	if ops := opsEvents(f); len(ops) == 0 || fieldStr(ops[len(ops)-1], "target") != "name:验收甲" {
		t.Errorf("by name ops %+v", ops)
	}
	for _, body := range []string{`{}`, `{"characterId":"11","name":"验收甲"}`} {
		if rec := f.call("InspectCharacter", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", body, rec.Code)
		}
	}
}

// The new methods exist only when assembled, and none can be assembled with
// GM debug disabled (formal builds).
func TestD09MethodsDevOnly(t *testing.T) {
	f := newFixture(t)
	for _, m := range []string{"SampleLoot", "SetTestQuestState", "InspectCharacter"} {
		if rec := f.call(m, `{}`); rec.Code != http.StatusNotFound {
			t.Errorf("%s without a hook: status %d", m, rec.Code)
		}
	}
	for name, mut := range map[string]func(*DebugConfig){
		"quests": withQuests(&fakeQuests{}), "inspector": withInspector(&fakeInspector{}), "loot": withLoot(t),
	} {
		cfg := f.srv.cfg
		mut(&cfg)
		cfg.Disabled = true
		if _, err := NewDebugServer(cfg); err == nil {
			t.Errorf("%s assembled with GM debug disabled", name)
		}
	}
}
