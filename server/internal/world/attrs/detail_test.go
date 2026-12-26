package attrs_test

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/rules/attr"
	"github.com/nlmayday/shanghaijing/server/internal/rules/item"
	"github.com/nlmayday/shanghaijing/server/internal/world/attrs"
	"github.com/nlmayday/shanghaijing/server/internal/world/entity"
	"github.com/nlmayday/shanghaijing/server/internal/world/port"
)

// The character window's breakdown comes from the recomputation itself
// (RefreshDetail) or from the settled panel on demand (Detail): same values
// as the panel, shares adding up, and every source owned by its provider.
func TestDetailFromTheSameAggregation(t *testing.T) {
	ag, e := swordsmanAt1(t)
	attrs.PutGear(e, formalItems(t), port.Gear{Version: 1, Pieces: []port.GearPiece{gearPiece("weapon", "1", "eq_lq_wpn_qm", 1)}})
	var d attrs.Detail
	if _, err := ag.RefreshDetail(e, &d); err != nil {
		t.Fatal(err)
	}
	if d.Panel.Version != e.Stats.PanelVersion {
		t.Fatalf("detail version %d, panel %d", d.Panel.Version, e.Stats.PanelVersion)
	}
	again, err := ag.Detail(e)
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range attr.AllStats() {
		v, w := d.Panel.Stats[id], again.Panel.Stats[id]
		if v.Effective != e.Stats.Values[i] || w.Effective != v.Effective || w.Adjustment != v.Adjustment {
			t.Fatalf("%s: refresh %d on demand %d panel %d", id, v.Effective, w.Effective, e.Stats.Values[i])
		}
		sum := v.Adjustment - v.Overflow // the cap row (ISS-323 ruling C)
		for _, s := range v.Sources {
			if s.Share != s.Contribution {
				t.Fatalf("%s/%s: contribution %d share %d", id, s.SourceID, s.Contribution, s.Share)
			}
			sum += s.Share
			if _, ok := d.Owners[s.SourceID]; !ok {
				t.Fatalf("%s/%s: no provider", id, s.SourceID)
			}
		}
		if sum != v.Effective {
			t.Fatalf("%s: shares add up to %d, value %d", id, sum, v.Effective)
		}
	}
	worn := false
	for _, p := range d.Owners {
		if q, ok := p.(attrs.Equipment); ok && q.Piece.InstanceID == "1" {
			worn = true
		}
	}
	if !worn {
		t.Fatalf("no source owned by the weapon: %v", d.Owners)
	}
}

func formalItems(t testing.TB) item.Params {
	t.Helper()
	load(t)
	return formal.bundle.Item.Params
}

// BenchmarkRefresh: one whole recomputation of a character with a weapon
// and a robe, unsubscribed (Refresh) and subscribed (RefreshDetail: the
// attribution and the provider map on top).
func BenchmarkRefresh(b *testing.B) {
	for _, sub := range []bool{false, true} {
		name := "unsubscribed"
		if sub {
			name = "subscribed"
		}
		b.Run(name, func(b *testing.B) {
			ag, e := swordsmanAt1(b)
			attrs.PutGear(e, formalItems(b), port.Gear{Version: 1, Pieces: []port.GearPiece{
				gearPiece("weapon", "1", "eq_lq_wpn_qm", 1), gearPiece("robe", "2", "eq_lq_robe", 1)}})
			b.ReportAllocs()
			for b.Loop() {
				e.Attrs.SetAnchors(e.Attrs.Anchors())
				if err := refreshOnce(ag, e, sub); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func refreshOnce(ag *attrs.Aggregator, e *entity.Entity, sub bool) error {
	if !sub {
		_, err := ag.Refresh(e)
		return err
	}
	var d attrs.Detail
	_, err := ag.RefreshDetail(e, &d)
	return err
}
