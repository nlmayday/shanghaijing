// 单位画面尺寸按资源 ID 配置（P1-C19，render-config.json 的 unitFit）。纯计算，不碰 PixiJS。
// 例：练功木桩的占位精灵是 Flare 的大石柱，比人还高；配 heightM 把它缩到约 1.2 米，
// 或配 draw: "stake" 改画程序化木桩。不按代码分支写死某个资源。
import config from "../render-config.json";
import { worldCircleRadiiPx } from "../projection";
import { FACING_CAMERA_ROW, type SpriteFile } from "../sprites/flare-sprite";

export interface UnitFit {
  readonly heightM?: number;
  readonly draw?: "stake";
  /** 序列帧图集的显示倍率：乘在帧表 scale 上（首领放大用），只改外观。 */
  readonly displayMul?: number;
}

/** 人形单位的默认高度（米），与 actor 的头顶位置、遮挡包围框一致。 */
const HUMAN_HEIGHT_M = 1.75;
const FIT = config.unitFit.byResource as unknown as Readonly<Record<string, UnitFit>>;
/** 参考帧锚点 y 在帧表格子里的位置（[x, y, 宽, 高, 锚点x, 锚点y]）。 */
const ANCHOR_Y = 5;

export function unitFitOf(id: string): UnitFit | null {
  return FIT[id] ?? null;
}

/** 精灵缩放：配了 heightM 时把参考帧脚底以上 footPx 像素缩放到目标高度，否则 Flare 通用缩放。 */
export function spriteScaleFor(id: string | null, footPx: number): number {
  const h = id === null ? undefined : unitFitOf(id)?.heightM;
  if (h === undefined || footPx <= 0) return config.flareSpriteScale;
  return (h * config.metreHeightPx) / footPx;
}

/** 序列帧图集的缩放：帧表 scale 乘该资源的 displayMul（没配为 1）。 */
export function atlasScaleFor(id: string | null, atlasScale: number): number {
  const mul = id === null ? undefined : unitFitOf(id)?.displayMul;
  return atlasScale * (mul ?? 1);
}

/** 参考帧（站立第 0 帧面向镜头）的脚底以上像素；没有站立动作时为 0。 */
export function referenceFootPx(file: SpriteFile): number {
  const rect = file.actions["stance"]?.frames[0]?.[FACING_CAMERA_ROW];
  return rect ? rect[ANCHOR_Y] : 0;
}

/** 头顶内容与遮挡包围框的高度（基准像素）：单层且配了 heightM 时用它，否则人高。 */
export function bodyHeightPx(ids: readonly string[]): number {
  const only = ids.length === 1 ? ids[0] : undefined;
  const h = only === undefined ? undefined : unitFitOf(only)?.heightM;
  return (h ?? HUMAN_HEIGHT_M) * config.metreHeightPx;
}

/** 程序化木桩的画面尺寸（基准像素）：柱高、半宽、顶面椭圆的竖半轴。 */
export function stakeShape(heightM: number): { heightPx: number; halfWidthPx: number; topRyPx: number } {
  const { rx, ry } = worldCircleRadiiPx(config.unitFit.stakeRadiusM);
  return { heightPx: heightM * config.metreHeightPx, halfWidthPx: rx, topRyPx: ry };
}
