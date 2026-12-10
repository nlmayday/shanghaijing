import { describe, expect, it } from "vitest";
import {
  autoPickTargets,
  isUrgent,
  noticeOf,
  pickAllTargets,
  pickBlock,
  protectLeftS,
  secondsLeft,
  visibleDrops,
  type AutoPickRules,
  type LootDrop,
} from "./loot-model";

const NOW = 5_000_000;

const drop = (dropId: string, over: Partial<LootDrop> = {}): LootDrop => ({
  dropId,
  name: dropId,
  quality: "ling",
  category: "equipment",
  count: 1,
  bound: false,
  owner: "self",
  protectUntilMs: NOW + 20_000,
  expiresAtMs: NOW + 100_000,
  highValue: false,
  riskSoul: false,
  ...over,
});

const ctx = { nowMs: NOW, bagFull: false };

describe("倒计时按服务端给的绝对到期时刻与注入的现在", () => {
  it("剩余秒数向上取整，到期后为 0", () => {
    expect(secondsLeft(NOW + 12_001, NOW)).toBe(13);
    expect(secondsLeft(NOW + 12_000, NOW)).toBe(12);
    expect(secondsLeft(NOW - 1, NOW)).toBe(0);
  });

  it("归属保护剩余：没有保护或已过保护为 0", () => {
    expect(protectLeftS(drop("a"), NOW)).toBe(20);
    expect(protectLeftS(drop("a", { protectUntilMs: null }), NOW)).toBe(0);
    expect(protectLeftS(drop("a", { protectUntilMs: NOW - 5 }), NOW)).toBe(0);
  });

  it("已到期的地面物不再显示；其余按品阶由高到低、同品阶按先到期排", () => {
    const list = visibleDrops(
      [drop("gone", { expiresAtMs: NOW }), drop("ling-late"), drop("ling-soon", { expiresAtMs: NOW + 30_000 }), drop("xian", { quality: "xian" })],
      NOW,
    );
    expect(list.map((d) => d.dropId)).toEqual(["xian", "ling-soon", "ling-late"]);
  });
});

describe("能不能拾取（UI-HUD-004；02_requirements/15 §6.4）", () => {
  it("自己的、无归属的、过了保护期的他人物品都能拾取", () => {
    expect(pickBlock(drop("a"), ctx)).toBeNull();
    expect(pickBlock(drop("a", { owner: "none", protectUntilMs: null }), ctx)).toBeNull();
    expect(pickBlock(drop("a", { owner: "other", protectUntilMs: NOW - 1 }), ctx)).toBeNull();
  });

  it("不属于自己且在保护期内：禁用，原因是归属保护", () => {
    expect(pickBlock(drop("a", { owner: "other" }), ctx)).toBe("protected");
  });

  it("背包满：所有条目都禁用，原因是背包满（他人保护中的仍报保护）", () => {
    const full = { ...ctx, bagFull: true };
    expect(pickBlock(drop("a"), full)).toBe("bag_full");
    expect(pickBlock(drop("b", { owner: "other" }), full)).toBe("protected");
  });

  it("全取只含此刻能拾取且没有在途请求的条目", () => {
    const drops = [drop("mine"), drop("theirs", { owner: "other" }), drop("free", { owner: "none", protectUntilMs: null }), drop("sent")];
    expect(pickAllTargets(drops, ctx, new Set(["sent"]))).toEqual(["mine", "free"]);
    expect(pickAllTargets(drops, { ...ctx, bagFull: true }, new Set())).toEqual([]);
  });
});

describe("高价值归属物到期前的强提示（§6.4：到期前 30 秒）", () => {
  const WARN = 30_000;
  it("自己的高价值物在提示窗口内为真", () => {
    expect(isUrgent(drop("a", { highValue: true, expiresAtMs: NOW + 29_000 }), NOW, WARN)).toBe(true);
    expect(isUrgent(drop("a", { highValue: true, expiresAtMs: NOW + 30_000 }), NOW, WARN)).toBe(true);
  });
  it("还早、不是高价值、不归自己、已到期都不提示", () => {
    expect(isUrgent(drop("a", { highValue: true, expiresAtMs: NOW + 31_000 }), NOW, WARN)).toBe(false);
    expect(isUrgent(drop("a", { expiresAtMs: NOW + 10_000 }), NOW, WARN)).toBe(false);
    expect(isUrgent(drop("a", { highValue: true, owner: "other", expiresAtMs: NOW + 10_000 }), NOW, WARN)).toBe(false);
    expect(isUrgent(drop("a", { highValue: true, expiresAtMs: NOW }), NOW, WARN)).toBe(false);
  });
});

describe("强提示提前量：服务端逐件下发（expiry_warning_lead_ms），没给时用配置", () => {
  it("给了提前量就按它算", () => {
    const d = drop("a", { highValue: true, expiresAtMs: NOW + 50_000, warnLeadMs: 60_000 });
    expect(isUrgent(d, NOW, 30_000)).toBe(true);
    expect(isUrgent({ ...d, warnLeadMs: 40_000 }, NOW, 30_000)).toBe(false);
  });
  it("提前量为 0 或没给按配置", () => {
    expect(isUrgent(drop("a", { highValue: true, expiresAtMs: NOW + 20_000, warnLeadMs: 0 }), NOW, 30_000)).toBe(true);
    expect(isUrgent(drop("a", { highValue: true, expiresAtMs: NOW + 40_000 }), NOW, 30_000)).toBe(false);
  });
});

describe("拾取结果的提示：以服务端结果为准", () => {
  it("被别人先拾取：提示“已被拾取”，不显示自己得到", () => {
    expect(noticeOf(drop("a", { name: "青锋剑" }), "taken")).toEqual({ dropId: "a", name: "青锋剑", kind: "taken" });
  });
  it("拾取成功不在拾取列表提示（获得由背包与系统消息说明）", () => {
    expect(noticeOf(drop("a"), "ok")).toBeNull();
  });
  it("其他失败带服务端原因", () => {
    expect(noticeOf(drop("a"), "bag_full")).toEqual({ dropId: "a", name: "a", kind: "failed", reason: "bag_full" });
    expect(noticeOf(drop("a"), "protected")).toEqual({ dropId: "a", name: "a", kind: "failed", reason: "protected" });
    expect(noticeOf(drop("a"), "expired")).toEqual({ dropId: "a", name: "a", kind: "failed", reason: "expired" });
  });
});

describe("自动拾取：按设置里的品类与最低品阶生成拾取意图，仍由服务端判定", () => {
  const rules: AutoPickRules = { enabled: true, categories: ["equipment", "soul"], minQuality: "bao" };
  const drops = [
    drop("eq-ling"),
    drop("eq-bao", { quality: "bao" }),
    drop("soul-xian", { category: "soul", quality: "xian" }),
    drop("mat-shen", { category: "material", quality: "shen" }),
    drop("eq-xian-theirs", { quality: "xian", owner: "other" }),
    drop("eq-shen-expired", { quality: "shen", expiresAtMs: NOW }),
  ];

  it("只挑勾选的品类、不低于最低品阶、此刻能拾取的", () => {
    expect(autoPickTargets(drops, rules, ctx, new Set())).toEqual(["soul-xian", "eq-bao"]);
  });

  it("关闭时不发；背包满时不发；已在途的不重复发", () => {
    expect(autoPickTargets(drops, { ...rules, enabled: false }, ctx, new Set())).toEqual([]);
    expect(autoPickTargets(drops, rules, { ...ctx, bagFull: true }, new Set())).toEqual([]);
    expect(autoPickTargets(drops, rules, ctx, new Set(["eq-bao"]))).toEqual(["soul-xian"]);
  });

  it("最低品阶为凡品时全部品阶都算；他人保护过期后可以自动拾取", () => {
    const later = { ...ctx, nowMs: NOW + 25_000 };
    expect(autoPickTargets(drops, { ...rules, minQuality: "fan" }, later, new Set())).toEqual(["soul-xian", "eq-xian-theirs", "eq-bao", "eq-ling"]);
  });
});
