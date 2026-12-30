package gmgrant_test

import (
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/telemetry"
)

// P2-D09 on a temporary schema: currencies and cultivation through the GM
// grant, the formal-account red line (总指挥 2026-12-30 ①) and the
// soul and drop-only red line (②).

const stone = "spirit_stone"

// assetCounts is every table a grant may write, counted.
func (v *env) assetCounts(t *testing.T) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	for name, sql := range map[string]string{
		"items":               `SELECT count(*) FROM items`,
		"equipment":           `SELECT count(*) FROM equipment_instances`,
		"item_events":         `SELECT count(*) FROM item_events`,
		"wallets":             `SELECT count(*) FROM wallets`,
		"wallet_entries":      `SELECT count(*) FROM wallet_entries`,
		"wallet_balance":      `SELECT coalesce(sum(balance), 0) FROM wallets`,
		"cultivation_entries": `SELECT count(*) FROM cultivation_entries`,
		"progress":            `SELECT coalesce(sum(cultivation), 0) + count(*) FROM character_progress`,
	} {
		out[name] = v.int(t, sql)
	}
	return out
}

func sameCounts(t *testing.T, before, after map[string]int64) {
	t.Helper()
	for k, b := range before {
		if after[k] != b {
			t.Errorf("%s changed %d → %d", k, b, after[k])
		}
	}
}

// A grant with currencies and cultivation writes one wallet entry per
// currency and one cultivation entry, every one with source class TEST and
// business type GM_GRANT, in the grant's transaction; the balance moves only
// by the entry (there is no balance setter). A resend replays.
func TestD09GrantCurrencyAndCultivationWriteTestEntries(t *testing.T) {
	v := newEnv(t, true, 20)
	req := &pb.GrantTestItemsRequest{CharacterId: "11", RequestId: "d09-c",
		Currencies: []*pb.GrantCurrencySpec{{CurrencyId: stone, Amount: 500}}, Cultivation: 30}
	rep := v.grant(t, req)
	want(t, rep, pb.AssetResult_ASSET_RESULT_SUCCESS, pb.ErrorCode_ERROR_CODE_UNSPECIFIED)
	if n := v.int(t, `SELECT count(*) FROM wallet_entries WHERE source_class = 'TEST' AND business_type = 'GM_GRANT'
		AND direction = 'CREDIT' AND amount = 500 AND balance_after = 500 AND request_id = 'd09-c'`); n != 1 {
		t.Errorf("%d TEST wallet entries of 500", n)
	}
	if n := v.int(t, `SELECT balance FROM wallets WHERE owner_character_id = $1 AND currency_id = $2`, char, stone); n != 500 {
		t.Errorf("balance %d", n)
	}
	if n := v.int(t, `SELECT count(*) FROM cultivation_entries WHERE source_class = 'TEST' AND business_type = 'GM_GRANT'
		AND amount = 30 AND before = 0 AND after = 30 AND character_id = $1`, char); n != 1 {
		t.Errorf("%d TEST cultivation entries of 30", n)
	}
	if n := v.int(t, `SELECT cultivation FROM character_progress WHERE character_id = $1`, char); n != 30 {
		t.Errorf("cultivation %d", n)
	}
	lines := map[string]int64{}
	for _, g := range rep.Result.GetGrants() {
		lines[g.GetNameKey()] = g.GetAmount()
	}
	if len(lines) != 2 {
		t.Errorf("grant lines %v, want a currency line and a cultivation line", rep.Result.GetGrants())
	}
	cultEvents := 0
	for _, ev := range v.evs.evs {
		if !ev.TestMarked {
			t.Errorf("event %s not test-marked", ev.Name)
		}
		if ev.Name == "progress.cultivation.changed" {
			cultEvents++
			if src := eventString(ev, "source"); src != "GM_TEST" {
				t.Errorf("cultivation event source %q, want GM_TEST (总指挥 2026-12-30: CFG-X-EVENT-SOURCE)", src)
			}
		}
	}
	if cultEvents != 1 {
		t.Errorf("%d progress.cultivation.changed events, want 1", cultEvents)
	}
	if again := v.grant(t, req); !again.Replayed || v.int(t, `SELECT count(*) FROM wallet_entries`) != 1 ||
		v.int(t, `SELECT count(*) FROM cultivation_entries`) != 1 {
		t.Errorf("resend: replayed %v", again.Replayed)
	}
}

// Currency refusals: an unknown currency, an account-scope currency, and a
// non-positive amount change nothing.
func TestD09GrantCurrencyRefusals(t *testing.T) {
	v := newEnv(t, true, 20)
	before := v.assetCounts(t)
	for name, c := range map[string]struct {
		spec *pb.GrantCurrencySpec
		code pb.ErrorCode
	}{
		"unknown":       {&pb.GrantCurrencySpec{CurrencyId: "nope", Amount: 1}, pb.ErrorCode_ERROR_CODE_GM_CONFIG_ID_UNKNOWN},
		"account scope": {&pb.GrantCurrencySpec{CurrencyId: "xuan_jade", Amount: 1}, pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE},
		"zero":          {&pb.GrantCurrencySpec{CurrencyId: stone, Amount: 0}, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
		"negative":      {&pb.GrantCurrencySpec{CurrencyId: stone, Amount: -5}, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
	} {
		rep := v.grant(t, &pb.GrantTestItemsRequest{CharacterId: "11", RequestId: "d09-r-" + name,
			Stacks: []*pb.GrantStackSpec{{TemplateId: "pill", Amount: 1}}, Currencies: []*pb.GrantCurrencySpec{c.spec}})
		if rep.Result.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS || rep.Result.GetErrorCode() != c.code {
			t.Errorf("%s: %s %s, want %s", name, rep.Result.GetResult(), rep.Result.GetErrorCode(), c.code)
		}
	}
	rep := v.grant(t, &pb.GrantTestItemsRequest{CharacterId: "11", RequestId: "d09-r-cult", Cultivation: -1})
	if rep.Result.GetErrorCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Errorf("negative cultivation: %s", rep.Result.GetErrorCode())
	}
	sameCounts(t, before, v.assetCounts(t))
}

// Red line ① (总指挥 2026-12-30): a character of a formal account gets
// nothing from any part of a grant (stacks, equipment, currency,
// cultivation): GM_NOT_TEST_ACCOUNT and every asset table unchanged.
func TestD09FormalAccountGrantRefusedNothingWritten(t *testing.T) {
	v := newEnv(t, false, 20)
	before := v.assetCounts(t)
	for name, req := range map[string]*pb.GrantTestItemsRequest{
		"items":       mixed("f1"),
		"currency":    {RequestId: "f2", Currencies: []*pb.GrantCurrencySpec{{CurrencyId: stone, Amount: 9}}},
		"cultivation": {RequestId: "f3", Cultivation: 9},
	} {
		req.CharacterId = "11"
		want(t, v.grant(t, req), pb.AssetResult_ASSET_RESULT_REJECTED, pb.ErrorCode_ERROR_CODE_GM_NOT_TEST_ACCOUNT)
		_ = name
	}
	sameCounts(t, before, v.assetCounts(t))
}

// Red line ② (总指挥 2026-12-30): nothing GM makes is xian or shen, and a
// soul template (soul/soul_species) is refused at the grant entry before
// souls exist as assets, as a stack and as equipment.
func TestD09SoulTemplatesAndDropOnlyQualitiesRefused(t *testing.T) {
	v := newEnv(t, true, 20)
	before := v.assetCounts(t)
	for name, req := range map[string]*pb.GrantTestItemsRequest{
		"soul stack":     {RequestId: "s1", Stacks: []*pb.GrantStackSpec{{TemplateId: "qiongqi", Amount: 1}}},
		"soul equipment": {RequestId: "s2", Equipment: []*pb.GrantEquipmentSpec{{TemplateId: "qiongqi", QualityId: "fan"}}},
		"xian":           {RequestId: "s3", Equipment: []*pb.GrantEquipmentSpec{{TemplateId: "eq-lq-ring", QualityId: "xian"}}},
		"shen":           {RequestId: "s4", Equipment: []*pb.GrantEquipmentSpec{{TemplateId: "eq-lq-wpn-qm", QualityId: "shen"}}},
	} {
		req.CharacterId = "11"
		rep := v.grant(t, req)
		if rep.Result.GetResult() == pb.AssetResult_ASSET_RESULT_SUCCESS ||
			rep.Result.GetErrorCode() != pb.ErrorCode_ERROR_CODE_GM_VALUE_OUT_OF_RANGE {
			t.Errorf("%s: %s %s, want GM_VALUE_OUT_OF_RANGE", name, rep.Result.GetResult(), rep.Result.GetErrorCode())
		}
	}
	sameCounts(t, before, v.assetCounts(t))
}

// eventString is the string field name of ev ("" when absent).
func eventString(ev telemetry.Event, name string) string {
	for _, f := range ev.Fields {
		if f.Key == name {
			return f.Str
		}
	}
	return ""
}
