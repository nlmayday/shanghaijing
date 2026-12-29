// 世界页的 NPC 交互流程（P2-C14）：交互状态 → 服务菜单面板；只有一项可用服务时跳过菜单直接打开；
// 选中服务打开对应资产窗口（带 NPC 与商店 ID）；NPC 离开或自己倒下时关掉从 NPC 打开的窗口。
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { NpcServiceMenu } from "../../gen/shj/v1/world_npc_pb";
import { autoOpenRow, menuRows, type NpcMenuRow } from "../../app/panels/npc/npc-menu-model";
import type { WorldStore } from "../../state/world";
import type { PositionMm } from "../../state/world/types";
import npcConfig from "./npc-config.json";
import type { GameWindowsState } from "../GameWindows";
import { npcMenuShown, type NpcInteraction, type NpcPhase } from "./npc-interaction";
import { clientSupports, routeService } from "./npc-route";
import { useNpcWindows, type NpcWindows } from "./use-npc-windows";

export interface NpcFlow {
  readonly phase: NpcPhase;
  readonly windows: NpcWindows;
  /** 当前 NPC 的 npc_id（面板标题）；没有为空串。 */
  readonly npcId: string;
  readonly panelShown: boolean;
  readonly supports: ReturnType<typeof clientSupports>;
  /** 交给世界会话的 onNpcChange。 */
  readonly onChange: (phase: NpcPhase) => void;
  choose(row: NpcMenuRow, menu: NpcServiceMenu): void;
  close(): void;
  retry(): void;
}

const IDLE: NpcPhase = { kind: "idle" };

/** selfPosition：自己此刻的预测位置，用来判断是否走出服务距离（ISS-373）；不给就不按距离关。 */
export function useNpcFlow(gameWindows: GameWindowsState, interaction: () => NpcInteraction | null, store: WorldStore | null, selfPosition?: () => PositionMm | null): NpcFlow {
  const [phase, setPhase] = useState<NpcPhase>(IDLE);
  const windows = useNpcWindows(gameWindows);
  const supports = useMemo(() => clientSupports(gameWindows.flags), [gameWindows.flags]);
  const { open, prune } = windows;

  const choose = useCallback(
    (row: NpcMenuRow, menu: NpcServiceMenu): void => {
      const request = routeService(row, menu);
      if (request === null) return;
      open(request);
      interaction()?.dismiss();
    },
    [open, interaction],
  );

  // 只有一项可用服务且没有被挡的：跳过菜单直接打开。
  useEffect(() => {
    if (phase.kind !== "menu") return;
    const row = autoOpenRow(menuRows(phase.menu, supports), phase.menu);
    if (row !== null) choose(row, phase.menu);
  }, [phase, supports, choose]);

  // 世界状态变化时检查；走路时状态不一定变，另按 rangeCheckMs 定时检查服务距离。
  const selfRef = useRef(selfPosition);
  selfRef.current = selfPosition;
  useEffect(() => {
    if (store === null) return undefined;
    const check = (): void => prune(store.get(), selfRef.current?.() ?? null);
    const unsubscribe = store.subscribe(check);
    const timer = setInterval(check, npcConfig.rangeCheckMs);
    return () => {
      unsubscribe();
      clearInterval(timer);
    };
  }, [store, prune]);

  const autoOpens = phase.kind === "menu" && autoOpenRow(menuRows(phase.menu, supports), phase.menu) !== null;
  const npcId = phase.kind === "idle" ? "" : phase.kind === "menu" ? phase.menu.npcId : (store?.get().entities.get(phase.npcId)?.npcId ?? "");
  return {
    phase,
    windows,
    npcId,
    panelShown: npcMenuShown(phase) && !autoOpens,
    supports,
    onChange: setPhase,
    choose,
    close: () => interaction()?.dismiss(),
    retry: () => {
      if (phase.kind !== "idle") interaction()?.click(phase.npcId);
    },
  };
}
