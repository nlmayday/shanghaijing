// 伤害数字的 PixiJS 绘制（P1-C11）：文本对象池，数字出现在受击者头顶，向上飘并渐隐。
// 起点在 spawn 时按受击者当时的世界位置定下；之后只做屏幕空间的飘动。
import { Text, type Container } from "pixi.js";
import { worldToScreen } from "../projection";
import config from "../render-config.json";
import { driftOf, floaterPose, type FloaterKind, type FloaterSpec } from "./damage-floaters";
import type { DamagePalette } from "./palette";

const cfg = config.damageNumbers;
/** 同一次结算的多个数字（护盾、生命）上下错开的像素。 */
const STACK_STEP_PX = 14;

interface Live {
  readonly node: Text;
  readonly kind: FloaterKind;
  readonly bornMs: number;
  readonly originX: number;
  readonly originY: number;
  readonly drift: number;
}

export interface DamageLayer {
  /** 在世界位置（米）生成一批数字；stackIndex 起错开显示。 */
  spawn(specs: readonly FloaterSpec[], at: { readonly x: number; readonly y: number }, nowMs: number): void;
  frame(nowMs: number): void;
  activeCount(): number;
  destroy(): void;
}

export function createDamageLayer(parent: Container, colors: DamagePalette, rand: () => number = Math.random): DamageLayer {
  const live: Live[] = [];
  const pool: Text[] = [];

  const take = (): Text => {
    const reused = pool.pop();
    if (reused) {
      reused.visible = true;
      return reused;
    }
    const node = new Text({ text: "", style: { fontSize: cfg.fontPx, fontWeight: "bold" } });
    node.anchor.set(0.5, 1);
    parent.addChild(node);
    return node;
  };
  const release = (l: Live): void => {
    l.node.visible = false;
    pool.push(l.node);
  };

  return {
    spawn(specs, at, nowMs) {
      const head = worldToScreen({ x: at.x, y: at.y, z: cfg.headOffsetM });
      specs.forEach((spec, i) => {
        while (live.length >= cfg.maxActive) {
          const oldest = live.shift();
          if (oldest) release(oldest);
        }
        const node = take();
        node.text = spec.text;
        node.style.fontSize = spec.kind === "crit" ? cfg.critFontPx : cfg.fontPx;
        node.style.fill = colors[spec.kind];
        live.push({ node, kind: spec.kind, bornMs: nowMs, originX: head.sx, originY: head.sy - i * STACK_STEP_PX, drift: driftOf(rand, cfg.driftPx) });
      });
    },
    frame(nowMs) {
      for (let i = live.length - 1; i >= 0; i -= 1) {
        const l = live[i];
        if (!l) continue;
        const pose = floaterPose(l.kind, nowMs - l.bornMs, l.drift);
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
