// NPC 服务菜单的数据整理（P2-C14，UI-NPC 菜单）：服务端菜单 → 显示行。只按服务端给的 open、closed_reason、block_code 显示，
// 客户端不判距离与状态；本阶段未开放（NOT_OPEN）的不显示入口；客户端还接不上的服务显示“即将开放”。
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { NpcServiceClosedReason, NpcServiceEntrySchema, NpcServiceMenuSchema, NpcServiceType } from "../../../gen/shj/v1/world_npc_pb";
import { autoOpenRow, menuRows, menuView, rowViews, type NpcMenuRow } from "./npc-menu-model";

const entry = (init: MessageInitShape<typeof NpcServiceEntrySchema>) => create(NpcServiceEntrySchema, init);
const menuOf = (...services: ReturnType<typeof entry>[]) => create(NpcServiceMenuSchema, { npcEntityId: 42n, npcId: "npc_fx_merchant", services });

const WH = entry({ serviceId: "svc_wh", type: NpcServiceType.WAREHOUSE, open: true, nameKey: "loc.npc.svc.wh" });
const SHOP = entry({ serviceId: "svc_shop", type: NpcServiceType.SHOP, open: true });
const BUYBACK_BLOCKED = entry({ serviceId: "svc_bb", type: NpcServiceType.BUYBACK, open: false, closedReason: NpcServiceClosedReason.BLOCKED, blockCode: ErrorCode.WORLD_IN_COMBAT });
const MARKET_NOT_OPEN = entry({ serviceId: "svc_mk", type: NpcServiceType.MARKET, open: false, closedReason: NpcServiceClosedReason.NOT_OPEN });
const QUEST_OPEN = entry({ serviceId: "svc_q", type: NpcServiceType.QUEST, open: true });

const ALL_SUPPORTED = (): boolean => true;
const supportsWarehouseOnly = (t: NpcServiceType): boolean => t === NpcServiceType.WAREHOUSE;
const noQuest = (t: NpcServiceType): boolean => t !== NpcServiceType.QUEST;

describe("菜单行", () => {
  it("未开放（NOT_OPEN）的服务不显示；其余按服务端顺序", () => {
    const rows = menuRows(menuOf(WH, MARKET_NOT_OPEN, SHOP, BUYBACK_BLOCKED), ALL_SUPPORTED);
    expect(rows.map((r) => r.serviceId)).toEqual(["svc_wh", "svc_shop", "svc_bb"]);
  });

  it("开放的为可点；被挡（BLOCKED）的禁用并带挡住它的错误码", () => {
    const rows = menuRows(menuOf(WH, BUYBACK_BLOCKED), ALL_SUPPORTED);
    expect(rows.map((r) => [r.state, r.blockCode])).toEqual([
      ["open", ErrorCode.UNSPECIFIED],
      ["blocked", ErrorCode.WORLD_IN_COMBAT],
    ]);
  });

  it("客户端还接不上的服务（如任务、或开关关着的商店）显示“即将开放”", () => {
    const rows = menuRows(menuOf(WH, SHOP, QUEST_OPEN), supportsWarehouseOnly);
    expect(rows.map((r) => r.state)).toEqual(["open", "soon", "soon"]);
  });
});

describe("跳过菜单直接打开", () => {
  const rows = (...e: ReturnType<typeof entry>[]): readonly NpcMenuRow[] => menuRows(menuOf(...e), supportsWarehouseOnly);

  it("只有一项可用服务且没有被挡的：直接打开它", () => {
    expect(autoOpenRow(rows(WH))?.serviceId).toBe("svc_wh");
    expect(autoOpenRow(rows(WH, MARKET_NOT_OPEN))?.serviceId).toBe("svc_wh");
  });

  it("有被挡的、或可用的不止一项、或没有可用的：显示菜单", () => {
    expect(autoOpenRow(menuRows(menuOf(WH, BUYBACK_BLOCKED), ALL_SUPPORTED))).toBeNull();
    expect(autoOpenRow(menuRows(menuOf(WH, SHOP), ALL_SUPPORTED))).toBeNull();
    expect(autoOpenRow(rows(QUEST_OPEN))).toBeNull();
    expect(autoOpenRow([])).toBeNull();
  });
});

describe("面板状态", () => {
  it("没有可显示的服务：空状态", () => {
    expect(menuView(menuRows(menuOf(MARKET_NOT_OPEN), ALL_SUPPORTED))).toBe("empty");
  });

  it("全部不可用：禁用状态", () => {
    expect(menuView(menuRows(menuOf(BUYBACK_BLOCKED, QUEST_OPEN), noQuest))).toBe("disabled");
  });

  it("至少一项可用：正常", () => {
    expect(menuView(menuRows(menuOf(WH, BUYBACK_BLOCKED), ALL_SUPPORTED))).toBe("ready");
  });
});

describe("显示文字", () => {
  it("服务名取文案表（没有就按类型的通用名）；不可用的给短标签与完整原因（被挡按错误码，即将开放固定）", () => {
    const views = rowViews(menuRows(menuOf(WH, BUYBACK_BLOCKED, QUEST_OPEN), noQuest), {
      block: (code) => ({ tag: `t${code}`, text: `x${code}` }),
      soon: { tag: "即将开放", text: "这项服务即将开放。" },
    });
    expect(views).toEqual([
      { serviceId: "svc_wh", label: "仓库", state: "open", tag: "", reason: "" },
      { serviceId: "svc_bb", label: "出售与回购", state: "blocked", tag: `t${ErrorCode.WORLD_IN_COMBAT}`, reason: `x${ErrorCode.WORLD_IN_COMBAT}` },
      { serviceId: "svc_q", label: "任务", state: "soon", tag: "即将开放", reason: "这项服务即将开放。" },
    ]);
  });
});
