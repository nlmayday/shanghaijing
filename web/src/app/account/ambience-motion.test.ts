import { describe, expect, it } from "vitest";
import { DEVICE_SETTINGS_KEY } from "../panels/settings/settings-store";
import { settingDef } from "../panels/settings/settings-model";
import config from "./ambience-config.json";
import { debugIntervalS, makeParticles, motionAllowed, nextDelayMs, readMotionSetting } from "./ambience-motion";

const store = (raw: string | null): { getItem: (k: string) => string | null } => ({ getItem: (k) => (k === DEVICE_SETTINGS_KEY ? raw : null) });

describe("动效开关：设置与系统减弱动效", () => {
  it("配置里的存储键和设置项编号与设置模块一致", () => {
    expect(config.storageKey).toBe(DEVICE_SETTINGS_KEY);
    expect(settingDef(config.settingId).scope).toBe("device");
  });

  it("没存过设置：开", () => {
    expect(readMotionSetting(store(null))).toBe(true);
    expect(readMotionSetting(null)).toBe(true);
  });

  it("设置里关了：关；开着：开", () => {
    expect(readMotionSetting(store(JSON.stringify({ ui_motion: false })))).toBe(false);
    expect(readMotionSetting(store(JSON.stringify({ ui_motion: true })))).toBe(true);
  });

  it("存储内容损坏或读取抛错：按默认开，不报错", () => {
    expect(readMotionSetting(store("{坏"))).toBe(true);
    expect(readMotionSetting({ getItem: () => { throw new Error("blocked"); } })).toBe(true);
  });

  it("系统要求减弱动效时一律关，不看设置", () => {
    expect(motionAllowed({ reducedMotion: true, setting: true })).toBe(false);
    expect(motionAllowed({ reducedMotion: false, setting: false })).toBe(false);
    expect(motionAllowed({ reducedMotion: false, setting: true })).toBe(true);
  });
});

describe("随机间隔", () => {
  const range = { minIntervalS: 8, maxIntervalS: 15 };

  it("随机数取 0 与接近 1 时落在 8 到 15 秒之间", () => {
    expect(nextDelayMs(range, () => 0)).toBe(8000);
    expect(nextDelayMs(range, () => 0.999999)).toBeLessThanOrEqual(15000);
    expect(nextDelayMs(range, () => 0.5)).toBe(11500);
  });

  it("扫一遍随机数，永远不出范围", () => {
    for (let i = 0; i <= 100; i += 1) {
      const ms = nextDelayMs(range, () => i / 100);
      expect(ms).toBeGreaterThanOrEqual(8000);
      expect(ms).toBeLessThanOrEqual(15000);
    }
  });

  it("流星配置的间隔在 8 到 15 秒", () => {
    expect(config.login.meteor.minIntervalS).toBeGreaterThanOrEqual(8);
    expect(config.login.meteor.maxIntervalS).toBeLessThanOrEqual(15);
  });

  it("调试参数只在开发构建生效：给秒数就用它，没给或不合法返回 null", () => {
    expect(debugIntervalS("#/dev/screens?s=login&amb_meteor=1.5", true)).toBe(1.5);
    expect(debugIntervalS("#/dev/screens?s=login&amb_meteor=1.5", false)).toBeNull();
    expect(debugIntervalS("#/dev/screens?s=login", true)).toBeNull();
    expect(debugIntervalS("#/dev/screens?amb_meteor=abc", true)).toBeNull();
    expect(debugIntervalS("#/dev/screens?amb_meteor=0", true)).toBeNull();
  });
});

describe("灵光粒子与花瓣", () => {
  const p = config.login.particles;

  it("个数、范围按配置，同一种子每次一样", () => {
    const a = makeParticles(p);
    expect(a).toHaveLength(p.count);
    expect(makeParticles(p)).toEqual(a);
    for (const x of a) {
      expect(x.leftPct).toBeGreaterThanOrEqual(p.zone.leftPct);
      expect(x.leftPct).toBeLessThanOrEqual(p.zone.rightPct);
      expect(x.topPct).toBeGreaterThanOrEqual(p.zone.topPct);
      expect(x.topPct).toBeLessThanOrEqual(p.zone.bottomPct);
      expect(x.durationS).toBeGreaterThanOrEqual(p.durationS[0] ?? 0);
      expect(x.durationS).toBeLessThanOrEqual(p.durationS[1] ?? 0);
      expect(x.delayS).toBeLessThanOrEqual(0);
    }
  });

  it("动画元素总数不超过 60（登录页与选角页各自合计）", () => {
    const login = config.login.mist.length + config.login.particles.count + 4;
    const roster = config.roster.mist.length + config.roster.petals.count + 3;
    expect(login).toBeLessThanOrEqual(60);
    expect(roster).toBeLessThanOrEqual(60);
  });
});
