// 对话中的 NPC（总指挥 2026-12-31）：服务菜单（含任务对话）开着，或从它打开的商店、仓库、传送窗口开着时，它转向玩家。
import { describe, expect, it } from "vitest";
import { create } from "@bufbuild/protobuf";
import { NpcServiceMenuSchema } from "../../gen/shj/v1/world_npc_pb";
import { talkingNpcOf } from "./npc-talking";

const NONE = { warehouse: null, shop: null, teleport: null } as const;
const menu = create(NpcServiceMenuSchema, { npcEntityId: 7n, npcId: "npc_qh_01" });

describe("对话中的 NPC", () => {
  it("服务菜单开着（含菜单里的任务对话）：是菜单的 NPC", () => {
    expect(talkingNpcOf({ kind: "menu", npcId: 7n, menu }, new Set(), NONE)).toBe(7n);
    expect(talkingNpcOf({ kind: "opening", npcId: 7n, requestId: "r", attempt: 1, shown: true }, new Set(), NONE)).toBe(7n);
  });

  it("还没显示菜单（走过去、请求中没显示）不算", () => {
    expect(talkingNpcOf({ kind: "walking", npcId: 7n }, new Set(), NONE)).toBeNull();
    expect(talkingNpcOf({ kind: "opening", npcId: 7n, requestId: "r", attempt: 1, shown: false }, new Set(), NONE)).toBeNull();
  });

  it("菜单关了、从它打开的服务窗口还开着：仍是它；窗口关了就不是", () => {
    const shop = { npcEntityId: 9n, shopId: "s", npcName: "", tab: "buy" } as const;
    expect(talkingNpcOf({ kind: "idle" }, new Set(["shop"]), { ...NONE, shop })).toBe(9n);
    expect(talkingNpcOf({ kind: "idle" }, new Set(), { ...NONE, shop })).toBeNull();
    expect(talkingNpcOf({ kind: "idle" }, new Set(["warehouse"]), { ...NONE, warehouse: 5n })).toBe(5n);
    expect(talkingNpcOf({ kind: "idle" }, new Set(["teleport"]), { ...NONE, teleport: 4n })).toBe(4n);
  });

  it("什么都没开：没有", () => {
    expect(talkingNpcOf({ kind: "idle" }, new Set(["bag"]), NONE)).toBeNull();
  });
});
