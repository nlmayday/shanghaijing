package world

import (
	"strings"
	"testing"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/scene"
	"github.com/nlmayday/shanghaijing/server/internal/world/travel"
)

// recallRowsSource replaces the npc/recall_rules rows of the fixture.
type recallRowsSource struct {
	fixtureSource
	rows []map[string]any
}

func (s recallRowsSource) ActiveRows(table string) []map[string]any {
	if table == "npc/recall_rules" {
		return s.rows
	}
	return s.fixtureSource.ActiveRows(table)
}

// withRecallBlocked copies the formal recall rules with blocked_states of
// every row set to states.
func withRecallBlocked(src fixtureSource, states ...string) recallRowsSource {
	list := make([]any, len(states))
	for i, s := range states {
		list[i] = s
	}
	var rows []map[string]any
	for _, row := range src.ActiveRows("npc/recall_rules") {
		cp := map[string]any{}
		for k, v := range row {
			cp[k] = v
		}
		cp["blocked_states"] = list
		rows = append(rows, cp)
	}
	return recallRowsSource{fixtureSource: src, rows: rows}
}

// 工程收尾（ISS-273① 注册表推及回城，ISS-276 裁决 A）：回城规则的 blocked_states 经出口阻挡注册表解析，
// 出现未登记的状态名装配失败（与区域出口同一口径）；登记过的状态装配后交给每张图的场景。
func TestRecallBlockedStatesResolveAtAssembly(t *testing.T) {
	src, maps := handoffFixture(t)
	_, err := Assemble(withRecallBlocked(src, scene.BlockedInCombat, "GRAY_NAME"), Options{Maps: maps})
	if err == nil || !strings.Contains(err.Error(), "GRAY_NAME") || !strings.Contains(err.Error(), "recall") {
		t.Fatalf("unregistered recall blocked state: %v", err)
	}
	reg := scene.DefaultExitBlocks()
	if err := reg.Register(scene.ExitBlock{State: "GRAY_NAME", Code: pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED,
		Holds: func(*scene.Scene, *entity.Entity) bool { return false }}); err != nil {
		t.Fatal(err)
	}
	rt, err := Assemble(withRecallBlocked(src, scene.BlockedInCombat, "GRAY_NAME"), Options{Maps: maps, ExitBlocks: reg})
	if err != nil {
		t.Fatal(err)
	}
	if got := rt.recallBlocks[travel.Hotkey]; len(got) != 2 || got[0].State != scene.BlockedInCombat || got[1].State != "GRAY_NAME" {
		t.Fatalf("recall key blocks %+v", got)
	}
}
