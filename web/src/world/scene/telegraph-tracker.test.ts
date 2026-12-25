import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { CastStartedSchema, ShapeKind, WarningShapeSchema, type CastStarted } from "../../gen/shj/v1/world_combat_pb";
import { createTelegraphTracker, type CastSource } from "./telegraph-tracker";

const SELF = 1n;

function cast(root: bigint, caster: bigint, remainingMs: number, withWarning = true): CastStarted {
  return create(CastStartedSchema, {
    rootEventId: root,
    casterEntityId: caster,
    skillId: "boss_slam",
    windupMs: 2000,
    windupRemainingMs: remainingMs,
    warning: withWarning ? create(WarningShapeSchema, { kind: ShapeKind.CIRCLE, radiusMm: 6000 }) : undefined,
  });
}

const src = (caster: bigint, casting: CastStarted | null): CastSource => ({ entityId: caster, casting });

describe("预警跟踪", () => {
  it("显示时长 = 前摇剩余时间 − 延迟估计：到点撤掉，不会延长真实前摇", () => {
    const t = createTelegraphTracker();
    const c = cast(10n, 7n, 2000);
    expect(t.update([src(7n, c)], SELF, 1000, 80).views).toHaveLength(1);
    expect(t.update([src(7n, c)], SELF, 1000 + 1919, 80).views).toHaveLength(1);
    const end = t.update([src(7n, c)], SELF, 1000 + 1920, 80);
    expect(end.views).toHaveLength(0);
    expect(end.ended).toEqual([{ rootEventId: 10n, skillId: "boss_slam", visibleMs: 1920 }]);
  });

  it("到点撤掉后，服务端还没清 casting 也不会再出现，也不重复上报", () => {
    const t = createTelegraphTracker();
    const c = cast(10n, 7n, 1000);
    t.update([src(7n, c)], SELF, 0, 0);
    t.update([src(7n, c)], SELF, 1000, 0);
    const later = t.update([src(7n, c)], SELF, 1200, 0);
    expect(later.views).toHaveLength(0);
    expect(later.ended).toHaveLength(0);
  });

  it("晚进入视野的观察者：按剩余时间显示，不按完整前摇", () => {
    const t = createTelegraphTracker();
    const c = cast(11n, 7n, 300);
    t.update([src(7n, c)], SELF, 0, 0);
    expect(t.update([src(7n, c)], SELF, 299, 0).views).toHaveLength(1);
    expect(t.update([src(7n, c)], SELF, 300, 0).views).toHaveLength(0);
  });

  it("进度从 0 走到 1", () => {
    const t = createTelegraphTracker();
    const c = cast(12n, 7n, 1000);
    expect(t.update([src(7n, c)], SELF, 0, 0).views[0]?.progress).toBe(0);
    expect(t.update([src(7n, c)], SELF, 500, 0).views[0]?.progress).toBeCloseTo(0.5, 9);
  });

  it("施法结束（casting 清空）立即撤掉并上报实际可见时长与根事件", () => {
    const t = createTelegraphTracker();
    const c = cast(13n, 7n, 2000);
    t.update([src(7n, c)], SELF, 0, 0);
    const r = t.update([src(7n, null)], SELF, 700, 0);
    expect(r.views).toHaveLength(0);
    expect(r.ended).toEqual([{ rootEventId: 13n, skillId: "boss_slam", visibleMs: 700 }]);
  });

  it("实体离开视野等同施法结束", () => {
    const t = createTelegraphTracker();
    t.update([src(7n, cast(14n, 7n, 2000))], SELF, 0, 0);
    expect(t.update([], SELF, 400, 0).ended[0]?.visibleMs).toBe(400);
  });

  it("敌我：施放者不是自己即敌方", () => {
    const t = createTelegraphTracker();
    const r = t.update([src(7n, cast(15n, 7n, 1000)), src(SELF, cast(16n, SELF, 1000))], SELF, 0, 0);
    expect(r.views.find((v) => v.rootEventId === 15n)?.hostile).toBe(true);
    expect(r.views.find((v) => v.rootEventId === 16n)?.hostile).toBe(false);
  });

  it("没有 warning 的瞬发技能没有预警；延迟不小于剩余时间则从未可见，不上报", () => {
    const t = createTelegraphTracker();
    expect(t.update([src(7n, cast(17n, 7n, 1000, false))], SELF, 0, 0).views).toHaveLength(0);
    expect(t.update([src(8n, cast(18n, 8n, 50))], SELF, 0, 80).views).toHaveLength(0);
    expect(t.update([], SELF, 100, 80).ended).toHaveLength(0);
  });
});

describe("预警剩余时间（UI-HUD-005 关键提示的倒计时用）", () => {
  it("每帧给出还剩多少毫秒（显示时长 − 已显示）", () => {
    const t = createTelegraphTracker();
    const c = cast(11n, 7n, 2000);
    t.update([src(7n, c)], SELF, 1000, 0);
    expect(t.update([src(7n, c)], SELF, 1500, 0).views[0]?.remainingMs).toBe(1500);
  });
});

describe("预警带上整段前摇时长（中央提示按门槛过滤用）", () => {
  it("windupMs 取技能的整段前摇，不是剩余", () => {
    const t = createTelegraphTracker();
    expect(t.update([src(7n, cast(12n, 7n, 1500))], SELF, 0, 0).views[0]?.windupMs).toBe(2000);
  });

  it("heavy 照搬服务端的重型技能标记（CastStarted.heavy）：带标记的施法中央提示一定弹", () => {
    const t = createTelegraphTracker();
    const heavy = create(CastStartedSchema, { ...cast(13n, 7n, 500), heavy: true });
    expect(t.update([src(7n, heavy)], SELF, 0, 0).views[0]?.heavy).toBe(true);
    expect(createTelegraphTracker().update([src(8n, cast(14n, 8n, 500))], SELF, 0, 0).views[0]?.heavy).toBe(false);
  });
});
