import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { worldToScreen } from "../projection";
import { MonsterRank } from "../../gen/shj/v1/world_pb";
import { BODY_HEIGHT_PX, bossPlateRaisePx, createStackTracker, floaterOffset, floaterOriginY, overheadTopPx, plateClusterRaise, platePriority, staggerPlates, uiScaleFor } from "./overhead-layout";

const cfg = config.damageNumbers;

describe("伤害数字起点在名字与血条之上", () => {
  it("名字顶部在血条顶部之上", () => {
    expect(overheadTopPx()).toBeLessThan(-config.hpBarHeightPx);
  });

  it("起点 y（数字底边）高于名字顶部", () => {
    const footY = 200;
    expect(floaterOriginY(footY)).toBeLessThan(footY + overheadTopPx());
  });
});

describe("头顶名字与数字按屏幕像素固定大小", () => {
  it("界面系数是世界缩放的倒数：世界放大 2 倍，头顶内容缩 0.5 抵消", () => {
    expect(uiScaleFor(2)).toBeCloseTo(0.5, 9);
    expect(uiScaleFor(0.75)).toBeCloseTo(1 / 0.75, 9);
    expect(uiScaleFor(0)).toBe(1);
  });

  it("头顶内容在身体顶部之上的高度随界面系数缩放，身体高度不变", () => {
    const foot = 300;
    const bodyTop = foot - BODY_HEIGHT_PX;
    const k1 = bodyTop - floaterOriginY(foot, 1);
    const kHalf = bodyTop - floaterOriginY(foot, 0.5);
    expect(kHalf).toBeCloseTo(k1 / 2, 9);
  });
});

describe("同一目标连续数字错开", () => {
  it("序号 0 到 5 的位置两两错开至少一个步长", () => {
    const pts = Array.from({ length: 6 }, (_, i) => floaterOffset(i));
    for (let i = 0; i < pts.length; i += 1) {
      for (let j = i + 1; j < pts.length; j += 1) {
        const a = pts[i];
        const b = pts[j];
        if (!a || !b) throw new Error("missing point");
        const apartX = Math.abs(a.dx - b.dx) >= cfg.stackStepXPx;
        const apartY = Math.abs(a.dy - b.dy) >= cfg.stackStepYPx;
        expect(apartX || apartY, `${i} 与 ${j} 重叠`).toBe(true);
      }
    }
  });

  // 总指挥 2026-12-26 手感裁定④：竖直往上飘，连续命中往两侧错开；横向步长要大于一个三位数字的宽度，
  // 同列上下两个数字的间隔要大于数字一生飘起的高度，前一个飘上去不会压住后一个。
  it("横向步长宽过三位数字；同一列的两个数字上下拉开超过飘起高度", () => {
    const d = config.damageNumbers;
    expect(d.driftPx).toBe(0);
    expect(d.stackStepXPx).toBeGreaterThanOrEqual(3 * d.fontPx * 0.6);
    const sameColumn = Math.abs(floaterOffset(d.stackColumns).dy - floaterOffset(0).dy);
    expect(sameColumn).toBeGreaterThan(d.risePx);
  });

  it("序号 0 不偏移，后续数字只往上（不压回名字）", () => {
    expect(floaterOffset(0)).toEqual({ dx: 0, dy: 0 });
    for (let i = 1; i < 6; i += 1) expect(floaterOffset(i).dy).toBeLessThan(0);
  });
});

describe("序号跟踪器", () => {
  it("窗口内同一目标递增，换目标各自从 0 开始，超窗口重置", () => {
    const tr = createStackTracker(cfg.stackWindowMs);
    expect(tr.next(1n, 0)).toBe(0);
    expect(tr.next(1n, 100)).toBe(1);
    expect(tr.next(2n, 100)).toBe(0);
    expect(tr.next(1n, 100 + cfg.stackWindowMs + 1)).toBe(0);
  });
});

describe("数字起点按目标实际身高（P1-C19 验收：角色头上的数字压在名字上）", () => {
  it("身体更高（精灵比 1.75 米高）时，起点同样抬高，仍在该身高的名字顶部之上", () => {
    const tall = BODY_HEIGHT_PX + 20;
    const base = floaterOriginY(500, 1);
    const raised = floaterOriginY(500, 1, tall);
    expect(base - raised).toBeCloseTo(20, 6);
    // 名字顶部（按该身高）相对脚底：-(tall) + (overheadTop + BODY) ；数字底边在它之上
    const nameTop = 500 - tall + (overheadTopPx() + BODY_HEIGHT_PX);
    expect(raised).toBeLessThan(nameTop);
  });
});

describe("头顶名字条错开（贴身打怪时角色与怪的名字条重叠，总指挥 2026-12-02）", () => {
  const W = config.plateWidthPx;
  const H = config.plateHeightPx;
  const plate = (id: bigint, x: number, y: number, priority: number) => ({ id, x, y, priority });

  it("互不重叠时都不动", () => {
    const out = staggerPlates([plate(1n, 0, 0, 1), plate(2n, W * 2, 0, 2)], 1);
    expect(out.get(1n)).toBe(0);
    expect(out.get(2n)).toBe(0);
  });

  it("投影过近时优先级低的往上错开一个名字条高，优先级高的（选中目标）留在原位", () => {
    const out = staggerPlates([plate(1n, 0, 0, 2), plate(7n, 4, 2, 0)], 1);
    expect(out.get(7n)).toBe(0);
    expect(out.get(1n)).toBeLessThan(0);
    // 错开后两条不再重叠：上面那条的底边不低于下面那条的顶边。
    expect(0 + (out.get(1n) ?? 0) + H).toBeLessThanOrEqual(2);
  });

  it("三条叠在一起依次往上错开，每条都不与已放好的重叠", () => {
    const out = staggerPlates([plate(1n, 0, 0, 1), plate(2n, 0, 0, 2), plate(3n, 0, 0, 3)], 1);
    const ys = [1n, 2n, 3n].map((id) => out.get(id) ?? 0).sort((a, b) => a - b);
    expect(ys[1]! - ys[0]!).toBeGreaterThanOrEqual(H);
    expect(ys[2]! - ys[1]!).toBeGreaterThanOrEqual(H);
  });

  it("界面系数：名字条按屏幕像素固定大小，世界像素里的尺寸与错开量乘界面系数", () => {
    const out = staggerPlates([plate(1n, 0, 0, 1), plate(2n, 0, 0, 2)], 0.5);
    expect(out.get(2n)).toBeCloseTo(-H * 0.5, 6);
  });
});

describe("伤害数字从名字条簇最上沿起跳", () => {
  const H = config.plateHeightPx;
  const plate = (id: bigint, x: number, y: number, priority: number) => ({ id, x, y, priority });
  const raiseOf = (plates: ReturnType<typeof plate>[], ui = 1) => plateClusterRaise(plates, staggerPlates(plates, ui), ui);

  it("单独一块名字条：抬高量为 0，起点与原算法一致", () => {
    const raise = raiseOf([plate(1n, 0, 0, 1)]);
    expect(raise.get(1n) ?? 0).toBe(0);
    expect(floaterOriginY(300, 1, BODY_HEIGHT_PX + (raise.get(1n) ?? 0))).toBe(floaterOriginY(300, 1));
  });

  it("互不重叠的两块各自独立，都不抬高", () => {
    const raise = raiseOf([plate(1n, 0, 0, 1), plate(2n, 500, 0, 2)]);
    expect(raise.get(1n)).toBe(0);
    expect(raise.get(2n)).toBe(0);
  });

  it("两块叠在一起：留在原位的目标（怪物）起点在被抬上去的那块（角色）之上", () => {
    // 怪物被选中留原位，角色被抬一个名字条高。
    const plates = [plate(7n, 0, 0, 0), plate(1n, 3, 0, 1)];
    const lifts = staggerPlates(plates, 1);
    const raise = plateClusterRaise(plates, lifts, 1);
    expect(lifts.get(1n)).toBeLessThan(0);
    expect(raise.get(7n)).toBeCloseTo(H, 6);
    expect(raise.get(1n) ?? 0).toBe(0);
    // 起点（世界 y，向下为正）不低于被抬上去那块的顶边：怪物脚底 y=0 时名字条底边 y=0，角色那块顶边 = lift - H。
    const monsterOrigin = floaterOriginY(0, 1, BODY_HEIGHT_PX + (raise.get(7n) ?? 0));
    expect(monsterOrigin).toBeLessThan(floaterOriginY(0, 1));
    expect(monsterOrigin).toBeCloseTo(floaterOriginY(0, 1) - H, 6);
  });

  it("错开后上下之间留有不足一个名字条高的缝（原位高低不同）：仍算同一簇，起点越过上面那块", () => {
    const plates = [plate(7n, 0, 0, 0), plate(1n, 3, 10, 1)];
    const lifts = staggerPlates(plates, 1);
    const raise = plateClusterRaise(plates, lifts, 1);
    const topOfLifted = 10 + (lifts.get(1n) ?? 0) - H;
    expect(raise.get(7n)).toBeCloseTo(0 - H - topOfLifted, 6);
    expect(raise.get(7n)).toBeGreaterThan(H);
  });

  it("上下相距远于一个名字条高（中间能再放一块）：不算同一簇", () => {
    const raise = plateClusterRaise([plate(1n, 0, 0, 0), plate(2n, 0, -4 * H, 1)], new Map(), 1);
    expect(raise.get(1n)).toBe(0);
  });

  it("三块叠一叠：最下面那块的抬高量是两个名字条高", () => {
    const plates = [plate(1n, 0, 0, 0), plate(2n, 0, 0, 1), plate(3n, 0, 0, 2)];
    const raise = raiseOf(plates);
    expect(raise.get(1n)).toBeCloseTo(2 * H, 6);
    expect(raise.get(2n)).toBeCloseTo(H, 6);
    expect(raise.get(3n)).toBe(0);
  });

  it("界面系数：抬高量按世界像素缩放", () => {
    const raise = raiseOf([plate(7n, 0, 0, 0), plate(1n, 0, 0, 1)], 0.5);
    expect(raise.get(7n)).toBeCloseTo(H * 0.5, 6);
  });

  it("复用传入的 Map，且清掉上一帧的内容", () => {
    const out = new Map<bigint, number>([[99n, 5]]);
    const plates = [plate(1n, 0, 0, 1)];
    const ret = plateClusterRaise(plates, staggerPlates(plates, 1), 1, out);
    expect(ret).toBe(out);
    expect(out.has(99n)).toBe(false);
  });

  it("数字串照旧错开：抬高起点后，串内偏移仍横向交替、纵向抬高", () => {
    expect(floaterOffset(0)).toEqual({ dx: 0, dy: 0 });
    expect(floaterOffset(1).dx).toBe(cfg.stackStepXPx);
    expect(floaterOffset(2).dx).toBe(-cfg.stackStepXPx);
    expect(floaterOffset(3).dy).toBe(-3 * cfg.stackStepYPx);
    const origin = floaterOriginY(0, 1, BODY_HEIGHT_PX + H);
    expect(origin + floaterOffset(3).dy).toBeLessThan(origin + floaterOffset(1).dy);
  });
});

// 总指挥 2026-12-26：选中的目标名字（带词缀更长）不能被附近人物的名字与血条压住。
describe("名字条避让的占位框", () => {
  it("框的高度盖得住一行名字（含描边）加两道间隙与血条", () => {
    const textPx = Math.ceil(config.labelFontPx * 1.3);
    expect(config.plateHeightPx).toBeGreaterThanOrEqual(textPx + 2 * config.overheadGapPx + config.hpBarHeightPx);
  });

  it("名字比默认框宽时按实际宽度判断重叠：选中的留在原位，另一条往上错开", () => {
    const wide = config.plateWidthPx + 60;
    const dx = config.plateWidthPx + 10;
    const lifts = staggerPlates(
      [
        { id: 1n, x: 0, y: 100, priority: 0, widthPx: wide },
        { id: 2n, x: dx, y: 100, priority: 1, widthPx: wide },
      ],
      1,
    );
    expect(lifts.get(1n)).toBe(0);
    expect(lifts.get(2n)).toBeLessThan(0);
  });
});

// 总指挥 2026-12-29（P1-C19 后续）：自己的名牌永远固定在头顶、不参与避让；选中目标排第二，其余照旧错开。
// 近战贴身打怪时自己的名牌不再上下跳，和选中目标重叠时挪目标的名牌。
describe("名牌避让优先级：自己固定，选中目标第二", () => {
  const SELF = 1n;
  const STAKE = 9n;
  const at = (xM: number, yM: number) => worldToScreen({ x: xM, y: yM, z: 0 });

  it("优先级：自己 < 选中目标 < 其他", () => {
    expect(platePriority(SELF, SELF, STAKE)).toBeLessThan(platePriority(STAKE, SELF, STAKE));
    expect(platePriority(STAKE, SELF, STAKE)).toBeLessThan(platePriority(3n, SELF, STAKE));
    expect(platePriority(3n, SELF, null)).toBe(platePriority(4n, SELF, null));
  });

  it("自己与选中的木桩相距 1.5 米：自己的名牌不动，木桩的名牌上移且两者不重叠", () => {
    const me = at(50, 50);
    const stake = at(51.5, 50);
    const plates = [
      { id: SELF, x: me.sx, y: me.sy - BODY_HEIGHT_PX, priority: platePriority(SELF, SELF, STAKE) },
      { id: STAKE, x: stake.sx, y: stake.sy - BODY_HEIGHT_PX, priority: platePriority(STAKE, SELF, STAKE) },
    ];
    const out = staggerPlates(plates, 1);
    expect(out.get(SELF)).toBe(0);
    const lift = out.get(STAKE) ?? 0;
    expect(lift).toBeLessThan(0);
    const stakeBottom = stake.sy - BODY_HEIGHT_PX + lift;
    expect(stakeBottom).toBeLessThanOrEqual(me.sy - BODY_HEIGHT_PX - config.plateHeightPx);
  });

  it("没有选中目标：其他单位之间照旧错开，自己仍不动", () => {
    const plates = [
      { id: SELF, x: 0, y: 0, priority: platePriority(SELF, SELF, null) },
      { id: 3n, x: 2, y: 0, priority: platePriority(3n, SELF, null) },
      { id: 4n, x: 4, y: 0, priority: platePriority(4n, SELF, null) },
    ];
    const out = staggerPlates(plates, 1);
    expect(out.get(SELF)).toBe(0);
    expect(out.get(3n)).toBeLessThan(0);
    expect(out.get(4n)).toBeLessThan(out.get(3n) ?? 0);
  });
});

// 总指挥 2026-12-30（C15 实拍）：贴近时狐王名牌压在玩家名牌上方几乎挨着；只抬首领类单位，按显示高度往上加一段。
describe("首领名牌额外抬高", () => {
  const k = config.bossPlate.raiseMul;
  it("洞府首领、区域妖王、团队首领按显示高度乘系数抬高", () => {
    expect(k).toBeGreaterThan(0);
    for (const r of [MonsterRank.CAVE_BOSS, MonsterRank.REGION_BOSS, MonsterRank.TEAM_BOSS]) {
      expect(bossPlateRaisePx(r, 200)).toBeCloseTo(200 * k, 5);
    }
  });
  it("普通怪、稀有、精英与没有品阶的单位不抬", () => {
    for (const r of [MonsterRank.NORMAL_MELEE, MonsterRank.RARE, MonsterRank.ELITE, undefined]) {
      expect(bossPlateRaisePx(r, 200)).toBe(0);
    }
  });
  it("显示高度不合法时不抬", () => {
    expect(bossPlateRaisePx(MonsterRank.REGION_BOSS, Number.NaN)).toBe(0);
    expect(bossPlateRaisePx(MonsterRank.REGION_BOSS, -5)).toBe(0);
  });
});
