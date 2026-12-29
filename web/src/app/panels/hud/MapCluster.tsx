import { useState, type ReactElement, type ReactNode } from "react";
import { hasCopy, lookupCopy } from "../../../i18n";
import { th } from "../../../i18n/hud";
import { baseMapId } from "../../../state/world/map-id";
import config from "./hud-config.json";
import { useHudKeys } from "./hud-keys";
import { RecallIcon } from "./hud-icons";
import { SystemIcon } from "./hud-system-icons";
import { HUD_ART, HudArt } from "./HudArt";
import type { HudIconRenderer, HudMapMark, HudMapShape, HudView } from "./hud-types";
import { Slot } from "./HudSlot";
import { MiniMap } from "./MiniMap";
import { NetBadge } from "./NetStatus";
import { ReasonButton } from "./ReasonButton";

export interface MapClusterProps {
  readonly view: HudView;
  readonly map: HudMapShape;
  readonly marks?: readonly HudMapMark[];
  readonly onOpenMap?: () => void;
  readonly onRecall?: () => void;
  /** 教学白名单：小地图（含地图名、坐标与地图按钮）、网络、回城各自是否显示。 */
  readonly show: { readonly minimap: boolean; readonly net: boolean; readonly recall: boolean };
  /** 小地图外圈图片（资源清单按 ID 懒加载）；不给或图没到时用 CSS 圆框。 */
  readonly icon?: HudIconRenderer;
}

const ZOOMS: readonly number[] = config.minimapZoomLevels;

/** 地图名：主文案表 loc.world.map.<地图 ID>（试验场实例去掉 #rN 后缀按原图）；没有快照或没有文案时显示“未知地图”。 */
export function mapName(mapId: string): string {
  const key = `loc.world.map.${baseMapId(mapId)}`;
  return mapId !== "" && hasCopy(key) ? lookupCopy(key) : th("loc.ui.hud.map.name_unknown");
}

/** 给了打开地图的回调时，小地图整块是一个按钮（名字带地图快捷键）；没给时原样。 */
function MapOpener({ onOpen, children }: { readonly onOpen: (() => void) | undefined; readonly children: ReactNode }): ReactElement {
  const keys = useHudKeys();
  if (onOpen === undefined) return <>{children}</>;
  return (
    <button type="button" className="hud-map-open" aria-label={th("loc.ui.hud.minimap.open", { key: keys.slots.map })} onClick={onOpen}>
      {children}
    </button>
  );
}

function ZoomButtons({ level, setLevel }: { readonly level: number; readonly setLevel: (n: number) => void }): ReactElement {
  const atMax = level >= ZOOMS.length - 1;
  const atMin = level <= 0;
  return (
    <>
      <Slot id="map-zoom-in">
        <ReasonButton round label={th("loc.ui.hud.map.zoom_in")} icon={<SystemIcon id="zoom-in" />} onPress={() => setLevel(level + 1)} {...(atMax ? { disabledReason: th("loc.ui.hud.map.zoom_max") } : {})} />
      </Slot>
      <Slot id="map-zoom-out">
        <ReasonButton round label={th("loc.ui.hud.map.zoom_out")} icon={<SystemIcon id="zoom-out" />} onPress={() => setLevel(level - 1)} {...(atMin ? { disabledReason: th("loc.ui.hud.map.zoom_min") } : {})} />
      </Slot>
    </>
  );
}

function MapInfo({ view }: { readonly view: HudView }): ReactElement {
  const coords = view.self === null ? th("loc.ui.hud.net.unknown") : th("loc.ui.hud.map.coords", { x: Math.floor(view.selfPos.x), y: Math.floor(view.selfPos.y) });
  return (
    <div className="hud-map-info" data-testid="hud-map-info">
      <span className="hud-map-info__coords" data-testid="hud-map-coords">
        {coords}
      </span>
      <span className="hud-map-info__line">{th("loc.ui.hud.map.line", { n: config.defaultLine })}</span>
    </div>
  );
}

// 右上小地图（DEC-2026-167 方案 C）：鎏金圆框，上方地图名牌，右上延迟（信号格＋毫秒），下沿坐标与线路，
// 圆框左侧一列圆形按钮（放大、缩小、世界地图、回城）；没有功能的位置先不放。
export function MapCluster({ view, map, marks, onOpenMap, onRecall, show, icon }: MapClusterProps): ReactElement {
  const keys = useHudKeys();
  const [level, setLevel] = useState(config.minimapDefaultLevel);
  const zoom = ZOOMS[Math.min(level, ZOOMS.length - 1)] ?? 1;
  return (
    <>
      {show.minimap ? (
        <>
          <Slot id="map-name">
            <div className="hud-map-name" data-testid="hud-map-name">
              {mapName(view.mapId)}
            </div>
          </Slot>
          <Slot id="minimap">
            <div className="hud-map-ring" data-phase={view.phase}>
              <MapOpener onOpen={onOpenMap}>
                <MiniMap shape={map} self={view.selfPos} facingMdeg={view.selfFacingMdeg} dots={view.dots} questPoints={view.questPoints ?? []} zoom={zoom} {...(marks !== undefined ? { marks } : {})} />
              </MapOpener>
              {icon !== undefined ? <HudArt id={HUD_ART.minimapRing} slot="minimap-ring" icon={icon} /> : null}
            </div>
          </Slot>
          <Slot id="map-info">
            <MapInfo view={view} />
          </Slot>
          <ZoomButtons level={level} setLevel={setLevel} />
          <Slot id="map-world">
            <ReasonButton
              round
              label={th("loc.ui.hud.map.world", { key: keys.slots.map })}
              icon={<SystemIcon id="world" />}
              onPress={() => onOpenMap?.()}
              {...(onOpenMap === undefined ? { disabledReason: th("loc.ui.hud.map.world_closed") } : {})}
            />
          </Slot>
        </>
      ) : null}
      {onRecall !== undefined && show.recall ? (
        <Slot id="recall">
          <ReasonButton round label={th("loc.ui.hud.recall.button", { key: keys.slots.recall })} icon={<RecallIcon />} onPress={onRecall} />
        </Slot>
      ) : null}
      {show.net ? (
        <Slot id="net">
          <NetBadge level={view.net} link={view.link} />
        </Slot>
      ) : null}
    </>
  );
}
