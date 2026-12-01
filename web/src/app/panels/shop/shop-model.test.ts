import { describe, expect, it } from "vitest";
import { defaultSellSelection, isHighValue, remainingTime, sellBlockOf, SHOP_SCREEN, undoVisible, wouldOverflow, type SellItem } from "./shop-model";

const sellItem = (instanceId: string, over: Partial<SellItem> = {}): SellItem => ({
  instanceId,
  name: `物品${instanceId}`,
  quality: "fan",
  count: 1,
  bound: false,
  locked: false,
  price: 1,
  currency: "lingshi",
  block: null,
  ...over,
});

describe("商店视图模型（UI-SHOP-001 / UI-SHOP-002）", () => {
  it("购买页是 UI-SHOP-001，出售与回购页是 UI-SHOP-002", () => {
    expect(SHOP_SCREEN).toEqual({ buy: "UI-SHOP-001", sell: "UI-SHOP-002", buyback: "UI-SHOP-002" });
  });

  it("宝品及以上算高价值，凡品与灵品不算", () => {
    expect(isHighValue("fan")).toBe(false);
    expect(isHighValue("ling")).toBe(false);
    expect(isHighValue("bao")).toBe(true);
    expect(isHighValue("xian")).toBe(true);
    expect(isHighValue("shen")).toBe(true);
  });

  it("批量出售的默认选择只含未锁定、可出售的凡品与灵品；宝品以上永远不在里面", () => {
    const items = [
      sellItem("a"),
      sellItem("b", { quality: "ling" }),
      sellItem("c", { locked: true }),
      sellItem("d", { quality: "bao" }),
      sellItem("e", { quality: "xian" }),
      sellItem("f", { block: "not_accepted" }),
    ];
    expect(defaultSellSelection(items)).toEqual(["a", "b"]);
  });

  it("不能出售的原因：锁定优先，其次服务端给的原因，再次高价值保护", () => {
    expect(sellBlockOf(sellItem("a"))).toBeNull();
    expect(sellBlockOf(sellItem("a", { locked: true, block: "quest", quality: "shen" }))).toBe("locked");
    expect(sellBlockOf(sellItem("a", { block: "quest", quality: "bao" }))).toBe("quest");
    expect(sellBlockOf(sellItem("a", { quality: "bao" }))).toBe("high_value");
  });

  it("剩余时间按绝对时间戳与当前时间算，向上取到分钟；到期后为空", () => {
    const now = 1_000_000;
    expect(remainingTime(now + 3 * 3_600_000 + 20 * 60_000, now)).toEqual({ hours: 3, minutes: 20 });
    expect(remainingTime(now + 1, now)).toEqual({ hours: 0, minutes: 1 });
    expect(remainingTime(now, now)).toBeNull();
    expect(remainingTime(now - 5, now)).toBeNull();
  });

  it("误购撤销入口只在服务端给出且未过期时出现", () => {
    const undo = { orderId: "o1", name: "归血散", quantity: 3, refund: 30, currency: "lingshi" as const, expiresAtMs: 2_000 };
    expect(undoVisible(null, 0)).toBe(false);
    expect(undoVisible(undo, 1_999)).toBe(true);
    expect(undoVisible(undo, 2_000)).toBe(false);
  });

  it("回购列表：本次出售会让列表超出上限时要提示", () => {
    expect(wouldOverflow({ used: 28, capacity: 30, nearFull: true }, 2)).toBe(false);
    expect(wouldOverflow({ used: 28, capacity: 30, nearFull: true }, 3)).toBe(true);
  });
});
