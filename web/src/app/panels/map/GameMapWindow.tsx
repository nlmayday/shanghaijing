// 游戏页里的地图窗口（P2-C10 世界接线，懒加载分包）：地图视图合同落地前取当前地图的烘焙数据（bake-map-view.ts）。
// 传送合同没有落地：视图里没有费用与已激活界碑，所以不出现传送入口；传送确认与命令随地图合同接入。
import { useEffect, useMemo, useState, type ReactElement } from "react";
import type { BakedMap } from "../../../world/predict/bake-types";
import config from "../hud/hud-config.json";
import type { HudMapShape } from "../hud/hud-types";
import type { WindowProps } from "../../../ui";
import { regionMapOf, worldMapOf } from "./bake-map-view";
import { MapWindow } from "./MapWindow";

export interface GameMapWindowProps {
  readonly bake: BakedMap;
  readonly shape: HudMapShape;
  /** 自己此刻的位置（米）与朝向（毫度）；窗口开着时按 HUD 的刷新间隔取。 */
  readonly readSelf: () => { readonly x: number; readonly y: number; readonly facingMdeg?: number };
  /** 已发现的地图（服务端下发）；窗口打开时与换图（烘焙变了）时取。不给按只知道当前图。 */
  readonly readDiscovered?: () => readonly string[];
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

export default function GameMapWindow({ bake, shape, readSelf, readDiscovered, initial, onClose }: GameMapWindowProps): ReactElement {
  const self = useSelf(readSelf);
  const world = useMemo(() => worldMapOf(bake, readDiscovered?.() ?? []), [bake, readDiscovered]);
  const region = useMemo(() => regionMapOf(bake, shape, self), [bake, shape, self]);
  return <MapWindow phase="ready" world={world} region={region} teleportBlock={null} teleport={IDLE} initial={initial} onClose={onClose} onTeleport={noop} onDecision={noop} />;
}
