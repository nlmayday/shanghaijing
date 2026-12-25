// 地面掉落的表现取值（P2-C13，纯函数，不含 PixiJS）：光柱高度、标签内容、可见性、标签错开。
// 品阶用光柱高度加名称标签表示，不只靠颜色（03_content/03 §7 末条）；归属标记、保护剩余、总剩余都按服务端给的
// 绝对到期时刻与注入的“现在”算（02_requirements/15 §6.4）。拾取保护状态只由界面标记，不画进资产。
// 只从拾取列表的模型取类型，不取函数：世界分包与 HUD 分包共用运行时模块会把 HUD 分包拖进世界分包（包体积检查）。
import type { LootDrop, LootOwner } from "../../app/panels/loot/loot-model";
import type { QualityId } from "../../ui/types";
import { worldToScreen } from "../projection";
import config from "../render-config.json";

const cfg = config.loot;
const MS_PER_S = 1000;

/** 剩余秒数（向上取整，到期为 0），与拾取列表同一口径（loot-model.secondsLeft）。 */
const secondsLeft = (atMs: number, nowMs: number): number => Math.max(0, Math.ceil((atMs - nowMs) / MS_PER_S));

/** 地面上的一件掉落：掉落事实加世界坐标（米）。 */
export interface GroundLoot extends LootDrop {
  /** 物品模板 ID（服务端掉落给出；本地脚本掉落可无）。 */
  readonly templateId?: string;
  readonly xM: number;
  readonly yM: number;
}

export interface LootLabel {
  readonly name: string;
  readonly quality: QualityId;
  readonly owner: LootOwner;
  /** 归属保护剩余秒数；没有保护或已过保护为 null。 */
  readonly protectLeftS: number | null;
  readonly totalLeftS: number;
  /** 自己的高价值物即将到期（强提示）。 */
  readonly urgent: boolean;
}

export function groundLootOf(drop: LootDrop, at: { readonly x: number; readonly y: number }): GroundLoot {
  return { ...drop, xM: at.x, yM: at.y };
}

/** 光柱高度（世界像素）。 */
export function beamHeightPx(quality: QualityId): number {
  return cfg.beamHeightPx[quality];
}

export function lootLabelOf(drop: LootDrop, nowMs: number, urgentWarnMs: number): LootLabel {
  // 专属掉落保护到消失为止，不写倒计时（不会转公开）。
  const protect = drop.protectUntilMs === null || drop.personal === true ? 0 : secondsLeft(drop.protectUntilMs, nowMs);
  const left = drop.expiresAtMs - nowMs;
  // 与 loot-model.isUrgent 同一口径：提前量按服务端逐件下发的值，没给时用配置。
  const lead = drop.warnLeadMs !== undefined && drop.warnLeadMs > 0 ? drop.warnLeadMs : urgentWarnMs;
  return {
    name: drop.name,
    quality: drop.quality,
    owner: drop.owner,
    protectLeftS: protect > 0 ? protect : null,
    totalLeftS: secondsLeft(drop.expiresAtMs, nowMs),
    urgent: drop.owner === "self" && drop.highValue && left > 0 && left <= lead,
  };
}

/** 要画的掉落：去掉到期的，按脚底屏幕 y 由远到近（近的后画、盖在上面）。 */
/** inLimit：大屏上限框过滤（scene/limit-filter.ts），框外的掉落不画光柱也不画标签。 */
export function visibleGroundLoot(drops: readonly GroundLoot[], nowMs: number, inLimit: (p: { sx: number; sy: number }) => boolean = () => true): readonly GroundLoot[] {
  const sy = (d: GroundLoot): number => worldToScreen({ x: d.xM, y: d.yM }).sy;
  return drops.filter((d) => nowMs < d.expiresAtMs && inLimit(worldToScreen({ x: d.xM, y: d.yM }))).sort((a, b) => sy(a) - sy(b));
}

export interface LabelAnchor {
  readonly id: string;
  /** 标签底边中心（世界像素）。 */
  readonly sx: number;
  readonly sy: number;
}

/**
 * 标签错开：按给定顺序放，和已放好的框重叠就往上抬一个标签高，最多 labelMaxLift 级（再多保持原位）。
 * 标签按屏幕像素固定大小，世界像素里的框乘界面系数 uiScale。返回每块的纵向偏移（世界像素，负为向上）。
 */
export function stackLootLabels(anchors: readonly LabelAnchor[], uiScale: number): ReadonlyMap<string, number> {
  const w = cfg.labelBoxWidthPx * uiScale;
  const h = cfg.labelBoxHeightPx * uiScale;
  const placed: { left: number; right: number; top: number; bottom: number }[] = [];
  const out = new Map<string, number>();
  const hits = (left: number, right: number, bottom: number): boolean => placed.some((p) => left < p.right && right > p.left && bottom - h < p.bottom && bottom > p.top);
  for (const a of anchors) {
    const [left, right] = [a.sx - w / 2, a.sx + w / 2];
    let lift = 0;
    while (lift < cfg.labelMaxLift && hits(left, right, a.sy - lift * h)) lift += 1;
    const dy = hits(left, right, a.sy - lift * h) ? 0 : -lift * h;
    placed.push({ left, right, top: a.sy + dy - h, bottom: a.sy + dy });
    out.set(a.id, dy === 0 ? 0 : dy);
  }
  return out;
}

/** 第二行（归属、保护、剩余）平时不显示：悬停或选中时显示；自己的高价值物快到期时不悬停也显示。 */
export function lootInfoVisible(label: LootLabel, focused: boolean): boolean {
  return focused || label.urgent;
}

/** 指针（世界逻辑像素）落在哪件掉落的光柱与标签竖条里；重叠时取近的（后画、盖在上面的）。 */
export function hoveredLoot(drops: readonly GroundLoot[], point: { readonly sx: number; readonly sy: number } | null, uiScale: number, nowMs: number): string | null {
  if (point === null) return null;
  const half = cfg.hoverHalfWidthPx * uiScale;
  const shown = visibleGroundLoot(drops, nowMs);
  for (let i = shown.length - 1; i >= 0; i -= 1) {
    const d = shown[i];
    if (d === undefined) continue;
    const foot = worldToScreen({ x: d.xM, y: d.yM });
    const top = foot.sy - beamHeightPx(d.quality) - (cfg.labelGapPx + cfg.labelBoxHeightPx) * uiScale;
    if (Math.abs(point.sx - foot.sx) <= half && point.sy <= foot.sy + half / 2 && point.sy >= top) return d.dropId;
  }
  return null;
}
