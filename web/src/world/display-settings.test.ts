import { describe, expect, it, vi } from "vitest";
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { defaultValues } from "../app/panels/settings/settings-model";
import { createDeviceSettingsStore, type SettingsStorage } from "../app/panels/settings/settings-store";
import { bindWorldDisplay, dimmedAsAlly, worldDisplayOf, type WorldDisplayTarget } from "./display-settings";

// P2-C11 世界接线：设置里的设备项交给世界层，改了立即生效（订阅推送，不在每帧读本地存储）。

const memoryStorage = (): SettingsStorage => {
  const data = new Map<string, string>();
  return { getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v) };
};

const target = (): WorldDisplayTarget & { readonly calls: string[] } => {
  const calls: string[] = [];
  return {
    calls,
    setQuality: vi.fn((q) => void calls.push(`quality:${q}`)),
    setDamageNumbers: vi.fn((on) => void calls.push(`damage:${on}`)),
    setAllyFxAlpha: vi.fn((a) => void calls.push(`ally:${a}`)),
    setMaxFps: vi.fn((fps) => void calls.push(`fps:${fps}`)),
    setCameraPreset: vi.fn((p) => void calls.push(`camera:${p}`)),
    setClarity: vi.fn((c) => void calls.push(`clarity:${c}`)),
    setCameraShake: vi.fn((on) => void calls.push(`shake:${on}`)),
    setFlashScale: vi.fn((s) => void calls.push(`flash:${s}`)),
  };
};

describe("设置值换成世界层的显示参数", () => {
  it("默认值：画质、伤害数字、队友特效不透明度（0–1）、帧率上限（数字）、镜头档位", () => {
    const d = defaultValues();
    expect(worldDisplayOf(d)).toEqual({
      quality: d["quality"],
      damageNumbers: d["damage_numbers"],
      allyFxAlpha: Number(d["ally_fx_opacity"]) / 100,
      maxFps: Number(d["frame_cap"]),
      cameraPreset: d["camera_preset"],
      clarity: "auto",
      cameraShake: true,
      flashScale: 1,
    });
  });

  it("画面清晰度：自动、高、标准；非法值退回自动", () => {
    expect(worldDisplayOf({ ...defaultValues(), clarity: "standard" }).clarity).toBe("standard");
    expect(worldDisplayOf({ ...defaultValues(), clarity: "high" }).clarity).toBe("high");
    expect(worldDisplayOf({ ...defaultValues(), clarity: "ultra" }).clarity).toBe("auto");
  });

  it("帧率上限 30、伤害数字关、不透明度 0、远档", () => {
    const d = worldDisplayOf({ ...defaultValues(), frame_cap: "30", damage_numbers: false, ally_fx_opacity: 0, camera_preset: "far" });
    expect(d.maxFps).toBe(30);
    expect(d.damageNumbers).toBe(false);
    expect(d.allyFxAlpha).toBe(0);
    expect(d.cameraPreset).toBe("far");
  });

  it("可访问性（UI-SET-003）：镜头抖动开关、闪光强度换成 0–1", () => {
    const d = worldDisplayOf({ ...defaultValues(), camera_shake: false, flash: 30 });
    expect(d.cameraShake).toBe(false);
    expect(d.flashScale).toBe(0.3);
  });

  it("非法值退回默认", () => {
    const d = worldDisplayOf({ frame_cap: "999", ally_fx_opacity: 7, camera_preset: "zzz" });
    const def = worldDisplayOf(defaultValues());
    expect(d.maxFps).toBe(def.maxFps);
    expect(d.allyFxAlpha).toBe(def.allyFxAlpha);
    expect(d.cameraPreset).toBe(def.cameraPreset);
  });
});

describe("订阅设置，推给世界层", () => {
  it("绑定时把全部当前值推一遍", () => {
    const store = createDeviceSettingsStore(memoryStorage());
    const t = target();
    bindWorldDisplay(store, t);
    expect(t.calls).toEqual(["quality:high", "damage:true", "ally:0.6", "fps:60", "camera:standard", "clarity:auto", "shake:true", "flash:1"]);
  });

  it("改一项只推这一项，立即生效", () => {
    const store = createDeviceSettingsStore(memoryStorage());
    const t = target();
    bindWorldDisplay(store, t);
    t.calls.length = 0;
    store.set("camera_preset", "far");
    expect(t.calls).toEqual(["camera:far"]);
    store.set("frame_cap", "30");
    store.set("damage_numbers", false);
    store.set("ally_fx_opacity", 20);
    expect(t.calls).toEqual(["camera:far", "fps:30", "damage:false", "ally:0.2"]);
  });

  it("改与世界层无关的项（音量）不推", () => {
    const store = createDeviceSettingsStore(memoryStorage());
    const t = target();
    bindWorldDisplay(store, t);
    t.calls.length = 0;
    store.set("vol_master", 40);
    expect(t.calls).toEqual([]);
  });

  it("解绑后不再推", () => {
    const store = createDeviceSettingsStore(memoryStorage());
    const t = target();
    const off = bindWorldDisplay(store, t);
    t.calls.length = 0;
    off();
    store.set("camera_preset", "mid");
    expect(t.calls).toEqual([]);
  });
});

describe("哪些表现按“队友特效”降低不透明度", () => {
  const players = new Map([
    [2n, { kind: EntityKind.PLAYER }],
    [3n, { kind: EntityKind.MONSTER }],
  ]);
  // 总指挥 2026-12-26 裁定（P2-C12 任务原文“非关键友方特效默认降低不透明度”，覆盖 2026-12-02 的“有敌我数据之前一律不调淡”）：
  // 没有敌我数据（isAlly 回 null）时，别的玩家的施放、命中、效果按队友特效调淡；自己的不淡；明确是敌方（false）的不淡。
  const noRelation = (): boolean | null => null;
  const allAllies = (): boolean => true;
  const allHostile = (): boolean => false;

  it("没有敌我数据时，别的玩家的施放、命中、效果调淡（自己的不淡）", () => {
    for (const kind of ["cast", "impact", "effect"] as const) {
      expect(dimmedAsAlly({ kind, sourceId: 2n }, 1n, players, noRelation), kind).toBe(true);
      expect(dimmedAsAlly({ kind, sourceId: 1n }, 1n, players, noRelation), kind).toBe(false);
    }
  });

  it("明确是敌方的别的玩家不调淡", () => {
    for (const kind of ["cast", "impact", "effect"] as const) expect(dimmedAsAlly({ kind, sourceId: 2n }, 1n, players, allHostile), kind).toBe(false);
  });

  it("明确是队友的别的玩家：施放、命中、效果按队友特效处理", () => {
    for (const kind of ["cast", "impact", "effect"] as const) expect(dimmedAsAlly({ kind, sourceId: 2n }, 1n, players, allAllies), kind).toBe(true);
  });

  it("自己的、怪物的、来源不明的不降低", () => {
    expect(dimmedAsAlly({ kind: "impact", sourceId: 1n }, 1n, players, allAllies)).toBe(false);
    expect(dimmedAsAlly({ kind: "impact", sourceId: 3n }, 1n, players, allAllies)).toBe(false);
    expect(dimmedAsAlly({ kind: "impact", sourceId: 9n }, 1n, players, allAllies)).toBe(false);
  });

  it("区域与预警类表现（zone、telegraph）任何来源都不降低", () => {
    expect(dimmedAsAlly({ kind: "zone", sourceId: 2n }, 1n, players, allAllies)).toBe(false);
    expect(dimmedAsAlly({ kind: "telegraph", sourceId: 2n }, 1n, players, allAllies)).toBe(false);
    expect(dimmedAsAlly({ kind: "telegraph", sourceId: 2n }, 1n, players, noRelation)).toBe(false);
    expect(dimmedAsAlly({ kind: "impact", sourceId: 3n }, 1n, players, noRelation), "怪物不算友方").toBe(false);
  });
});
