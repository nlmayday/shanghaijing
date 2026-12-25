// 表现舞台的 PixiJS 实现（P1-F03）：C15 约定的三个绘制调用（预警/区域、闪光、弹道），
// 全部按世界坐标画成投影后的椭圆或多边形，不出图（world-projection.md §4）。
// 姿态与参数取 fx/anim.ts 与 fx-config.json；模块只能调用这三个调用，拿不到状态层。
import { Graphics, type Container } from "pixi.js";
import { flashPose, projectilePose, zonePose } from "../fx/anim";
import config from "../fx/fx-config.json";
import type { FxEffectSpec, FxFlashSpec, FxProjectileSpec, FxStage, FxTelegraphSpec } from "../fx/stage";
import { worldCircleRadiiPx, worldToScreen } from "../projection";
import { aimGeometry, type AimGeometry } from "./aim-geometry";
import { drawEffect } from "./fx-effects";
import type { Palette } from "./palette";

const MM_PER_M = 1000;
const MDEG_PER_DEG = 1000;
const MDEG_PER_RAD = (MDEG_PER_DEG * 180) / Math.PI;
const SPARKS = 6;
const SPARK_LEN = 1.35;
const TAIL = 0.35;
const FLASH_FILL = 0.35;
const FLASH_LINE_PX = 2;
const ZONE_LINE_PX = 2;
const ZONE_PULSE_LINE_PX = 1.5;
const FILL_MIN = 0.6;
const FILL_SPAN = 0.4;

type Live =
  | { readonly kind: "telegraph"; readonly bornMs: number; readonly spec: FxTelegraphSpec; readonly geometry: AimGeometry }
  | { readonly kind: "flash"; readonly bornMs: number; readonly spec: FxFlashSpec }
  | { readonly kind: "projectile"; readonly bornMs: number; readonly spec: FxProjectileSpec }
  | { readonly kind: "effect"; readonly bornMs: number; readonly spec: FxEffectSpec };

export interface PixiFxStage extends FxStage {
  /** 每帧调用：清掉上一帧，画出还活着的表现，到时的丢掉。 */
  frame(nowMs: number): void;
  activeCount(): number;
  /** 闪光强度（设置 flash，UI-SET-003），0–1：乘到闪光的不透明度上，0 时不生成闪光。预警不受影响。 */
  setFlashScale(scale: number): void;
  destroy(): void;
}

const toM = (p: { readonly xMm: number; readonly yMm: number }): { x: number; y: number } => ({ x: p.xMm / MM_PER_M, y: p.yMm / MM_PER_M });

function geometryOf(spec: FxTelegraphSpec): AimGeometry | null {
  const origin = toM(spec.origin);
  const heading = spec.facingMdeg / MDEG_PER_RAD;
  const dir = { x: Math.cos(heading), y: Math.sin(heading) };
  const radiusM = (spec.area.radiusMm ?? 0) / MM_PER_M;
  switch (spec.shape) {
    case "circle":
      return aimGeometry({ kind: "circle", radiusM }, origin, dir, origin);
    case "sector":
      return aimGeometry({ kind: "sector", radiusM, angleDeg: (spec.area.angleMdeg ?? 0) / MDEG_PER_DEG }, origin, dir, null);
    case "line":
      return aimGeometry({ kind: "rect", lengthM: (spec.area.lengthMm ?? 0) / MM_PER_M, widthM: (spec.area.widthMm ?? 0) / MM_PER_M }, origin, dir, null);
  }
}

export function createPixiFxStage(parent: Container, palette: Palette): PixiFxStage {
  let flashScale = 1;
  const g = new Graphics();
  g.label = "fx-stage";
  parent.addChild(g);
  let live: Live[] = [];
  let lastMs = 0;
  const colorOf = (hostile: boolean): number => (hostile ? palette.boss : palette.select);

  const drawZone = (l: Extract<Live, { kind: "telegraph" }>, elapsed: number): boolean => {
    const pose = zonePose(elapsed, l.spec.durationMs);
    if (pose === null || l.geometry.points.length < 3) return false;
    const color = colorOf(l.spec.hostile);
    const pts = l.geometry.points.map((p) => worldToScreen(p));
    g.moveTo(pts[0]?.sx ?? 0, pts[0]?.sy ?? 0);
    for (const p of pts.slice(1)) g.lineTo(p.sx, p.sy);
    g.closePath().fill({ color, alpha: pose.alpha * (FILL_MIN + FILL_SPAN * pose.pulse) });
    g.moveTo(pts[0]?.sx ?? 0, pts[0]?.sy ?? 0);
    for (const p of pts.slice(1)) g.lineTo(p.sx, p.sy);
    g.closePath().stroke({ width: ZONE_LINE_PX + ZONE_PULSE_LINE_PX * pose.pulse, color, alpha: Math.min(1, pose.alpha * 2.5) });
    return true;
  };

  const drawFlash = (l: Extract<Live, { kind: "flash" }>, elapsed: number): boolean => {
    const raw = flashPose(elapsed, config.flashMs);
    if (raw === null) return false;
    const pose = { ...raw, alpha: raw.alpha * flashScale };
    const at = worldToScreen(toM(l.spec.origin));
    const { rx, ry } = worldCircleRadiiPx(l.spec.radiusMm / MM_PER_M);
    const x = rx * pose.scale;
    const y = ry * pose.scale;
    const color = colorOf(l.spec.hostile);
    g.ellipse(at.sx, at.sy, x, y).fill({ color: palette.label, alpha: pose.alpha * FLASH_FILL });
    g.ellipse(at.sx, at.sy, x, y).stroke({ width: FLASH_LINE_PX, color, alpha: pose.alpha });
    for (let i = 0; i < SPARKS; i += 1) {
      const a = (Math.PI * 2 * i) / SPARKS;
      g.moveTo(at.sx + Math.cos(a) * x * 0.4, at.sy + Math.sin(a) * y * 0.4).lineTo(at.sx + Math.cos(a) * x * SPARK_LEN, at.sy + Math.sin(a) * y * SPARK_LEN);
    }
    g.stroke({ width: FLASH_LINE_PX, color: palette.label, alpha: pose.alpha });
    return true;
  };

  const drawProjectile = (l: Extract<Live, { kind: "projectile" }>, elapsed: number): boolean => {
    const pose = projectilePose(elapsed, l.spec.durationMs);
    if (pose === null) return false;
    const from = worldToScreen(toM(l.spec.from));
    const to = worldToScreen(toM(l.spec.to));
    const at = (t: number): { sx: number; sy: number } => ({ sx: from.sx + (to.sx - from.sx) * t, sy: from.sy + (to.sy - from.sy) * t });
    const head = at(pose.t);
    const tail = at(Math.max(0, pose.t - TAIL));
    g.moveTo(tail.sx, tail.sy).lineTo(head.sx, head.sy).stroke({ width: config.streakWidthPx, color: palette.label, alpha: pose.alpha });
    g.moveTo(tail.sx, tail.sy).lineTo(head.sx, head.sy).stroke({ width: config.streakWidthPx / 2, color: colorOf(l.spec.hostile), alpha: pose.alpha });
    return true;
  };

  return {
    telegraph(spec) {
      const geometry = geometryOf(spec);
      if (geometry !== null) live = [...live, { kind: "telegraph", bornMs: lastMs, spec, geometry }];
    },
    flash(spec) {
      if (flashScale <= 0) return;
      live = [...live, { kind: "flash", bornMs: lastMs, spec }];
    },
    setFlashScale(scale) {
      flashScale = Math.min(1, Math.max(0, scale));
    },
    projectile(spec) {
      live = [...live, { kind: "projectile", bornMs: lastMs, spec }];
    },
    effect(spec) {
      live = [...live, { kind: "effect", bornMs: lastMs, spec }];
    },
    frame(nowMs) {
      lastMs = nowMs;
      g.clear();
      live = live.filter((l) => {
        const elapsed = nowMs - l.bornMs;
        switch (l.kind) {
          case "telegraph":
            return drawZone(l, elapsed);
          case "flash":
            return drawFlash(l, elapsed);
          case "projectile":
            return drawProjectile(l, elapsed);
          case "effect":
            return drawEffect(g, l.spec, elapsed, { main: l.spec.hostile ? palette.boss : palette["fx-sword"], core: palette.outline });
        }
      });
    },
    activeCount: () => live.length,
    destroy() {
      g.destroy();
      live = [];
    },
  };
}
