// 区域地图页（P2-C10，UI-MAP-002；04_ux/02 §4.6；02_requirements/15 §11；02_requirements/09 §7）：
// 左边是放大的小地图（同一个 MiniMap 组件：地形底、阻挡、营地、自己的朝向箭头），右边按类列出地点。
// 只画白名单里的地点（出入口、复活点、任务目标、营地、界碑）；敌对玩家、稀有怪、隐蔽资源即使在视图里也过滤掉，
// 也不画视野内的实时实体点（区域地图不显示敌对玩家实时坐标）。撤离点在 P4 洞天加入。
import type { ReactElement } from "react";
import { mapText, tm } from "../../../i18n/map";
import { MiniMap } from "../hud/MiniMap";
import { hasHudCopy, lookupHudCopy } from "../../../i18n/hud";
import { bossStatusText, labelledMarksOf, MAP_SCREEN, pointLabel, shownPoints, SHOWN_POINT_KINDS, type RegionBossRow, type RegionMapView } from "./map-model";

/** 妖王一组（P2-C15）：名字与刷新状态，没有位置（区域地图不给首领坐标）。 */
function BossGroup({ bosses }: { readonly bosses: readonly RegionBossRow[] }): ReactElement | null {
  if (bosses.length === 0) return null;
  const now = Date.now();
  return (
    <div className="map-area__group" data-kind="boss">
      <dt className="map-area__kind" data-legend="boss">
        {tm("loc.ui.map.boss.title")}
      </dt>
      {bosses.map((b) => (
        <dd key={b.poolId} className="map-area__point map-area__boss" data-point-id={b.poolId} data-state={b.state}>
          <span>{hasHudCopy(b.nameKey) ? lookupHudCopy(b.nameKey) : ""}</span>
          <span className="map-area__boss-state">{bossStatusText(b, now)}</span>
        </dd>
      ))}
    </div>
  );
}

export function RegionMapTab({ region }: { readonly region: RegionMapView }): ReactElement {
  const points = shownPoints(region.points);
  return (
    <div className="map-area" data-screen={MAP_SCREEN.region}>
      <div className="map-area__map">
        <MiniMap shape={region.shape} self={region.self} facingMdeg={region.facingMdeg} dots={[]} marks={labelledMarksOf(points, region.self, region.shape.widthM)} variant="region" />
      </div>
      <section className="map-area__side" aria-label={tm("loc.ui.map.region.points")}>
        <h3 className="map-area__name">{mapText(region.nameKey)}</h3>
        {region.risk === null ? null : (
          <p className="map-risk" data-risk={region.risk}>
            {tm("loc.ui.map.region.risk", { risk: tm(`loc.ui.map.risk.${region.risk}`) })}
          </p>
        )}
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
          <BossGroup bosses={region.bosses ?? []} />
        </dl>
      </section>
    </div>
  );
}
