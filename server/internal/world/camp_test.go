package world

import (
	"log/slog"
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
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

// ISS-274①、ISS-279①：城内（夹具 test_city 填 recall_mode IN_CITY）回城被拒，错误码 RECALL_ALREADY_IN_TOWN，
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

func recallModeOn(m port.MapID, mode any) func(fixtureSource) {
	return func(src fixtureSource) {
		src.extra[mapsTable] = withMapField(src.extra[mapsTable], string(m), "recall_mode", mode)
	}
}

// recallCode starts a recall of character 9 and returns the code it was
// refused with (zero: none) and whether a channel runs on map m.
func (r *travelRig) recallCode(m port.MapID) (pb.ErrorCode, bool) {
	r.t.Helper()
	r.dl.take("c-9")
	r.send(&pb.Envelope{RequestId: "rc", Payload: &pb.Envelope_RecallStart{RecallStart: &pb.RecallStart{}}})
	r.settle(2)
	var code pb.ErrorCode
	for _, env := range r.dl.take("c-9") {
		if env.GetRequestId() == "rc" && env.GetError() != nil {
			code = env.GetError().GetCode()
		}
	}
	e, _ := r.playerOn(m, 9)
	return code, e.Channel.Active()
}

// ISS-279①（过渡做法）：没填 recall_mode 的图一律按 CAMP 处理，不看场景类型：场景类型 SAFE 而没有
// 营地的城图照常回城（落最近的复活点），不再推断为“已在城中”。
func TestRecallModeOmittedIsCamp(t *testing.T) {
	r := travelHarnessWith(t, recallModeOn(cityMap, nil)) // character 9 is in test_city (SAFE, no camp)
	if code, active := r.recallCode(cityMap); code != 0 || !active {
		t.Fatalf("recall in a SAFE map without recall_mode: code %v channel %v, want a channel", code, active)
	}
}

// ISS-279①：recall_mode FORBIDDEN 回城与归营符被拒，复用 RECALL_NOT_ALLOWED（配了营地也一样）。
func TestRecallModeForbidden(t *testing.T) {
	r := travelHarnessWith(t, func(src fixtureSource) {
		recallModeOn(marshMap, "FORBIDDEN")(src)
		campOn("camp_marsh_pt")(src)
	})
	r.toMarsh()
	r.placeAt(marshMap, 9, geom.Pt{X: 45_000, Y: 50_000})
	if code, active := r.recallCode(marshMap); code != pb.ErrorCode_ERROR_CODE_RECALL_NOT_ALLOWED || active {
		t.Fatalf("recall where forbidden: code %v channel %v", code, active)
	}
}

// ISS-279①：recall_mode CAMP 必须配 camp_point_id；取值只认 CAMP、IN_CITY、FORBIDDEN；否则装配失败。
func TestRecallModeChecksAtAssembly(t *testing.T) {
	for _, c := range []struct {
		mode any
		want string
	}{
		{"CAMP", "camp_point_id"},
		{"TOWN", "TOWN"},
	} {
		src, maps := handoffFixture(t)
		recallModeOn(marshMap, c.mode)(src)
		_, err := Assemble(src, Options{Maps: maps})
		if err == nil || !strings.Contains(err.Error(), string(marshMap)) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("recall_mode %v: %v, want an assembly error naming the map and %s", c.mode, err, c.want)
		}
	}
	src, maps := handoffFixture(t)
	recallModeOn(marshMap, "CAMP")(src)
	campOn("camp_marsh_pt")(src)
	if _, err := Assemble(src, Options{Maps: maps}); err != nil {
		t.Fatalf("CAMP with a camp point: %v", err)
	}
}

// ISS-279①（总指挥同意的过渡做法）：加载时每张没填 recall_mode 的图各记一条告警，带 map_id；填了的
// 图不记。
func TestRecallModeOmittedWarnsPerMap(t *testing.T) {
	buf := &lockedBuf{}
	travelHarnessDeps(t, nil, func(d *Deps) { d.Log = log.New(buf, slog.LevelDebug) })
	lines := map[string]int{}
	for _, line := range strings.Split(buf.String(), "\n") {
		if !strings.Contains(line, "recall_mode") {
			continue
		}
		for _, m := range []string{string(marshMap), string(cityMap), "w01"} {
			if strings.Contains(line, `"map_id":"`+m+`"`) {
				lines[m]++
			}
		}
	}
	if lines[string(marshMap)] != 1 || lines["w01"] != 1 || lines[string(cityMap)] != 0 {
		t.Fatalf("recall_mode warnings by map %v, want one each for test_marsh and w01, none for test_city:\n%s", lines, buf.String())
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
