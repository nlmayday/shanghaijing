package world

import (
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
)

// marshCamp is test_marsh's camp_marsh_pt marker (inside safe_marsh_camp).
var marshCamp = geom.Pt{X: 11_000, Y: 52_000}

// withMapField copies the world/maps rows with field set on map id.
func withMapField(rows []map[string]any, id, field string, value any) []map[string]any {
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		cp := map[string]any{}
		for k, v := range row {
			cp[k] = v
		}
		if cp["map_id"] == id {
			cp[field] = value
		}
		out[i] = cp
	}
	return out
}

func campOn(point string) func(fixtureSource) {
	return func(src fixtureSource) {
		src.extra[mapsTable] = withMapField(src.extra[mapsTable], string(marshMap), "camp_point_id", point)
	}
}

// ISS-274①：地图配置了营地落点 camp_point_id 时，回城读完落在这个标记点上（位置事务的落点也是它），
// 不再取最近的复活点。
func TestRecallLandsOnTheConfiguredCamp(t *testing.T) {
	r := travelHarnessWith(t, campOn("camp_marsh_pt"))
	r.toMarsh()
	r.placeAt(marshMap, 9, geom.Pt{X: 45_000, Y: 50_000})
	before := len(r.reloc.list())
	r.send(&pb.Envelope{RequestId: "rc", Payload: &pb.Envelope_RecallStart{RecallStart: &pb.RecallStart{}}})
	var e entity.Entity
	for range 400 {
		r.settle(1)
		if e, _ = r.playerOn(marshMap, 9); e.Move.Pos() == marshCamp {
			break
		}
	}
	if e.Move.Pos() != marshCamp {
		t.Fatalf("recall left the player at %v, want the camp %v", e.Move.Pos(), marshCamp)
	}
	calls := r.reloc.list()[before:]
	if len(calls) != 1 || calls[0].PosXMM != int32(marshCamp.X) || calls[0].PosYMM != int32(marshCamp.Y) {
		t.Fatalf("position transactions %+v", calls)
	}
}

// ISS-274①：城内（场景类型 SAFE、没有营地落点，山海城）回城被拒，错误码 RECALL_ALREADY_IN_TOWN，
// 客户端提示“已在城中”；没有开始读条。
func TestRecallInTownRefused(t *testing.T) {
	r := travelHarness(t) // character 9 is in test_city
	r.send(&pb.Envelope{RequestId: "rc", Payload: &pb.Envelope_RecallStart{RecallStart: &pb.RecallStart{}}})
	r.settle(2)
	var code pb.ErrorCode
	for _, env := range r.dl.take("c-9") {
		if env.GetRequestId() == "rc" && env.GetError() != nil {
			code = env.GetError().GetCode()
		}
	}
	if code != pb.ErrorCode_ERROR_CODE_RECALL_ALREADY_IN_TOWN {
		t.Fatalf("recall in town: %v, want RECALL_ALREADY_IN_TOWN", code)
	}
	if e, _ := r.playerOn(cityMap, 9); e.Channel.Active() {
		t.Fatal("a channel started in town")
	}
}

// ISS-274①：camp_point_id 必须是本图的一个标记点，且在安全区内；否则装配失败。
func TestCampPointMustBeASafeMarker(t *testing.T) {
	for _, c := range []struct{ point, want string }{
		{"field_marsh_pt", "safe zone"},
		{"no_such_pt", "no marker"},
	} {
		src, maps := handoffFixture(t)
		campOn(c.point)(src)
		_, err := Assemble(src, Options{Maps: maps})
		if err == nil || !strings.Contains(err.Error(), c.point) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("camp %s: %v, want an assembly error naming it (%s)", c.point, err, c.want)
		}
	}
}
