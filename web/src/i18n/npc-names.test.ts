// NPC 名与服务名（P2-C14）：NPC 的外观不带名字，只带 npc_id；客户端按 npc_id 推出名字键，在 NPC 文案表里查（zh-CN-npc.ts，随世界分包）。
// 配置表 npcs.yaml、shops.yaml 里的 display_name_key 都要有文案，NPC 的名字键还要等于按 npc_id 推出的键（否则头顶显示的是通用“NPC”）。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { NpcServiceType } from "../gen/shj/v1/world_npc_pb";
import { hasNpcCopy, npcGreeting, npcGreetingKey, npcName, npcNameKey, serviceName } from "./npc";

const read = (file: string): string => readFileSync(fileURLToPath(new URL(`../../../data/config/npc/${file}`, import.meta.url)), "utf8");
const npcRows = [...read("npcs.yaml").matchAll(/display_name_key:\s*(\S+?),?\s.*?npc_id:\s*(\S+?),/gsu)].map((m) => ({ key: m[1] as string, npcId: m[2] as string }));
const serviceKeys = [...read("shops.yaml").matchAll(/display_name_key:\s*(\S+?),?\s/gu)].map((m) => m[1] as string);

describe("NPC 名字键", () => {
  it("按 npc_id 推出：去掉 npc_ 前缀，loc.npc.<名>.name（与 P2-A17 测试夹具同一写法）", () => {
    expect(npcNameKey("npc_fx_merchant")).toBe("loc.npc.fx_merchant.name");
    expect(npcNameKey("smith")).toBe("loc.npc.smith.name");
  });

  it("没有文案的 NPC 显示通用名“NPC”，不显示键名", () => {
    expect(npcName("npc_no_such")).toBe("NPC");
    expect(npcName("")).toBe("NPC");
  });

  it("配置里每个 NPC 的名字键都有文案，且等于按 npc_id 推出的键", () => {
    expect(npcRows.filter((r) => !hasNpcCopy(r.key) || r.key !== npcNameKey(r.npcId))).toEqual([]);
  });

  it("配置里每个服务的名字键都有文案", () => {
    expect(serviceKeys.filter((k) => !hasNpcCopy(k))).toEqual([]);
  });
});

describe("招呼语", () => {
  it("按 npc_id 推出 loc.npc.<名>.greet；配置没有台词时为空串（由菜单用通用一句）", () => {
    expect(npcGreetingKey("npc_fx_merchant")).toBe("loc.npc.fx_merchant.greet");
    expect(npcGreeting("npc_no_such")).toBe("");
  });
});

describe("服务名", () => {
  it("菜单给的名字键有文案时用它", () => {
    expect(serviceName("loc.npc.svc_type.warehouse", NpcServiceType.SHOP)).toBe("仓库");
  });

  it("名字键没有文案时按服务类型给通用名", () => {
    expect(serviceName("loc.npc.svc.unknown", NpcServiceType.WAREHOUSE)).toBe("仓库");
    expect(serviceName("", NpcServiceType.SHOP)).toBe("商店");
    expect(serviceName("", NpcServiceType.BUYBACK)).toBe("出售与回购");
  });

  it("八类服务都有各自的通用名（按 proto 取值对表）", () => {
    const types = Object.values(NpcServiceType).filter((v): v is NpcServiceType => typeof v === "number" && v !== NpcServiceType.UNSPECIFIED);
    const names = types.map((t) => serviceName("", t));
    expect(types).toHaveLength(8);
    expect(new Set(names).size).toBe(8);
    expect(names).not.toContain("NPC");
  });
});

// 黑水泽、山海城白盒（地图批次收尾，总指挥 2026-12-16）：后端分支的 npcs.yaml、shops.yaml 新增这些 NPC 与服务。
// 名字取 design 02_requirements/24§4：有人名的只取“·”前的人名（与青丘驿一致），只有职称的用职称。
describe("黑水泽、山海城白盒的 NPC 与服务文案", () => {
  const names: Readonly<Record<string, string>> = {
    npc_bs_01: "苏蘅",
    npc_bs_02: "乌伯",
    npc_bs_04: "乌澄",
    npc_bs_05: "墨铆",
    npc_zy_02: "石见微",
    npc_xs_01: "乌照江",
    npc_sh_01: "山海碑执事",
    npc_sh_02: "归命阵守",
    npc_sh_03: "太虚书院讲习",
    npc_sh_04: "九宗议事执事",
    npc_sh_05: "观星台值守",
    npc_sh_06: "宗门登记吏",
    npc_sh_07: "山海市令",
    npc_sh_08: "城中药铺",
    npc_sh_09: "城仓管事",
    npc_sh_10: "城坊炼器师",
    npc_sh_11: "山海驿丞",
    npc_sh_12: "天阙司仪",
  };
  const services: Readonly<Record<string, string>> = {
    svc_bs_01_quest: "任务",
    svc_bs_01_shop: "基础补给",
    svc_bs_02_quest: "任务",
    svc_bs_02_transport: "区域传送",
    svc_bs_04_warehouse: "仓库",
    svc_bs_04_market: "市场",
    svc_bs_04_buyback: "出售与回购",
    svc_bs_05_forge: "炼器",
    svc_sh_03_quest: "任务",
    svc_sh_04_quest: "任务",
    svc_sh_07_market: "市场",
    svc_sh_07_buyback: "出售与回购",
    svc_sh_09_warehouse: "仓库",
    svc_sh_10_forge: "炼器",
    svc_sh_10_soul_repair: "兽魂维修",
    svc_sh_11_transport: "区域传送",
  };

  it("18 个 NPC 按 npc_id 推出的名字键都有文案", () => {
    expect(Object.keys(names)).toHaveLength(18);
    expect(Object.fromEntries(Object.keys(names).map((id) => [id, npcName(id)]))).toEqual(names);
  });

  it("16 个服务都有名字与“现在不能使用”提示，写法同青丘驿同类服务", () => {
    expect(Object.keys(services)).toHaveLength(16);
    for (const [id, name] of Object.entries(services)) {
      expect(serviceName(`loc.npc.svc.${id}`, NpcServiceType.UNSPECIFIED), id).toBe(name);
      expect(hasNpcCopy(`loc.npc.error.${id}`), id).toBe(true);
    }
  });
});
