// 游戏页里的地图窗口（P2-C10 世界接线，懒加载分包）：有服务端地图视图（P2-S07h）按视图画（server-map-view.ts），
// 视图到达前取当前地图的烘焙数据（bake-map-view.ts）。界碑不是传送入口（ISS-281），窗口里没有传送按钮，传送在驿站 NPC 处。
import { useEffect, useMemo, useState, type ReactElement } from "react";
import type { BakedMap } from "../../../world/predict/bake-types";
import config from "../hud/hud-config.json";
import type { HudMapShape } from "../hud/hud-types";
import type { WindowProps } from "../../../ui";
import { regionMapOf, worldMapOf } from "./bake-map-view";
import { MapWindow } from "./MapWindow";
import type { MapTab, RegionBossRow, RegionMapView, WorldMapView } from "./map-model";
import { inAnyRegion, regionMapFromView, worldMapFromView, type ObjectiveKeys, type SeenWaystone } from "./server-map-view";
import type { MapViewState } from "../../../state/world/map-view";

/** 服务端地图视图与视野里的界碑；视图没到为 null。 */
export interface ServerMapSource {
  readonly view: MapViewState;
  readonly seen: readonly SeenWaystone[];
  /** 已接任务的目标文案键（任务:目标），任务标记据此写名字；不给写通用的“任务目标”。 */
  readonly objectiveKeys?: ObjectiveKeys;
}

export interface GameMapWindowProps {
  readonly bake: BakedMap;
  readonly shape: HudMapShape;
  /** 自己此刻的位置（米）与朝向（毫度）；窗口开着时按 HUD 的刷新间隔取。 */
  readonly readSelf: () => { readonly x: number; readonly y: number; readonly facingMdeg?: number };
  /** 已发现的地图（服务端下发）；窗口打开时与换图（烘焙变了）时取。不给按只知道当前图。 */
  readonly readDiscovered?: () => readonly string[];
  /** 本图妖王刷新状态（P2-C15，服务端 RegionBossWindow）；按 HUD 刷新间隔取。不给不显示。 */
  readonly readBosses?: () => readonly RegionBossRow[];
  /** 服务端地图视图（P2-S07h）；按 HUD 刷新间隔取，不给或为 null 时按烘焙数据画。 */
  readonly readMapView?: () => ServerMapSource | null;
  readonly initial: WindowProps["initial"];
  readonly onClose: () => void;
}

const IDLE = { state: "idle" } as const;
const noop = (): void => undefined;

function useSelf(read: GameMapWindowProps["readSelf"]): ReturnType<GameMapWindowProps["readSelf"]> {
  const [self, setSelf] = useState(read);
  useEffect(() => {
    const timer = window.setInterval(() => {
      const next = read();
      setSelf((prev) => (prev.x === next.x && prev.y === next.y && prev.facingMdeg === next.facingMdeg ? prev : next));
    }, config.pollMs);
    return () => window.clearInterval(timer);
  }, [read]);
  return self;
}

const NO_BOSSES: readonly RegionBossRow[] = [];
const noBosses = (): readonly RegionBossRow[] => NO_BOSSES;

/** 妖王行按刷新间隔重取；内容没变（逐项比较）时沿用旧数组，不重画。 */
function useBosses(read: () => readonly RegionBossRow[]): readonly RegionBossRow[] {
  const [rows, setRows] = useState(read);
  useEffect(() => {
    const same = (a: readonly RegionBossRow[], b: readonly RegionBossRow[]): boolean =>
      a.length === b.length && a.every((r, i) => { const o = b[i]; return o !== undefined && r.poolId === o.poolId && r.state === o.state && r.opensAtMs === o.opensAtMs && r.closesAtMs === o.closesAtMs; });
    const timer = window.setInterval(() => {
      const next = read();
      setRows((prev) => (same(prev, next) ? prev : next));
    }, config.pollMs);
    return () => window.clearInterval(timer);
  }, [read]);
  return rows;
}

const noView = (): ServerMapSource | null => null;

/** 地图视图按刷新间隔重取；视图与视野界碑都是同一份（状态不可变，引用相同即没变）时不重画。 */
function useMapSource(read: () => ServerMapSource | null): ServerMapSource | null {
  const [src, setSrc] = useState(read);
  useEffect(() => {
    const timer = window.setInterval(() => {
      const next = read();
      setSrc((prev) => (prev?.view === next?.view && prev?.seen === next?.seen && prev?.objectiveKeys === next?.objectiveKeys ? prev : next));
    }, config.pollMs);
    return () => window.clearInterval(timer);
  }, [read]);
  return src;
}

export default function GameMapWindow({ bake, shape, readSelf, readDiscovered, readBosses, readMapView, initial, onClose }: GameMapWindowProps): ReactElement {
  const self = useSelf(readSelf);
  const bosses = useBosses(readBosses ?? noBosses);
  const source = useMapSource(readMapView ?? noView);
  // ISS-372（总指挥裁定）：按 M 与小地图旁的地图按钮都直接开区域页；每次打开都回区域页，不在任何区域时退回世界页。
  const [initialTab] = useState((): MapTab => (source === null || inAnyRegion(source.view) ? "region" : "world"));
  const world = useMemo((): WorldMapView => {
    const discovered = readDiscovered?.() ?? [];
    return source === null ? worldMapOf(bake, discovered) : worldMapFromView(source.view, bake.mapId, discovered);
  }, [bake, readDiscovered, source]);
  const region = useMemo((): RegionMapView => {
    const base = source === null ? regionMapOf(bake, shape, self) : regionMapFromView(source.view, bake, shape, self, source.seen, source.objectiveKeys);
    return { ...base, bosses };
  }, [bake, shape, self, bosses, source]);
  return <MapWindow phase="ready" initialTab={initialTab} world={world} region={region} teleportBlock={null} teleport={IDLE} initial={initial} onClose={onClose} onTeleport={noop} onDecision={noop} />;
}
