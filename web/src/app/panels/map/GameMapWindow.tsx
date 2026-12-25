// 游戏页里的地图窗口（P2-C10 世界接线，懒加载分包）：地图视图合同落地前取当前地图的烘焙数据（bake-map-view.ts）。
// 传送合同没有落地：视图里没有费用与已激活界碑，所以不出现传送入口；传送确认与命令随地图合同接入。
import { useEffect, useMemo, useState, type ReactElement } from "react";
import type { BakedMap } from "../../../world/predict/bake-types";
import config from "../hud/hud-config.json";
import type { HudMapShape } from "../hud/hud-types";
import type { WindowProps } from "../../../ui";
import { regionMapOf, worldMapOf } from "./bake-map-view";
import { MapWindow } from "./MapWindow";
import type { RegionBossRow } from "./map-model";

export interface GameMapWindowProps {
  readonly bake: BakedMap;
  readonly shape: HudMapShape;
  /** 自己此刻的位置（米）与朝向（毫度）；窗口开着时按 HUD 的刷新间隔取。 */
  readonly readSelf: () => { readonly x: number; readonly y: number; readonly facingMdeg?: number };
  /** 已发现的地图（服务端下发）；窗口打开时与换图（烘焙变了）时取。不给按只知道当前图。 */
  readonly readDiscovered?: () => readonly string[];
  /** 本图妖王刷新状态（P2-C15，服务端 RegionBossWindow）；按 HUD 刷新间隔取。不给不显示。 */
  readonly readBosses?: () => readonly RegionBossRow[];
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

export default function GameMapWindow({ bake, shape, readSelf, readDiscovered, readBosses, initial, onClose }: GameMapWindowProps): ReactElement {
  const self = useSelf(readSelf);
  const bosses = useBosses(readBosses ?? noBosses);
  const world = useMemo(() => worldMapOf(bake, readDiscovered?.() ?? []), [bake, readDiscovered]);
  const region = useMemo(() => ({ ...regionMapOf(bake, shape, self), bosses }), [bake, shape, self, bosses]);
  return <MapWindow phase="ready" world={world} region={region} teleportBlock={null} teleport={IDLE} initial={initial} onClose={onClose} onTeleport={noop} onDecision={noop} />;
}
