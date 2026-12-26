// 设置里的设备项交给世界层（P2-C11 世界接线）：画质、伤害数字、队友特效不透明度、帧率上限、镜头远近；
// 可访问性（UI-SET-003）的镜头抖动开关与闪光强度。
// 设置值变化时由本地存储的订阅推过来，只推变了的项；世界循环不在每帧读本地存储。
// 危险预警与敌我关系标识不在这里（displayOf 固定 always），任何设置都不影响它们。
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { displayOf, settingDef, valueOf, type SettingValues } from "../app/panels/settings/settings-model";
import type { FxCueKind } from "./fx/types";
import type { RenderClarity } from "./render-resolution";
import type { RenderQuality } from "./scene/telegraph-style";

const PERCENT = 100;

export interface WorldDisplay {
  readonly quality: RenderQuality;
  readonly damageNumbers: boolean;
  /** 队友特效的不透明度，0–1。 */
  readonly allyFxAlpha: number;
  readonly maxFps: number;
  readonly cameraPreset: string;
  readonly clarity: RenderClarity;
  readonly cameraShake: boolean;
  /** 闪光强度，0–1；0 时不画闪光。 */
  readonly flashScale: number;
}

const CLARITIES: readonly RenderClarity[] = ["auto", "high", "standard"];
const clarityOf = (v: unknown): RenderClarity => CLARITIES.find((c) => c === v) ?? "auto";

export function worldDisplayOf(values: SettingValues): WorldDisplay {
  const d = displayOf(values);
  return {
    quality: d.quality,
    damageNumbers: d.damageNumbers,
    allyFxAlpha: d.allyFxOpacityPct / PERCENT,
    maxFps: Number(valueOf(settingDef("frame_cap"), values["frame_cap"])),
    cameraPreset: String(valueOf(settingDef("camera_preset"), values["camera_preset"])),
    clarity: clarityOf(valueOf(settingDef("clarity"), values["clarity"])),
    cameraShake: valueOf(settingDef("camera_shake"), values["camera_shake"]) === true,
    flashScale: Number(valueOf(settingDef("flash"), values["flash"])) / PERCENT,
  };
}

export interface WorldDisplayTarget {
  setQuality(quality: RenderQuality): void;
  setDamageNumbers(on: boolean): void;
  setAllyFxAlpha(alpha: number): void;
  setMaxFps(fps: number): void;
  setCameraPreset(preset: string): void;
  setClarity(clarity: RenderClarity): void;
  setCameraShake(on: boolean): void;
  setFlashScale(scale: number): void;
}

export interface DisplaySource {
  readonly get: () => SettingValues;
  readonly subscribe: (listener: () => void) => () => void;
}

/** 按项推送：prev 为空时全部推一遍，否则只推与上次不同的项。 */
function push(target: WorldDisplayTarget, prev: WorldDisplay | null, next: WorldDisplay): void {
  if (prev?.quality !== next.quality) target.setQuality(next.quality);
  if (prev?.damageNumbers !== next.damageNumbers) target.setDamageNumbers(next.damageNumbers);
  if (prev?.allyFxAlpha !== next.allyFxAlpha) target.setAllyFxAlpha(next.allyFxAlpha);
  if (prev?.maxFps !== next.maxFps) target.setMaxFps(next.maxFps);
  if (prev?.cameraPreset !== next.cameraPreset) target.setCameraPreset(next.cameraPreset);
  if (prev?.clarity !== next.clarity) target.setClarity(next.clarity);
  if (prev?.cameraShake !== next.cameraShake) target.setCameraShake(next.cameraShake);
  if (prev?.flashScale !== next.flashScale) target.setFlashScale(next.flashScale);
}

/** 绑定时把当前值推一遍，之后每次设置变化只推变了的项；返回解绑函数。 */
export function bindWorldDisplay(source: DisplaySource, target: WorldDisplayTarget): () => void {
  let current = worldDisplayOf(source.get());
  push(target, null, current);
  return source.subscribe(() => {
    const next = worldDisplayOf(source.get());
    push(target, current, next);
    current = next;
  });
}

/** 按“队友特效”降低不透明度的表现类别：施放、命中、效果。区域与预警类表现不降低。 */
const DIMMABLE: ReadonlySet<FxCueKind> = new Set<FxCueKind>(["cast", "impact", "effect"]);

/**
 * 这条表现是否按“队友特效”降低不透明度：来源是自己以外的玩家、非关键类别，并且不是明确的敌方。
 * isAlly：true 队友、false 敌方、null 没有敌我数据。总指挥 2026-12-26 裁定按 P2-C12 原文“默认降低”：没有敌我数据时
 * 别的玩家的施放、命中、效果也调淡（覆盖 2026-12-02 的“一律不调淡”）。自己、怪物、来源不明的不降低；区域与预警不降低。
 */
export function dimmedAsAlly(
  cue: { readonly kind: FxCueKind; readonly sourceId: bigint },
  selfId: bigint | null,
  entities: ReadonlyMap<bigint, { readonly kind: EntityKind }>,
  isAlly: (entityId: bigint) => boolean | null,
): boolean {
  if (!DIMMABLE.has(cue.kind) || cue.sourceId === selfId) return false;
  return entities.get(cue.sourceId)?.kind === EntityKind.PLAYER && isAlly(cue.sourceId) !== false;
}
