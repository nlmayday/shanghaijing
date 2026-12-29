package assetview

import (
	"testing"
	"time"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// P2-S07i: the instance view carries items.acquired_at as Unix ms; a row
// without one (rows from before 00054, never held) is 0, "unknown, not new".
func TestInstanceViewAcquiredAt(t *testing.T) {
	at := time.Date(2026, 12, 29, 8, 0, 0, 123_000_000, time.UTC)
	for _, c := range []struct {
		name string
		acq  *time.Time
		want int64
	}{{"held", &at, at.UnixMilli()}, {"unknown", nil, 0}} {
		row := itemRow{id: 9, kind: "EQUIPMENT", template: "eq_sword", binding: "UNBOUND", source: "STORE",
			location: "BAG", created: at.Add(-time.Hour), acquired: c.acq}
		v := &pb.AssetViewSync{}
		if err := row.place(nil, v); err != nil {
			t.Fatal(err)
		}
		if len(v.Items) != 1 || v.Items[0].GetAcquiredAtUnixMs() != c.want {
			t.Errorf("%s: view %+v, want acquired %d", c.name, v.Items, c.want)
		}
	}
}
