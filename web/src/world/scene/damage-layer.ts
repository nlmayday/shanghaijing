// 伤害数字的 PixiJS 绘制（P1-C11）：文本对象池，数字从受击者胸口起跳，向上并往一侧斜飘、渐隐（总指挥 2026-12-26 二改，不跟名字条挂钩）。
// 起点在 spawn 时按受击者当时的世界位置定下；之后只做屏幕空间的飘动。
import { Text, type Container } from "pixi.js";
import { worldToScreen } from "../projection";
import config from "../render-config.json";
import { chestY, floaterPose, fontPxOf, freeRow, type FloaterBox, type FloaterKind, type FloaterSpec } from "./damage-floaters";
import { BODY_HEIGHT_PX } from "./overhead-layout";
import type { DamagePalette } from "./palette";

const cfg = config.damageNumbers;

/** 估算数字宽度用的字宽比例（数字与符号约为字号的 0.6）。 */
const GLYPH_WIDTH = 0.6;

interface Live {
  readonly node: Text;
  readonly targetId: bigint;
  /** 文本框宽高（世界像素，已乘界面系数，不含弹出缩放）。 */
  readonly w: number;
  readonly h: number;
  readonly kind: FloaterKind;
  readonly bornMs: number;
  readonly originX: number;
  readonly originY: number;
  readonly drift: number;
}

export interface DamageLayer {
  /** 在受击者世界位置（米）的胸口生成一批数字，往 side 一侧斜飘；同一目标短时间内的数字按序号错开。 */
  /** bodyPx：受击者实际身高（世界像素）；不知道时为 null，按 1.75 米。 */
  spawn(targetId: bigint, specs: readonly FloaterSpec[], at: { readonly x: number; readonly y: number }, nowMs: number, bodyPx: number | null, side: 1 | -1): void;
  /** 界面系数（世界缩放的倒数）：数字的字号、偏移与飘动都乘它，屏幕上大小固定（P1 v0.1）。 */
  setUiScale(k: number): void;
  frame(nowMs: number): void;
  activeCount(): number;
  destroy(): void;
}

export function createDamageLayer(parent: Container, colors: DamagePalette, strokeColor: number | null = null): DamageLayer {
  const live: Live[] = [];
  let uiScale = 1;
  const pool: Text[] = [];

  const take = (): Text => {
    const reused = pool.pop();
    if (reused) {
      reused.visible = true;
      return reused;
    }
    const stroke = strokeColor === null ? {} : { stroke: { color: strokeColor, width: cfg.strokePx, join: "round" as const } };
    const node = new Text({ text: "", style: { fontSize: cfg.fontPx, fontWeight: "bold", ...stroke } });
    node.anchor.set(0.5, 1);
    parent.addChild(node);
    return node;
  };
  const release = (l: Live): void => {
    l.node.visible = false;
    pool.push(l.node);
  };

  /** 这只目标仍在飘的数字此刻的框（起跳避让用）。 */
  const boxesOf = (targetId: bigint, nowMs: number): FloaterBox[] => {
    const out: FloaterBox[] = [];
    for (const l of live) {
      if (l.targetId !== targetId) continue;
      const pose = floaterPose(l.kind, nowMs - l.bornMs, l.drift, uiScale);
      if (pose !== null) out.push({ x: l.originX + pose.dx, y: l.originY + pose.dy, w: l.w, h: l.h });
    }
    return out;
  };

  return {
    spawn(targetId, specs, at, nowMs, bodyPx, side) {
      const foot = worldToScreen({ x: at.x, y: at.y });
      const base = { x: foot.sx, y: chestY(foot.sy, bodyPx ?? BODY_HEIGHT_PX) };
      for (const spec of specs) {
        const font = fontPxOf(spec.kind) * uiScale;
        const w = spec.text.length * font * GLYPH_WIDTH;
        const row = freeRow(base, w, font, boxesOf(targetId, nowMs), uiScale);
        const start = { x: base.x, y: base.y + row * cfg.rowStepPx * uiScale };
        while (live.length >= cfg.maxActive) {
          const oldest = live.shift();
          if (oldest) release(oldest);
        }
        const node = take();
        node.text = spec.text;
        node.style.fontSize = fontPxOf(spec.kind);
        node.style.fill = colors[spec.kind];
        live.push({ node, targetId, w, h: font, kind: spec.kind, bornMs: nowMs, originX: start.x, originY: start.y, drift: side * cfg.slantPx });
      }
    },
    setUiScale(k) {
      uiScale = k;
    },
    frame(nowMs) {
      for (let i = live.length - 1; i >= 0; i -= 1) {
        const l = live[i];
        if (!l) continue;
        const pose = floaterPose(l.kind, nowMs - l.bornMs, l.drift, uiScale);
        if (pose === null) {
          release(l);
          live.splice(i, 1);
          continue;
        }
        l.node.position.set(l.originX + pose.dx, l.originY + pose.dy);
        l.node.alpha = pose.alpha;
        l.node.scale.set(pose.scale);
      }
    },
    activeCount: () => live.length,
    destroy() {
      for (const l of live) l.node.destroy();
      for (const n of pool) n.destroy();
      live.length = 0;
      pool.length = 0;
    },
  };
}
