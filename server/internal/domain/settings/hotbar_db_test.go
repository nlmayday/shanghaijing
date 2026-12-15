package settings_test

import (
	"encoding/json"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/nlmayday/shanghaijing/server/internal/domain/settings"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

func skill(bar, slot uint32, id string) *pb.HotbarSlot {
	return &pb.HotbarSlot{Bar: bar, Slot: slot, Entry: &pb.HotbarSlot_SkillId{SkillId: id}}
}

func item(bar, slot uint32, id string) *pb.HotbarSlot {
	return &pb.HotbarSlot{Bar: bar, Slot: slot, Entry: &pb.HotbarSlot_ItemTemplateId{ItemTemplateId: id}}
}

// The layout is stored per character: a later read (another device) gets
// the same slots and version; the view lists the size from config.
func TestHotbarCrossDevice(t *testing.T) {
	v := newEnv(t, settings.Deps{Rules: formalRules(t)})
	empty := v.view(t, char, kindHotbar).GetHotbar()
	if empty.GetVersion() != 0 || len(empty.GetSlots()) != 0 || empty.GetBarCount() != 2 || empty.GetSlotsPerBar() != 10 {
		t.Fatalf("empty layout %v", empty)
	}
	slots := []*pb.HotbarSlot{skill(0, 0, "qmj_a0"), item(1, 9, "mat_ref_lq"), skill(0, 3, "qmj_a1")}
	r := v.writeHotbar(t, char, "h1", slots, expect(settings.TargetHotbar, 0))
	wantResult(t, "write", r, 0)
	if got := r.GetViews().GetHotbar(); got.GetVersion() != 1 || len(got.GetSlots()) != 3 {
		t.Errorf("result view %v", got)
	}
	a, b := v.view(t, char, kindHotbar).GetHotbar(), v.view(t, char).GetHotbar()
	want := &pb.HotbarView{Slots: []*pb.HotbarSlot{skill(0, 0, "qmj_a0"), skill(0, 3, "qmj_a1"), item(1, 9, "mat_ref_lq")},
		Version: 1, BarCount: 2, SlotsPerBar: 10}
	if !proto.Equal(a, want) || !proto.Equal(b, want) {
		t.Errorf("reads\n%v\n%v\nwant %v", a, b, want)
	}
	if o := v.view(t, other, kindHotbar).GetHotbar(); o.GetVersion() != 0 || len(o.GetSlots()) != 0 {
		t.Errorf("another character's layout %v", o)
	}
	wantResult(t, "clear", v.writeHotbar(t, char, "h2", nil, expect(settings.TargetHotbar, 1)), 0)
	if got := v.view(t, char, kindHotbar).GetHotbar(); got.GetVersion() != 2 || len(got.GetSlots()) != 0 {
		t.Errorf("cleared %v", got)
	}
}

// Over the configured size, a slot twice, unknown or foreign IDs and a
// stale version are refused, and nothing is written.
func TestHotbarRefusals(t *testing.T) {
	v := newEnv(t, settings.Deps{Rules: formalRules(t)})
	slotBad, entryBad := pb.ErrorCode_ERROR_CODE_SETTINGS_HOTBAR_SLOT_INVALID, pb.ErrorCode_ERROR_CODE_SETTINGS_HOTBAR_ENTRY_INVALID
	cases := []struct {
		name  string
		slots []*pb.HotbarSlot
		code  pb.ErrorCode
	}{
		{"bar over the limit", []*pb.HotbarSlot{skill(2, 0, "qmj_a0")}, slotBad},
		{"slot over the limit", []*pb.HotbarSlot{skill(0, 10, "qmj_a0")}, slotBad},
		{"one slot twice", []*pb.HotbarSlot{skill(0, 1, "qmj_a0"), item(0, 1, "mat_ref_lq")}, slotBad},
		{"unknown skill", []*pb.HotbarSlot{skill(0, 0, "qmj_zz")}, entryBad},
		{"another class's skill", []*pb.HotbarSlot{skill(0, 0, "bcd_a0")}, entryBad},
		{"classless skill", []*pb.HotbarSlot{skill(0, 0, "soul_qiongqi")}, entryBad},
		{"unknown template", []*pb.HotbarSlot{item(0, 0, "no_such_item")}, entryBad},
		{"empty entry", []*pb.HotbarSlot{{Bar: 0, Slot: 0}}, entryBad},
	}
	for i, c := range cases {
		wantResult(t, c.name, v.writeHotbar(t, char, "bad"+string(rune('a'+i)), c.slots, expect(settings.TargetHotbar, 0)), c.code)
	}
	if n := v.int(t, `SELECT count(*) FROM character_hotbars`); n != 0 {
		t.Errorf("refusals wrote %d rows", n)
	}
	wantResult(t, "first", v.writeHotbar(t, char, "w1", []*pb.HotbarSlot{skill(0, 0, "qmj_a0")}, expect(settings.TargetHotbar, 0)), 0)
	// Two devices both read version 1 and write; the second is refused.
	wantResult(t, "device A", v.writeHotbar(t, char, "w2", []*pb.HotbarSlot{skill(0, 1, "qmj_a0")}, expect(settings.TargetHotbar, 1)), 0)
	wantResult(t, "device B", v.writeHotbar(t, char, "w3", []*pb.HotbarSlot{skill(0, 2, "qmj_a0")}, expect(settings.TargetHotbar, 1)),
		pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION)
	wantResult(t, "no expected version is version 0", v.writeHotbar(t, char, "w4", nil, nil), pb.ErrorCode_ERROR_CODE_ASSET_STALE_VERSION)
	if got := v.view(t, char, kindHotbar).GetHotbar(); got.GetVersion() != 2 || !proto.Equal(got.GetSlots()[0], skill(0, 1, "qmj_a0")) {
		t.Errorf("layout %v", got)
	}
}

// A layout stored under an older structure version is migrated on read
// and rewritten at the current version on the next write.
func TestHotbarSchemaMigration(t *testing.T) {
	d := settings.Deps{Rules: formalRules(t), Migrations: settings.Migrations{HotbarVersion: 2,
		Hotbar: map[int]settings.HotbarMigration{1: func(raw json.RawMessage) (json.RawMessage, error) {
			// version 1 stored {"pos": n, "skill": id} with pos = bar*10 + slot
			var old []struct {
				Pos   int    `json:"pos"`
				Skill string `json:"skill"`
			}
			if err := json.Unmarshal(raw, &old); err != nil {
				return nil, err
			}
			type slot struct {
				Bar     int    `json:"bar"`
				Slot    int    `json:"slot"`
				SkillID string `json:"skill_id"`
			}
			out := []slot{}
			for _, o := range old {
				out = append(out, slot{Bar: o.Pos / 10, Slot: o.Pos % 10, SkillID: o.Skill})
			}
			return json.Marshal(out)
		}}}}
	v := newEnv(t, d)
	v.exec(t, `INSERT INTO character_hotbars (character_id, version, schema_version, slots, updated_at)
		VALUES ($1, 3, 1, '[{"pos": 12, "skill": "qmj_a0"}]', $2)`, char, t0)
	got := v.view(t, char, kindHotbar).GetHotbar()
	if got.GetVersion() != 3 || len(got.GetSlots()) != 1 || !proto.Equal(got.GetSlots()[0], skill(1, 2, "qmj_a0")) {
		t.Errorf("migrated %v", got)
	}
	wantResult(t, "write", v.writeHotbar(t, char, "m1", []*pb.HotbarSlot{skill(0, 0, "qmj_a1")}, expect(settings.TargetHotbar, 3)), 0)
	if n := v.int(t, `SELECT schema_version FROM character_hotbars WHERE character_id = $1`, char); n != 2 {
		t.Errorf("schema version %d", n)
	}
}
