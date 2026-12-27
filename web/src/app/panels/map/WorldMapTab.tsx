// 世界地图页（P2-C10，UI-MAP-001；04_ux/02 §4.6；02_requirements/15 §11）：
// 只显示已发现的区域、营地与界碑；未发现的区域只显示“未知区域”，不带名字与营地（显示层再过滤一遍，视图里带了也不显示）。
// 每个已发现区域标风险、关闭与容量档位（视图没给就不显示，总指挥 2026-12-27）；有费用的已激活营地有“传送”入口，打开传送确认（UI-MAP-003）。
import type { ReactElement } from "react";
import { mapText, tm } from "../../../i18n/map";
import { Button } from "../../../ui";
import { WorldChartView } from "./WorldChart";
import { MAP_SCREEN, offerOf, shownRegions, type CampView, type RegionView, type TeleportOffer, type WorldMapView } from "./map-model";

export interface WorldMapTabProps {
  readonly world: WorldMapView;
  readonly onPickTeleport: (offer: TeleportOffer) => void;
}

export function WorldMapTab({ world, onPickTeleport }: WorldMapTabProps): ReactElement {
  // 有示意图时：左边示意图，右边只列已发现区域的卡片（未发现的已画在图上的云雾里）。
  if (world.chart !== undefined) {
    return (
      <div className="map-world map-world--chart" data-screen={MAP_SCREEN.world}>
        <WorldChartView chart={world.chart} />
        <ul className="map-world__side">
          {shownRegions(world).map((r) => (r.known ? <RegionCard key={r.region.regionId} region={r.region} hideEmptyCamps={world.hideEmptyCamps === true} onPickTeleport={onPickTeleport} /> : null))}
        </ul>
      </div>
    );
  }
  return (
    <div className="map-world" data-screen={MAP_SCREEN.world}>
      <ul className="map-world__grid">
        {shownRegions(world).map((r) =>
          r.known ? (
            <RegionCard key={r.region.regionId} region={r.region} hideEmptyCamps={world.hideEmptyCamps === true} onPickTeleport={onPickTeleport} />
          ) : (
            <li key={r.regionId} className="map-region" data-region-id={r.regionId} data-known="false">
              <span className="map-region__name map-region__name--unknown">{tm("loc.ui.map.world.unknown")}</span>
              <span className="map-region__note">{tm("loc.ui.map.world.unknown_note")}</span>
            </li>
          ),
        )}
      </ul>
    </div>
  );
}

function RegionCard({ region, hideEmptyCamps, onPickTeleport }: { readonly region: RegionView; readonly hideEmptyCamps: boolean; readonly onPickTeleport: (offer: TeleportOffer) => void }): ReactElement {
  return (
    <li className="map-region" data-region-id={region.regionId} data-known="true" data-current={region.current} data-closed={region.closed}>
      <div className="map-region__head">
        <span className="map-region__name">{mapText(region.nameKey)}</span>
        {region.current ? <span className="map-region__tag map-region__tag--current">{tm("loc.ui.map.world.current")}</span> : null}
      </div>
      <div className="map-region__meta">
        {region.risk === null ? null : (
          <span className="map-risk" data-risk={region.risk}>
            {tm(`loc.ui.map.risk.${region.risk}`)}
          </span>
        )}
        {region.closed ? <span className="map-region__tag map-region__tag--closed">{tm("loc.ui.map.world.closed")}</span> : null}
        {region.load === null ? null : (
          <span className="map-region__load" data-load={region.load}>
            {tm(`loc.ui.map.load.${region.load}`)}
          </span>
        )}
      </div>
      {region.camps.length === 0 ? (
        hideEmptyCamps ? null : <p className="map-region__note">{tm("loc.ui.map.world.no_camp")}</p>
      ) : (
        <ul className="map-region__camps">
          {region.camps.map((c) => (
            <CampRow key={c.campId} region={region} camp={c} onPickTeleport={onPickTeleport} />
          ))}
        </ul>
      )}
    </li>
  );
}

function CampRow({ region, camp, onPickTeleport }: { readonly region: RegionView; readonly camp: CampView; readonly onPickTeleport: (offer: TeleportOffer) => void }): ReactElement {
  const offer = offerOf(region, camp);
  return (
    <li className="map-camp" data-camp-id={camp.campId}>
      <span className="map-camp__text">
        <span className="map-camp__name">{mapText(camp.nameKey)}</span>
        <span className="map-camp__stone" data-active={camp.waystoneActive}>
          {tm(camp.waystoneActive ? "loc.ui.map.waystone.active" : "loc.ui.map.waystone.inactive")}
        </span>
      </span>
      {offer === null ? null : <Button label={tm("loc.ui.map.teleport.open")} variant="secondary" state="idle" onPress={() => onPickTeleport(offer)} />}
    </li>
  );
}
