// @vitest-environment jsdom
// 世界页的 NPC 交互流程（P2-C14）：菜单只有一项可用服务时跳过菜单直接打开；选服务后打开对应窗口并关掉菜单。
import { npcName } from "../../i18n/npc";
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { NpcServiceClosedReason, NpcServiceEntrySchema, NpcServiceMenuSchema, NpcServiceType } from "../../gen/shj/v1/world_npc_pb";
import type { AssetWindowFlags } from "../asset-windows";
import { useGameWindows } from "../GameWindows";
import type { NpcInteraction, NpcPhase } from "./npc-interaction";
import { useNpcFlow } from "./use-npc-flow";

const NPC = 42n;
const ON: AssetWindowFlags = { bag: true, character: true, warehouse: true, shop: true, teleport: true, realm: false, quest: false };
const entry = (init: MessageInitShape<typeof NpcServiceEntrySchema>) => create(NpcServiceEntrySchema, { open: true, ...init });
const menuPhase = (...services: ReturnType<typeof entry>[]): NpcPhase => ({ kind: "menu", npcId: NPC, menu: create(NpcServiceMenuSchema, { npcEntityId: NPC, npcId: "npc_fx_merchant", services }) });

function rig(flags: AssetWindowFlags = ON) {
  const dismiss = vi.fn();
  const click = vi.fn();
  const fake: Pick<NpcInteraction, "dismiss" | "click"> = { dismiss, click };
  const interaction = (): NpcInteraction => ({ ...fake, receive: vi.fn(), walkEnded: vi.fn(), cancel: vi.fn(), tick: vi.fn(), state: () => ({ kind: "idle" }) });
  const hook = renderHook(() => {
    const windows = useGameWindows(false, flags);
    return { windows, flow: useNpcFlow(windows, interaction, null) };
  });
  return { hook, dismiss, click };
}

describe("NPC 交互流程", () => {
  it("只有一项可用服务（仓库）：不显示菜单，直接打开仓库并关掉菜单", () => {
    const { hook, dismiss } = rig();
    act(() => hook.result.current.flow.onChange(menuPhase(entry({ serviceId: "svc_wh", type: NpcServiceType.WAREHOUSE }))));
    expect([...hook.result.current.windows.open]).toEqual(["warehouse"]);
    expect(hook.result.current.flow.windows.context.warehouse).toBe(NPC);
    expect(dismiss).toHaveBeenCalled();
  });

  it("有被挡的服务：显示菜单，不自动打开", () => {
    const { hook, dismiss } = rig();
    const blocked = entry({ serviceId: "svc_bb", type: NpcServiceType.BUYBACK, open: false, closedReason: NpcServiceClosedReason.BLOCKED, blockCode: ErrorCode.WORLD_IN_COMBAT });
    act(() => hook.result.current.flow.onChange(menuPhase(entry({ serviceId: "svc_wh", type: NpcServiceType.WAREHOUSE }), blocked)));
    expect(hook.result.current.flow.panelShown).toBe(true);
    expect([...hook.result.current.windows.open]).toEqual([]);
    expect(dismiss).not.toHaveBeenCalled();
  });

  it("从菜单选出售回购：打开商店出售页（同一 NPC 的商店 ID），关掉菜单", () => {
    const { hook, dismiss } = rig();
    const phase = menuPhase(entry({ serviceId: "svc_shop", type: NpcServiceType.SHOP }), entry({ serviceId: "svc_bb", type: NpcServiceType.BUYBACK }));
    act(() => hook.result.current.flow.onChange(phase));
    expect(hook.result.current.flow.panelShown).toBe(true);
    const menu = phase.kind === "menu" ? phase.menu : null;
    act(() => {
      if (menu !== null) hook.result.current.flow.choose({ serviceId: "svc_bb", type: NpcServiceType.BUYBACK, nameKey: "", state: "open", blockCode: ErrorCode.UNSPECIFIED }, menu);
    });
    expect([...hook.result.current.windows.open]).toEqual(["shop"]);
    expect(hook.result.current.flow.windows.context.shop).toEqual({ npcEntityId: NPC, npcName: npcName("npc_fx_merchant"), shopId: "svc_shop", tab: "sell" });
    expect(dismiss).toHaveBeenCalled();
  });

  it("错误后重试：对同一个 NPC 再点一次", () => {
    const { hook, click } = rig();
    act(() => hook.result.current.flow.onChange({ kind: "error", npcId: NPC, code: ErrorCode.WORLD_IN_COMBAT }));
    hook.result.current.flow.retry();
    expect(click).toHaveBeenCalledWith(NPC);
  });
});
