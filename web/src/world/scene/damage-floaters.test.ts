import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { ControlResistReason } from "../../gen/shj/v1/world_combat_pb";
import { chestY, driftOf, floaterPose, freeRow, floatersOf, floatSide, fontPxOf, healFloatersOf, resistFloatersOf, textWidthEm, type DamageFact, type HealFact } from "./damage-floaters";

const SELF = 1n;
const fact = (over: Partial<DamageFact> = {}): DamageFact => ({
  targetId: 9n,
  critical: false,
  damageType: "DIRECT",
  shieldAbsorbed: 0n,
  hpDamage: 120n,
  ...over,
});

describe("伤害数字：只显示服务端结算结果", () => {
  it("普通伤害：数字就是服务端的生命伤害，不做任何换算", () => {
    expect(floatersOf(fact({ hpDamage: 1234n }), SELF)).toEqual([{ kind: "hit", text: "1234" }]);
  });

  it("暴击：单独样式，文字带感叹号作为第二标识", () => {
    const [f] = floatersOf(fact({ critical: true }), SELF);
    expect(f?.kind).toBe("crit");
    expect(f?.text).toBe("120!");
  });

  it("护盾吸收：单独一个数字，括号标识；生命伤害为 0 时只有护盾数字", () => {
    expect(floatersOf(fact({ shieldAbsorbed: 50n, hpDamage: 0n }), SELF)).toEqual([{ kind: "shield", text: "(50)" }]);
  });

  it("护盾吸收一部分、生命受伤一部分：两个数字", () => {
    const kinds = floatersOf(fact({ shieldAbsorbed: 30n, hpDamage: 70n }), SELF).map((f) => f.kind);
    expect(kinds).toEqual(["shield", "hit"]);
  });

  it("自己受伤用受击色；持续伤害用持续色；暴击优先于其他", () => {
    expect(floatersOf(fact({ targetId: SELF }), SELF)[0]?.kind).toBe("taken");
    expect(floatersOf(fact({ damageType: "PERSISTENT" }), SELF)[0]?.kind).toBe("dot");
    expect(floatersOf(fact({ targetId: SELF, critical: true }), SELF)[0]?.kind).toBe("crit");
  });

  it("全部为 0（完全免疫或空结算）不出数字", () => {
    expect(floatersOf(fact({ hpDamage: 0n, shieldAbsorbed: 0n }), SELF)).toEqual([]);
  });

  it("飘动方向只来自注入的本地随机源，幅度不超过配置上限", () => {
    const max = config.damageNumbers.driftPx;
    expect(driftOf(() => 0, max)).toBe(-max);
    expect(driftOf(() => 0.5, max)).toBeCloseTo(0, 9);
    expect(driftOf(() => 0.999999, max)).toBeLessThanOrEqual(max);
  });

  it("动画：向上飘、渐隐、到时间消失；暴击起始放大后回落", () => {
    const life = config.damageNumbers.lifetimeMs;
    const start = floaterPose("hit", 0, 10)!;
    const mid = floaterPose("hit", life / 2, 10)!;
    expect(mid.dy).toBeLessThan(start.dy);
    expect(Math.abs(mid.dx)).toBeGreaterThan(0);
    expect(mid.alpha).toBeLessThanOrEqual(start.alpha);
    expect(floaterPose("hit", life, 10)).toBeNull();
    const crit0 = floaterPose("crit", 0, 0)!;
    expect(crit0.scale).toBeCloseTo(config.damageNumbers.critPopScale, 9);
    expect(floaterPose("crit", life * 0.9, 0)!.scale).toBeLessThan(crit0.scale);
  });

  it("力度：普通命中也有弹出（起始放大很快回到 1），暴击放大更多且回弹过冲", () => {
    const cfg = config.damageNumbers;
    expect(floaterPose("hit", 0, 0)!.scale).toBeCloseTo(cfg.hitPopScale, 9);
    expect(floaterPose("hit", cfg.popMs, 0)!.scale).toBeCloseTo(1, 9);
    expect(cfg.critPopScale).toBeGreaterThan(cfg.hitPopScale);
    const critScales = Array.from({ length: 40 }, (_, i) => floaterPose("crit", (cfg.critPopMs * i) / 20, 0)!.scale);
    expect(Math.min(...critScales)).toBeLessThan(1);
    expect(floaterPose("crit", cfg.critPopMs * 2, 0)!.scale).toBeCloseTo(1, 9);
  });

  it("屏幕固定大小：数字缩放乘以界面系数（镜头拉远不变小）", () => {
    expect(floaterPose("hit", 400, 0, 0.5)!.scale).toBeCloseTo(floaterPose("hit", 400, 0)!.scale * 0.5, 9);
    expect(floaterPose("hit", 400, 0, 0.5)!.dy).toBeCloseTo(floaterPose("hit", 400, 0)!.dy * 0.5, 9);
  });
});

describe("治疗数字（P2-C12）：只显示服务端结算的实际回复量", () => {
  const heal = (over: Partial<HealFact> = {}): HealFact => ({ targetId: 9n, amount: 80n, critical: false, ...over });

  it("实际回复量前加“+”号（颜色之外的第二标识），用治疗色", () => {
    expect(healFloatersOf(heal())).toEqual([{ kind: "heal", text: "+80" }]);
  });

  it("暴击治疗仍是治疗色，文字加感叹号", () => {
    expect(healFloatersOf(heal({ critical: true }))).toEqual([{ kind: "heal", text: "+80!" }]);
  });

  it("全部溢出（实际回复为 0）不出数字", () => {
    expect(healFloatersOf(heal({ amount: 0n }))).toEqual([]);
  });

  it("治疗数字的动画与普通命中一样：向上飘、到时间消失", () => {
    expect(floaterPose("heal", 0, 0)).not.toBeNull();
    expect(floaterPose("heal", config.damageNumbers.lifetimeMs, 0)).toBeNull();
  });
});

const cfg = config.damageNumbers;

// 总指挥 2026-12-26 伤害数字二改：不跟名字条挂钩，从目标胸口起跳，向上并往远离参照点的一侧斜飘；
// 打出去的参照点是自己（目标在左往左上、在右往右上），自己受到的参照点是打自己的那个（往另一侧）。
describe("伤害数字斜飘", () => {
  it("飘向远离参照点的一侧；重合时取右", () => {
    expect(floatSide(100, 50)).toBe(1);
    expect(floatSide(10, 50)).toBe(-1);
    expect(floatSide(50, 50)).toBe(1);
  });

  it("斜飘：结束时横向走到 side × slantPx，同时向上", () => {
    const end = floaterPose("hit", cfg.lifetimeMs - 1, -cfg.slantPx)!;
    expect(end.dx).toBeCloseTo(-cfg.slantPx, 0);
    expect(end.dy).toBeLessThan(0);
    expect(cfg.slantPx).toBeGreaterThan(0);
  });

  it("自己受到的数字比打出去的小一档", () => {
    expect(cfg.takenFontPx).toBeLessThan(cfg.fontPx);
    expect(fontPxOf("taken")).toBe(cfg.takenFontPx);
    expect(fontPxOf("hit")).toBe(cfg.fontPx);
    expect(fontPxOf("crit")).toBe(cfg.critFontPx);
  });

  it("起点在目标胸口：脚底往上 chestFraction 个身高", () => {
    expect(cfg.chestFraction).toBeGreaterThan(0.4);
    expect(cfg.chestFraction).toBeLessThan(0.7);
    expect(chestY(500, 100)).toBeCloseTo(500 - 100 * cfg.chestFraction, 9);
  });
});

// 实测（build 218bfc32）：固定列偏移挡不住叠字，旧数字斜飘时正好穿过新数字的起点。
// 改为：新数字从胸口那一行起，往下找第一行与这只目标仍在飘的数字都不相交的位置；都占满时回到第一行。
describe("起跳行：避开仍在飘的数字", () => {
  const box = (x: number, y: number) => ({ x, y, w: 40, h: 26 });

  it("没有旧数字时在胸口那一行", () => {
    expect(freeRow({ x: 100, y: 500 }, 40, 26, [])).toBe(0);
  });

  it("胸口那一行被占时往下一行；离得够远的不算", () => {
    expect(freeRow({ x: 100, y: 500 }, 40, 26, [box(110, 495)])).toBe(1);
    expect(freeRow({ x: 100, y: 500 }, 40, 26, [box(110, 495), box(100, 500 + cfg.rowStepPx)])).toBe(2);
    expect(freeRow({ x: 100, y: 500 }, 40, 26, [box(200, 500)])).toBe(0);
  });

  it("所有行都占满时回到第一行", () => {
    const all = Array.from({ length: cfg.rows }, (_, r) => box(100, 500 + r * cfg.rowStepPx));
    expect(freeRow({ x: 100, y: 500 }, 40, 26, all)).toBe(0);
  });

  it("行距不小于普通字号，行与行之间不叠", () => {
    expect(cfg.rowStepPx).toBeGreaterThanOrEqual(cfg.fontPx);
    expect(cfg.rows).toBeGreaterThanOrEqual(3);
  });
});

// 总指挥 2026-12-26 E01 裁定⑤：霸体挡掉控制时在人物身上飘“免控”（服务端 ControlResisted，P2-S07j）。
// 总指挥 2026-12-26 验收裁定：递减免疫、击退窗口挡掉的飘“免疫”，同一样式，字号比伤害数字小一档；目标与可见者都显示。
describe("控制被抵抗", () => {
  const copy = (key: string): string => `[${key}]`;
  it("霸体：出一个“免控”字样，样式 resist", () => {
    expect(resistFloatersOf(ControlResistReason.SUPER_ARMOR, copy)).toEqual([{ kind: "resist", text: "[loc.ui.world.resist.super_armor]" }]);
  });
  it("递减免疫、击退窗口：出“免疫”，同一样式；未标明：不出字", () => {
    for (const r of [ControlResistReason.DR_IMMUNE, ControlResistReason.KNOCKBACK_WINDOW]) expect(resistFloatersOf(r, copy)).toEqual([{ kind: "resist", text: "[loc.ui.world.resist.immune]" }]);
    expect(resistFloatersOf(ControlResistReason.UNSPECIFIED, copy)).toEqual([]);
  });
  it("字号比普通伤害数字小一档（render-config resistFontPx）；中文按整字宽估算", () => {
    expect(fontPxOf("resist")).toBe(config.damageNumbers.resistFontPx);
    expect(config.damageNumbers.resistFontPx).toBeLessThan(config.damageNumbers.fontPx);
    expect(textWidthEm("免控")).toBe(2);
    expect(textWidthEm("123")).toBeCloseTo(1.8, 9);
  });
});
