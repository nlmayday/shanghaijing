package check

import (
	"fmt"
	"math"
	"regexp"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/mapsrc"
	"github.com/nlmayday/shanghaijing/server/internal/rules/geom"
)

// ExtraSpawnBand (ISS-371, 总指挥 2026-12-28): the minimap draws every
// spawn band circle (map source spawn_circles), so each fixed spawn point
// of a band lies inside it: point centre to band centre plus
// WORLD-MAP-RULES-V1/map_rules.spawn_band_point_margin_m is at most the
// band radius. A band is a spawn circle some other spawn circle extends
// with _<number> (sp_qh_c → sp_qh_c_01 … _18, the naming the normal
// spawn_groups points follow, P1-D04 / ISS-305④); a point belongs to the
// band its ID extends. Every map source is checked, sample maps included.
const ExtraSpawnBand = "CFG-X-SPAWN-BAND"

// SpawnBandMarginParam is the margin (WORLD-MAP-RULES-V1).
const SpawnBandMarginParam = "map_rules.spawn_band_point_margin_m"

var bandPointID = regexp.MustCompile(`^(.+)_[0-9]+$`)

func spawnBandBatch() []Check {
	return []Check{
		{ID: ExtraSpawnBand, Title: "刷怪带圈框住带里每个固定刷新点（点圆心到带心距离加 map_rules.spawn_band_point_margin_m 不超过带圈半径；点按 <带 ID>_<编号> 归带；ISS-371，总指挥 2026-12-28）",
			Level: LevelBlocking, Domains: []string{"world"}, Run: checkSpawnBands, Requires: requireMaps, Extra: true},
	}
}

// SpawnBand is one band circle of a map and its fixed points.
type SpawnBand struct {
	Map, ID string
	Circle  mapsrc.Circle
	Points  []string
}

// SpawnBands lists the band circles of every map, in map and ID order.
func SpawnBands(set *mapsrc.Set) []SpawnBand {
	var out []SpawnBand
	for _, mid := range set.IDs() {
		m, _ := set.Map(mid)
		ids := m.SpawnCircleIDs()
		byBand := map[string][]string{}
		for _, id := range ids {
			if sub := bandPointID.FindStringSubmatch(id); sub != nil {
				byBand[sub[1]] = append(byBand[sub[1]], id)
			}
		}
		for _, id := range ids {
			if pts := byBand[id]; len(pts) > 0 {
				c, _ := m.Circle(id)
				out = append(out, SpawnBand{Map: mid, ID: id, Circle: c, Points: pts})
			}
		}
	}
	return out
}

func checkSpawnBands(c *Context) []Finding {
	margin, err := spawnBandMargin(c)
	if err != nil {
		return []Finding{{Check: ExtraSpawnBand, File: questAggroParamSet, Message: err.Error(), Blocking: true}}
	}
	var out []Finding
	for _, b := range SpawnBands(c.Maps) {
		m, _ := c.Maps.Map(b.Map)
		centre := geom.Pt{X: b.Circle.X, Y: b.Circle.Y}
		reach := b.Circle.R - margin
		for _, id := range b.Points {
			p, _ := m.Circle(id)
			d2 := geom.Dist2(centre, geom.Pt{X: p.X, Y: p.Y})
			if reach >= 0 && d2 <= reach*reach {
				continue
			}
			d := sqrtMM(d2)
			out = append(out, Finding{Check: ExtraSpawnBand, File: m.File, Row: b.Map, Path: "/spawn_circles/" + id, Blocking: true,
				Message: fmt.Sprintf("map %s band %s (%s, %s) r %s m: point %s at %s m + %s %s m = %s m, more than %s m",
					b.Map, b.ID, aggroMetres(b.Circle.X), aggroMetres(b.Circle.Y), aggroMetres(b.Circle.R), id,
					aggroMetres(d), SpawnBandMarginParam, aggroMetres(margin), aggroMetres(d+margin), aggroMetres(b.Circle.R))})
		}
	}
	return out
}

func spawnBandMargin(c *Context) (int64, error) {
	ps, ok := c.Snap.ParamSet(questAggroParamSet)
	if !ok {
		return 0, fmt.Errorf("parameter set %s missing or rejected by its schema: it holds %s", questAggroParamSet, SpawnBandMarginParam)
	}
	p, ok := ps.Params[SpawnBandMarginParam]
	if !ok {
		return 0, fmt.Errorf("%s: parameter %s missing", questAggroParamSet, SpawnBandMarginParam)
	}
	mm, ok := mapsrc.MM(p.Value)
	if !ok || mm < 0 {
		return 0, fmt.Errorf("%s: parameter %s is not a metre value", questAggroParamSet, SpawnBandMarginParam)
	}
	return mm, nil
}

// sqrtMM is √d2 rounded to the millimetre, for the report.
func sqrtMM(d2 int64) int64 { return int64(math.Round(math.Sqrt(float64(d2)))) }
