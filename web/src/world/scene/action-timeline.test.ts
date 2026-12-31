import { describe, expect, it } from "vitest";
import fxConfig from "../fx/fx-config.json";
import { actionAt, castStyleOf, castVariantOf, pickFrameAction, castTiming, castTimingOf, frameOfProgress, frameOfProgressHit, legacyCastTimes, pickAction, type ActorAnimState } from "./action-timeline";

const cfg = fxConfig.actions;
const idle: ActorAnimState = { cast: null, hitAtMs: null, diedAtMs: null };

describe("动作时间线：CastStarted 的各时刻换算成本地时刻", () => {
  it("刚收到：起手时刻就是收到时刻，提交在前摇剩余之后", () => {
    const t = castTiming({ windupMs: 650, commitAtMs: 650, recoveryMs: 0, windupRemainingMs: 650 }, 1000, "cast");
    expect(t.startMs).toBe(1000);
    expect(t.commitMs).toBe(1650);
    expect(t.endMs).toBeGreaterThanOrEqual(1650 + cfg.strikeMs);
  });

  it("晚进入视野：起手时刻往前推，提交时刻仍按剩余前摇算", () => {
    const t = castTiming({ windupMs: 800, commitAtMs: 800, recoveryMs: 0, windupRemainingMs: 300 }, 5000, "cast");
    expect(t.startMs).toBe(4500);
    expect(t.commitMs).toBe(5300);
  });

  it("有后摇时收招持续到后摇结束；后摇为 0 用配置的最短收招", () => {
    const withRecovery = castTiming({ windupMs: 200, commitAtMs: 200, recoveryMs: 600, windupRemainingMs: 200 }, 0, "swing");
    expect(withRecovery.endMs).toBe(800);
    const none = castTiming({ windupMs: 200, commitAtMs: 200, recoveryMs: 0, windupRemainingMs: 200 }, 0, "swing");
    expect(none.endMs).toBe(200 + cfg.strikeMs + cfg.minHoldMs);
  });

  it("普攻用挥砍，门派技能用施法，怪物一律挥砍（可配置）", () => {
    expect(castStyleOf("qmj_a0", true)).toBe("swing");
    expect(castStyleOf("qmj_s1", true)).toBe("cast");
    expect(castStyleOf("m101_attack", false)).toBe("swing");
  });
});

describe("动作时间线：输入直接对上 P1-S07 的绝对时刻字段", () => {
  it("挥出时刻、收招结束取 commit_at_unix_ms、recovery_end_unix_ms，经服务端→本地换算", () => {
    const toLocal = (unixMs: number): number => unixMs - 1_000_000;
    const t = castTimingOf({ windupMs: 150, commitAtUnixMs: 1_000_500, recoveryEndUnixMs: 1_000_650 }, "swing", toLocal);
    expect(t).toEqual({ style: "swing", startMs: 350, commitMs: 500, endMs: 650 });
  });

  it("现有字段换算出同样的量：剑修普攻前摇 150、后摇 150", () => {
    const abs = legacyCastTimes({ windupMs: 150, commitAtMs: 150, recoveryMs: 150, windupRemainingMs: 150 }, 2000);
    expect(abs).toEqual({ windupMs: 150, commitAtUnixMs: 2150, recoveryEndUnixMs: 2300 });
    expect(castTimingOf(abs, "swing").endMs).toBe(2300);
  });
});

describe("移动打断（普攻规则）", () => {
  const t = castTimingOf({ windupMs: 150, commitAtUnixMs: 150, recoveryEndUnixMs: 300 }, "swing");
  const s: ActorAnimState = { ...idle, cast: t };
  it("前摇内移动：这次攻击取消，回到跑动", () => {
    expect(actionAt(s, 100, true).action).toBe("run");
    expect(actionAt(s, 100, false).action).toBe("swing");
  });

  it("挥出那一下不被移动打断；后摇内移动提前结束收招", () => {
    expect(actionAt(s, 150 + cfg.strikeMs / 2, true).action).toBe("swing");
    expect(actionAt(s, 150 + cfg.strikeMs + 1, true).action).toBe("run");
    expect(actionAt(s, 150 + cfg.strikeMs + 1, false).action).toBe("swing");
  });
});

describe("动作时间线：各时间点播什么动作、到哪一帧", () => {
  const timing = castTiming({ windupMs: 400, commitAtMs: 400, recoveryMs: 0, windupRemainingMs: 400 }, 0, "swing");
  const casting: ActorAnimState = { ...idle, cast: timing };

  it("前摇期间播起手，进度不超过起手比例", () => {
    const a = actionAt(casting, 200, false);
    expect(a.action).toBe("swing");
    expect(a.progress).toBeGreaterThan(0);
    expect(a.progress).toBeLessThanOrEqual(cfg.windupFrac);
    expect(actionAt(casting, 399, false).progress).toBeLessThanOrEqual(cfg.windupFrac);
  });

  it("提交时刻挥出：提交后进度越过起手比例，挥出时长内到 1", () => {
    expect(actionAt(casting, 400 + cfg.strikeMs / 2, false).progress).toBeGreaterThan(cfg.windupFrac);
    expect(actionAt(casting, 400 + cfg.strikeMs, false).progress).toBe(1);
  });

  it("收招停在最后一帧，结束后回到站立或跑动", () => {
    expect(actionAt(casting, timing.endMs - 1, false).action).toBe("swing");
    expect(actionAt(casting, timing.endMs, false).action).toBe("stance");
    expect(actionAt(casting, timing.endMs, true).action).toBe("run");
  });

  it("前摇为 0 的普攻：一收到就挥出", () => {
    const instant = castTiming({ windupMs: 0, commitAtMs: 0, recoveryMs: 0, windupRemainingMs: 0 }, 100, "swing");
    expect(actionAt({ ...idle, cast: instant }, 100, false).progress).toBeGreaterThanOrEqual(cfg.windupFrac);
  });

  it("受击：受击时长内播 hit，之后恢复；出招中不被受击打断", () => {
    expect(actionAt({ ...idle, hitAtMs: 50 }, 60, false).action).toBe("hit");
    expect(actionAt({ ...idle, hitAtMs: 50 }, 50 + cfg.hitMs, false).action).toBe("stance");
    expect(actionAt({ ...casting, hitAtMs: 100 }, 150, false).action).toBe("swing");
  });

  it("死亡优先于一切，按死亡后经过的时间播（播一次停在最后一帧由帧表决定）", () => {
    const a = actionAt({ ...casting, hitAtMs: 100, diedAtMs: 120 }, 500, true);
    expect(a.action).toBe("die");
    expect(a.mode).toBe("clock");
    expect(a.elapsedMs).toBe(380);
  });
});

describe("帧与动作回退", () => {
  it("进度换帧：0 是第一帧，1 是最后一帧", () => {
    expect(frameOfProgress(0, 4)).toBe(0);
    expect(frameOfProgress(0.45, 4)).toBe(1);
    expect(frameOfProgress(1, 4)).toBe(3);
    expect(frameOfProgress(0.5, 1)).toBe(0);
  });

  it("精灵缺动作时回退到相近的，最后回退站立", () => {
    const has = (names: string[]) => (n: string) => names.includes(n);
    expect(pickAction("swing", has(["stance", "cast"]))).toBe("cast");
    expect(pickAction("hit", has(["stance", "block"]))).toBe("block");
    expect(pickAction("die", has(["stance", "critdie"]))).toBe("critdie");
    expect(pickAction("hit", has(["stance"]))).toBe("stance");
    expect(pickAction("run", has(["run", "stance"]))).toBe("run");
  });
});

describe("P1-S07 接入：CastStarted 带绝对时刻时优先用它", () => {
  const ev = { windupMs: 100, commitAtMs: 100, recoveryMs: 150, windupRemainingMs: 100, commitAtUnixMs: 50_100, recoveryEndUnixMs: 50_250 };
  // 服务端时间 = 本地时间 + 40_000
  const toLocal = (u: number): number => u - 40_000;

  it("挥出与收招按服务端绝对时刻换成本地时刻，不再按收到时刻推算", () => {
    const t = castTiming(ev, 999, "swing", toLocal);
    expect(t.commitMs).toBe(10_100);
    expect(t.startMs).toBe(10_000);
    expect(t.endMs).toBeGreaterThanOrEqual(10_250);
  });

  it("没有绝对时刻（0）或没给换算时退回旧算法", () => {
    const legacy = castTiming({ ...ev, commitAtUnixMs: 0, recoveryEndUnixMs: 0 }, 1000, "swing", toLocal);
    // 旧算法：收到时前摇刚开始（剩余 100），挥出在收到后 100 毫秒。
    expect(legacy.commitMs).toBe(1100);
    expect(castTiming(ev, 1000, "swing").commitMs).toBe(1100);
  });
});

describe("帧表给了 hit_frame：挥出那一刻正好显示命中帧（只对齐画面，不改伤害时序）", () => {
  // 6 帧、命中帧 3；前摇占进度 0–0.45（fx-config windupFrac），挥出在 0.45。
  it("前摇内播 0 到 hit_frame−1，挥出时刻就是 hit_frame，之后播到最后一帧", () => {
    expect(frameOfProgressHit(0, 6, 3)).toBe(0);
    expect(frameOfProgressHit(0.3, 6, 3)).toBe(2);
    expect(frameOfProgressHit(0.4499, 6, 3)).toBe(2);
    expect(frameOfProgressHit(0.45, 6, 3)).toBe(3);
    expect(frameOfProgressHit(0.8, 6, 3)).toBe(4);
    expect(frameOfProgressHit(1, 6, 3)).toBe(5);
  });

  it("hit_frame 为 0：没有前摇帧，起手就停在第 0 帧", () => {
    expect(frameOfProgressHit(0.2, 4, 0)).toBe(0);
    expect(frameOfProgressHit(1, 4, 0)).toBe(3);
  });
});

// 九尾狐王（总指挥 2026-12-29）：幻影、灵域两招播帧表里的专用动作，扇形那招照常 attack（swing）；精灵没有该动作时照旧回退。
describe("技能专用动作（fx-config actions.skillActions）", () => {
  it("按技能取专用动作名，没登记的没有", () => {
    expect(castVariantOf("w01_phantom_m108")).toBe("attack_phantom");
    expect(castVariantOf("w01_field_m108")).toBe("attack_field");
    expect(castVariantOf("w01_fan_m108")).toBeUndefined();
  });
  it("出招期间动作帧带上专用动作名，出招外不带", () => {
    const timing = { ...castTiming({ windupMs: 600, commitAtMs: 600, recoveryMs: 600, windupRemainingMs: 600 }, 0, "swing"), variant: "attack_phantom" };
    const s: ActorAnimState = { cast: timing, hitAtMs: null, diedAtMs: null };
    expect(actionAt(s, 300, false)).toMatchObject({ action: "swing", variant: "attack_phantom" });
    expect(actionAt(s, 5000, false).variant).toBeUndefined();
  });
  it("精灵有专用动作就播它，没有就按原动作回退", () => {
    const frame = { action: "swing" as const, mode: "progress" as const, progress: 0.2, elapsedMs: 100, variant: "attack_field" };
    expect(pickFrameAction(frame, (n) => n === "attack_field" || n === "swing")).toBe("attack_field");
    expect(pickFrameAction(frame, (n) => n === "swing")).toBe("swing");
  });
  // 服务端 CastStarted.anim（后端 2026-12-31）：有值就用它，空串或没有按 fx-config 的登记；图集里找不到时退回 attack 并报一次（总指挥）。
  it("服务端给的动作名优先于本地登记，空串当没给", () => {
    expect(castVariantOf("w02_miasma_m208", "attack_miasma")).toBe("attack_miasma");
    expect(castVariantOf("w01_phantom_m108", "attack_other")).toBe("attack_other");
    expect(castVariantOf("w01_phantom_m108", "")).toBe("attack_phantom");
    expect(castVariantOf("n02_bolt_m208", "")).toBeUndefined();
  });
  it("图集里没有指定的动作：退回 attack（swing），并报告缺的动作名", () => {
    const missing: string[] = [];
    const frame = { action: "swing" as const, mode: "progress" as const, progress: 0.2, elapsedMs: 100, variant: "attack_tide" };
    expect(pickFrameAction(frame, (n) => n === "swing", (v) => missing.push(v))).toBe("swing");
    expect(missing).toEqual(["attack_tide"]);
    expect(pickFrameAction(frame, (n) => n === "attack_tide" || n === "swing", (v) => missing.push(v))).toBe("attack_tide");
    expect(missing).toEqual(["attack_tide"]);
  });
});
