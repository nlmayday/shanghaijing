// 区域地图页（P2-C10，UI-MAP-002；04_ux/02 §4.6；02_requirements/15 §11；02_requirements/09 §7）：
// 左边是放大的小地图（同一个 MiniMap 组件：地形底、阻挡、营地、自己的朝向箭头），右边按类列出地点。
// 只画白名单里的地点（出入口、复活点、任务目标、营地、界碑）；敌对玩家、稀有怪、隐蔽资源即使在视图里也过滤掉，
// 也不画视野内的实时实体点（区域地图不显示敌对玩家实时坐标）。撤离点在 P4 洞天加入。
import type { ReactElement } from "react";
import { mapText, tm } from "../../../i18n/map";
import { MiniMap } from "../hud/MiniMap";
import { labelledMarksOf, MAP_SCREEN, pointLabel, shownPoints, SHOWN_POINT_KINDS, type RegionMapView } from "./map-model";

export function RegionMapTab({ region }: { readonly region: RegionMapView }): ReactElement {
  const points = shownPoints(region.points);
  return (
    <div className="map-area" data-screen={MAP_SCREEN.region}>
      <div className="map-area__map">
        <MiniMap shape={region.shape} self={region.self} facingMdeg={region.facingMdeg} dots={[]} marks={labelledMarksOf(points)} variant="region" />
      </div>
      <section className="map-area__side" aria-label={tm("loc.ui.map.region.points")}>
        <h3 className="map-area__name">{mapText(region.nameKey)}</h3>
        <p className="map-risk" data-risk={region.risk}>
          {tm("loc.ui.map.region.risk", { risk: tm(`loc.ui.map.risk.${region.risk}`) })}
        </p>
        <dl className="map-area__list">
          {SHOWN_POINT_KINDS.map((kind) => {
            const rows = points.filter((p) => p.kind === kind);
            if (rows.length === 0) return null;
            return (
              <div key={kind} className="map-area__group" data-kind={kind}>
                <dt className="map-area__kind" data-legend={kind}>
                  {tm(`loc.ui.map.point.${kind}`)}
                </dt>
                {rows.map((p) => (
                  <dd key={p.pointId} className="map-area__point" data-point-id={p.pointId}>
                    {pointLabel(p)}
                  </dd>
                ))}
              </div>
            );
          })}
        </dl>
      </section>
    </div>
  );
}
