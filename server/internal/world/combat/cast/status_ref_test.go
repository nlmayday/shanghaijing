package cast_test

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/world/combat/cast"
)

// badStatusSource is the formal configuration with one effects row
// pointing at a status the dictionary does not register.
type badStatusSource struct {
	bind.Source
	effect, status string
}

func (s badStatusSource) ActiveRows(table string) []map[string]any {
	rows := s.Source.ActiveRows(table)
	if table != "skill/effects" {
		return rows
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		if fmt.Sprint(r["id"]) == s.effect {
			r = maps.Clone(r)
			r["status_id"] = s.status
		}
		out = append(out, r)
	}
	return out
}

// A status ID not registered in the status dictionary in the skill
// configuration fails the load (05 §7.0.1 "未登记状态不得进入正式配置").
func TestBookRefusesUnregisteredStatus(t *testing.T) {
	book(t)
	src := badStatusSource{Source: formal.snap, effect: "qmj_a2_super_armor", status: "no_such_status"}
	if _, err := cast.NewBook(src, formal.b, formal.kit); err == nil || !strings.Contains(err.Error(), "no_such_status") {
		t.Fatalf("book with an unregistered status: err %v, want a load failure naming it", err)
	}
}
