// 设置项清单与显示规则（P2-C11；04_ux/02 §4.9 UI-SET-001；02_requirements/15 §12；04_ux/01 §9）。
// 本阶段五个分类（画面、音频、操作、镜头、可访问性 UI-SET-003）；社交、通知在后续阶段。每项标明账号同步或仅本设备：
// 操作方案按账号（客户端只报告意图，值以服务端视图为准），画面、音量、镜头按设备（写本地存储）。
// 这些是客户端显示偏好，不是玩法数值；危险预警、敌我关系标识不在任何一项的控制范围内（displayOf 固定为 always）。
import { presetMetersAcross, type CameraPreset } from "../../../world/camera-frame";
import renderConfig from "../../../world/render-config.json";
import type { RenderQuality } from "../../../world/scene/telegraph-style";
import { LOOT_CATEGORIES, QUALITY_ORDER, type AutoPickRules, type LootCategory } from "../loot/loot-model";
import defaults from "./settings-defaults.json";
import { PREF_OPTIONS } from "../../device-prefs";

export const SETTINGS_SCREEN = "UI-SET-001";

export const SETTING_CATEGORIES = ["graphics", "audio", "controls", "camera", "access"] as const;
export type SettingCategory = (typeof SETTING_CATEGORIES)[number];

/** 窗口标签页：五个分类加“帮助”（教学重看列表）。 */
export const SETTINGS_TABS = [...SETTING_CATEGORIES, "help"] as const;
export type SettingsTab = (typeof SETTINGS_TABS)[number];

export type SettingScope = "account" | "device";
export type SettingValue = boolean | string | number;
export type SettingValues = Readonly<Record<string, SettingValue>>;

interface DefBase {
  readonly id: string;
  readonly category: SettingCategory;
  readonly scope: SettingScope;
  /** 开发中的项，正式开放与否待 UX：行上标“试用”。 */
  readonly trial?: boolean;
  /** 选项旁显示的米数（镜头档位：横向可见约多少米），取渲染配置。 */
  readonly optionMeters?: Readonly<Record<string, number>>;
}

export type SettingDef = DefBase &
  (
    | { readonly kind: "toggle"; readonly defaultValue: boolean }
    | { readonly kind: "choice"; readonly options: readonly string[]; readonly defaultValue: string }
    | { readonly kind: "range"; readonly min: number; readonly max: number; readonly step: number; readonly defaultValue: number }
  );

const QUALITIES = ["high", "low"] as const satisfies readonly RenderQuality[];

type DefaultKind = "boolean" | "string" | "number";
type DefaultOf<K extends DefaultKind> = K extends "boolean" ? boolean : K extends "string" ? string : number;

/** 从默认值配置取一项（settings-defaults.json）；缺项或类型不对直接报错，不静默放行。 */
export function defaultFrom<K extends DefaultKind>(values: Readonly<Record<string, unknown>>, id: string, kind: K): DefaultOf<K> {
  const v = values[id];
  if (typeof v !== kind) throw new Error(`settings-defaults: "${id}" must be a ${kind}`);
  return v as DefaultOf<K>;
}

const VALUES: Readonly<Record<string, unknown>> = defaults.values;
const bool = (id: string): boolean => defaultFrom(VALUES, id, "boolean");
const str = (id: string): string => defaultFrom(VALUES, id, "string");
const num = (id: string): number => defaultFrom(VALUES, id, "number");

const volume = (id: string): SettingDef => ({ id, category: "audio", scope: "device", kind: "range", min: 0, max: 100, step: 5, defaultValue: num(id) });

/** 镜头档位（标“试用”）：标准是 mir3 比例的固定像素镜头，近、中、远是在它上面乘的系数；“约多少米”按参照窗口（1920×1080）横向算。 */
const CAMERA_PRESETS = renderConfig.cameraPresets;
const cameraMeters = Object.fromEntries((Object.keys(CAMERA_PRESETS) as CameraPreset[]).map((k) => [k, Math.round(presetMetersAcross(k))]));

/**
 * 画面只放本阶段渲染已有的项：画质两档（与预警画法共用）、帧率上限、队友特效透明度、伤害数字。
 * 分辨率、阴影、粒子等渲染还没有的项不渲染；摇杆固定或浮动是手机项（P9）。
 */
export const SETTING_DEFS: readonly SettingDef[] = [
  { id: "quality", category: "graphics", scope: "device", kind: "choice", options: QUALITIES, defaultValue: str("quality") },
  { id: "clarity", category: "graphics", scope: "device", kind: "choice", options: ["auto", "high", "standard"], defaultValue: str("clarity") },
  { id: "frame_cap", category: "graphics", scope: "device", kind: "choice", options: ["60", "30"], defaultValue: str("frame_cap") },
  { id: "ally_fx_opacity", category: "graphics", scope: "device", kind: "range", min: 0, max: 100, step: 10, defaultValue: num("ally_fx_opacity"), trial: true },
  { id: "damage_numbers", category: "graphics", scope: "device", kind: "toggle", defaultValue: bool("damage_numbers") },
  { id: "ui_motion", category: "graphics", scope: "device", kind: "toggle", defaultValue: bool("ui_motion") },
  volume("vol_master"),
  volume("vol_music"),
  volume("vol_ambient"),
  volume("vol_skill"),
  volume("vol_voice"),
  volume("vol_prompt"),
  { id: "click_move", category: "controls", scope: "account", kind: "toggle", defaultValue: bool("click_move") },
  { id: "auto_attack", category: "controls", scope: "account", kind: "toggle", defaultValue: bool("auto_attack"), trial: true },
  { id: "confirm_hostile", category: "controls", scope: "account", kind: "toggle", defaultValue: bool("confirm_hostile") },
  { id: "confirm_heavy_red", category: "controls", scope: "account", kind: "toggle", defaultValue: bool("confirm_heavy_red") },
  // 自动拾取（P2-C13；02_requirements/15 §6.4、§12）：按账号，品类与最低品阶可配；默认值在 settings-defaults.json（占位，待设计确认）。
  { id: "auto_pick", category: "controls", scope: "account", kind: "toggle", defaultValue: bool("auto_pick") },
  ...LOOT_CATEGORIES.map((c): SettingDef => ({ id: `auto_pick_${c}`, category: "controls", scope: "account", kind: "toggle", defaultValue: bool(`auto_pick_${c}`) })),
  { id: "auto_pick_min_quality", category: "controls", scope: "account", kind: "choice", options: QUALITY_ORDER, defaultValue: str("auto_pick_min_quality") },
  { id: "camera_preset", category: "camera", scope: "device", kind: "choice", options: Object.keys(CAMERA_PRESETS), defaultValue: str("camera_preset"), trial: true, optionMeters: cameraMeters },
  // 可访问性（UI-SET-003；04_ux/02 §10）：字号三档、高对比、三套色觉方案；闪光、镜头抖动、动态模糊可降低。
  // 选项表与 app/device-prefs.ts 的 PREF_OPTIONS 一致（首屏用那份，不导入本清单）。危险判定范围不受任何一项影响。
  { id: "font_scale", category: "access", scope: "device", kind: "choice", options: PREF_OPTIONS.font_scale, defaultValue: str("font_scale") },
  { id: "contrast", category: "access", scope: "device", kind: "choice", options: PREF_OPTIONS.contrast, defaultValue: str("contrast") },
  { id: "color_vision", category: "access", scope: "device", kind: "choice", options: PREF_OPTIONS.color_vision, defaultValue: str("color_vision") },
  { id: "flash", category: "access", scope: "device", kind: "range", min: 0, max: 100, step: 10, defaultValue: num("flash") },
  { id: "camera_shake", category: "access", scope: "device", kind: "toggle", defaultValue: bool("camera_shake") },
  { id: "motion_blur", category: "access", scope: "device", kind: "toggle", defaultValue: bool("motion_blur") },
];

export function settingDef(id: string): SettingDef {
  const def = SETTING_DEFS.find((d) => d.id === id);
  if (def === undefined) throw new Error(`unknown setting: ${id}`);
  return def;
}

export function defaultValues(): SettingValues {
  return Object.fromEntries(SETTING_DEFS.map((d) => [d.id, d.defaultValue]));
}

/** 校验一个取值：类型不对、选项之外、越界或不在步长上都退回默认值。 */
export function valueOf(def: SettingDef, raw: unknown): SettingValue {
  if (def.kind === "toggle") return typeof raw === "boolean" ? raw : def.defaultValue;
  if (def.kind === "choice") return typeof raw === "string" && def.options.includes(raw) ? raw : def.defaultValue;
  const ok = typeof raw === "number" && Number.isInteger(raw) && raw >= def.min && raw <= def.max && (raw - def.min) % def.step === 0;
  return ok ? raw : def.defaultValue;
}

/** 世界层读的显示规则：预警与敌我标识固定为 always，不受任何设置影响。 */
export interface DisplaySettings {
  readonly quality: RenderQuality;
  readonly telegraphs: "always";
  readonly relationMarks: "always";
  readonly damageNumbers: boolean;
  readonly allyFxOpacityPct: number;
}

export function displayOf(values: SettingValues): DisplaySettings {
  const quality = valueOf(settingDef("quality"), values["quality"]) === "low" ? "low" : "high";
  return {
    quality,
    telegraphs: "always",
    relationMarks: "always",
    damageNumbers: valueOf(settingDef("damage_numbers"), values["damage_numbers"]) === true,
    allyFxOpacityPct: Number(valueOf(settingDef("ally_fx_opacity"), values["ally_fx_opacity"])),
  };
}

export interface ResetPlan {
  readonly account: readonly SettingDef[];
  readonly device: readonly SettingDef[];
}

/** 恢复默认的范围：当前分类的全部项，分账号同步与仅本设备两组。 */
export function resetPlan(category: SettingCategory): ResetPlan {
  const defs = SETTING_DEFS.filter((d) => d.category === category);
  return { account: defs.filter((d) => d.scope === "account"), device: defs.filter((d) => d.scope === "device") };
}

/** 自动拾取规则（P2-C13）：拾取意图由 loot-model 的 autoPickTargets 按它生成，仍由服务端判定。 */
export function autoPickOf(values: SettingValues): AutoPickRules {
  const on = (id: string): boolean => valueOf(settingDef(id), values[id]) === true;
  const min = String(valueOf(settingDef("auto_pick_min_quality"), values["auto_pick_min_quality"]));
  const categories: readonly LootCategory[] = LOOT_CATEGORIES.filter((c) => on(`auto_pick_${c}`));
  return { enabled: on("auto_pick"), categories, minQuality: QUALITY_ORDER.find((q) => q === min) ?? "fan" };
}
