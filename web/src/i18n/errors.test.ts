import { describe, expect, it } from "vitest";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import { zhCN as zhCNMain } from "./locales/zh-CN";
import { zhCNWorld } from "./locales/zh-CN-world";
import { zhCNWorldLate } from "./locales/zh-CN-world-late";

const zhCN: Readonly<Record<string, string>> = { ...zhCNMain, ...zhCNWorld, ...zhCNWorldLate };
import { assetErrorCopyKey, errorCopyKey } from "./errors";
import { AssetOperation } from "../gen/shj/v1/asset_types_pb";

const allCodes = Object.values(ErrorCode).filter((v): v is ErrorCode => typeof v === "number");

describe("错误码到文案键", () => {
  // DEC-2026-171⑤：后端可以先推新错误码，前端随后补中文。缺中文的错误码在界面上显示通用文案，
  // 这里只报警告、不判失败；已有的文案仍不能为空。
  it("每个错误码都得到 loc.err.* 键；缺中文的落到通用文案并报警告，不判失败", () => {
    expect(allCodes.length).toBeGreaterThanOrEqual(5);
    const missing: string[] = [];
    for (const code of allCodes) {
      const key = errorCopyKey(code);
      expect(key, ErrorCode[code]).toMatch(/^loc\.err\./u);
      if (key === "loc.err.unknown") missing.push(ErrorCode[code] ?? String(code));
      else expect(zhCN[key], key).toBeTruthy();
    }
    if (missing.length > 0) console.warn(`错误码缺中文文案，界面显示通用文案（请补 loc.err.*）：${missing.join(", ")}`);
    expect(zhCN["loc.err.unknown"]).toBeTruthy();
  });

  // ISS-374（F04）：万灵同契打没有兽印的目标时起手被拒；技能栏的拒绝提示直接显示这句。
  it("SKILL_TARGET_NOT_MARKED：写明目标身上没有兽印", () => {
    expect(errorCopyKey(ErrorCode.SKILL_TARGET_NOT_MARKED)).toBe("loc.err.skill_target_not_marked");
    expect(zhCN["loc.err.skill_target_not_marked"]).toMatch(/兽印/u);
  });

  it("有中文的错误码各自对应不同文案", () => {
    const keys = allCodes.map(errorCopyKey).filter((k) => k !== "loc.err.unknown");
    expect(new Set(keys).size).toBe(keys.length);
  });

  // P2-A19：按顺序交互的组拒绝顺序错误时回专用码，文案说明顺序不对（不复用“现在没有需要在这里做的事”）。
  it("交互顺序错误的文案", () => {
    expect(errorCopyKey(ErrorCode.WORLD_INTERACT_WRONG_ORDER)).toBe("loc.err.world_interact_wrong_order");
    expect(zhCN["loc.err.world_interact_wrong_order"]).toMatch(/顺序/u);
  });

  // ISS-300②④：售罄单独一个码；阶未开放与商品不在该店同为 SHOP_OFFER_NOT_FOUND，统一显示“该商品暂不可购买”。
  it("商店售罄与暂不可购买的文案", () => {
    expect(errorCopyKey(ErrorCode.SHOP_STOCK_EXHAUSTED)).toBe("loc.err.shop_stock_exhausted");
    expect(zhCN["loc.err.shop_stock_exhausted"]).toMatch(/^该商品已售罄/u);
    expect(zhCN["loc.err.shop_offer_not_found"]).toMatch(/^该商品暂不可购买/u);
  });

  // ISS-306②③：批量里混进受保护件、挤掉回购未确认，各一个码。
  it("出售受保护与挤掉回购未确认的文案", () => {
    expect(errorCopyKey(ErrorCode.SELL_PROTECTED)).toBe("loc.err.sell_protected");
    expect(zhCN["loc.err.sell_protected"]).toMatch(/^批量出售里有受保护的物品/u);
    expect(errorCopyKey(ErrorCode.BUYBACK_EVICT_UNCONFIRMED)).toBe("loc.err.buyback_evict_unconfirmed");
    expect(zhCN["loc.err.buyback_evict_unconfirmed"]).toMatch(/^这次出售会挤掉更多回购/u);
  });

  it("未知的错误码（服务端更新而客户端未更新）落到通用文案", () => {
    expect(errorCopyKey(99999 as ErrorCode)).toBe("loc.err.unknown");
  });
});

// 总指挥 2026-12-25：换装被拒时写清楚“战斗中不能更换装备”（教学第 3 步实测卡在这里）。同一错误码按操作给更具体的文案，没有就用通用的。
describe("按操作细化的错误文案", () => {
  it("穿戴、卸下装备在战斗中被拒：专门的文案", () => {
    expect(assetErrorCopyKey(ErrorCode.WORLD_IN_COMBAT, AssetOperation.ITEM_EQUIP)).toBe("loc.err.world_in_combat.equip");
    expect(assetErrorCopyKey(ErrorCode.WORLD_IN_COMBAT, AssetOperation.ITEM_UNEQUIP)).toBe("loc.err.world_in_combat.equip");
    expect(zhCN["loc.err.world_in_combat.equip"]).toBe("战斗中不能更换装备，脱离战斗后再试。装备没有变化。");
  });

  it("别的操作或别的错误码用通用文案", () => {
    expect(assetErrorCopyKey(ErrorCode.WORLD_IN_COMBAT, AssetOperation.ITEM_USE)).toBe(errorCopyKey(ErrorCode.WORLD_IN_COMBAT));
    expect(assetErrorCopyKey(ErrorCode.ASSET_STALE_VERSION, AssetOperation.ITEM_EQUIP)).toBe(errorCopyKey(ErrorCode.ASSET_STALE_VERSION));
  });
});

// P2-A09 功法切换与技能装配：安全区外、冷却中被拒有专门文案（后端 2026-12-26）。
describe("功法切换的拒绝文案", () => {
  it("安全区外与切换冷却各有文案，不落到通用文案", () => {
    expect(errorCopyKey(ErrorCode.WORLD_NOT_IN_SAFE_ZONE)).toBe("loc.err.world_not_in_safe_zone");
    expect(errorCopyKey(ErrorCode.REALM_MANUAL_SWITCH_COOLDOWN)).toBe("loc.err.realm_manual_switch_cooldown");
  });
});
