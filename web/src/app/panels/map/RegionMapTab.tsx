// 区域地图页（P2-C10，UI-MAP-002；04_ux/02 §4.6；02_requirements/15 §11；02_requirements/09 §7）：
// 左边是放大的小地图（同一个 MiniMap 组件：地形底、阻挡、营地、自己的朝向箭头），右边按类列出地点。
// 只画白名单里的地点（出入口、复活点、任务目标、营地、界碑）；敌对玩家、稀有怪、隐蔽资源即使在视图里也过滤掉，
// 也不画视野内的实时实体点（区域地图不显示敌对玩家实时坐标）。撤离点在 P4 洞天加入。
// 有手绘区域底图的图（region-art.json）按资源清单懒加载底图垫在标记下面；图没到或没有底图时照旧画色块。
import type { CSSProperties, ReactElement } from "react";
import { mapText, tm } from "../../../i18n/map";
import { MiniMap, type MiniMapArt } from "../hud/MiniMap";
import { rid } from "../../../assets/manifest";
import { useImageAsset } from "../../../assets/react";
import { artRectOf, regionArtOf, type RegionArtSpec } from "./region-art";
import { hasHudCopy, lookupHudCopy } from "../../../i18n/hud";
import { bossStatusText, labelledMarksOf, MAP_SCREEN, pointLabel, shownPoints, SHOWN_POINT_KINDS, type RegionBossRow, type RegionMapView } from "./map-model";

/** 没有底图的图也要调同一个 hook（hook 不能按条件调用）：借世界总览的 ID，结果不用。 */
const NO_ART = "ENV_WORLD_OVERVIEW_ART_V001";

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

/** 有底图的图：底图加载好了给 MiniMapArt，没到（或是占位）为 undefined。 */
function useRegionArt(spec: RegionArtSpec | null): MiniMapArt | undefined {
  const id = rid(spec?.id ?? NO_ART);
  const asset = useImageAsset(id);
  if (spec === null || asset.status !== "ready" || asset.placeholder) return undefined;
  return { id: spec.id, src: asset.value.src, rect: artRectOf(spec) };
}

export function RegionMapTab({ region }: { readonly region: RegionMapView }): ReactElement {
  const points = shownPoints(region.points);
  const art = useRegionArt(regionArtOf(region.mapId));
  return (
    <div className="map-area" data-screen={MAP_SCREEN.region}>
      <div className="map-area__map" style={{ "--map-aspect": `${region.shape.widthM} / ${region.shape.heightM}` } as CSSProperties}>
        <MiniMap shape={region.shape} self={region.self} facingMdeg={region.facingMdeg} dots={[]} marks={labelledMarksOf(points, region.self, region.shape)} variant="region" art={art} />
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
