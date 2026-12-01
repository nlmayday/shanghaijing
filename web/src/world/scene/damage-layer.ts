// 伤害数字的 PixiJS 绘制（P1-C11）：文本对象池，数字出现在受击者头顶，向上飘并渐隐。
// 起点在 spawn 时按受击者当时的世界位置定下；之后只做屏幕空间的飘动。
import { Text, type Container } from "pixi.js";
import { worldToScreen } from "../projection";
import config from "../render-config.json";
import { driftOf, floaterPose, type FloaterKind, type FloaterSpec } from "./damage-floaters";
import { createStackTracker, floaterOffset, floaterOriginY } from "./overhead-layout";
import type { DamagePalette } from "./palette";

const cfg = config.damageNumbers;

interface Live {
  readonly node: Text;
  readonly kind: FloaterKind;
  readonly bornMs: number;
  readonly originX: number;
  readonly originY: number;
  readonly drift: number;
}

export interface DamageLayer {
  /** 在受击者世界位置（米）的头顶（名字与血条之上）生成一批数字；同一目标短时间内的数字按序号错开。 */
  /** bodyPx：受击者实际身高（世界像素，名字条在它之上）；不知道时为 null，按 1.75 米。 */
  spawn(targetId: bigint, specs: readonly FloaterSpec[], at: { readonly x: number; readonly y: number }, nowMs: number, bodyPx?: number | null): void;
  /** 界面系数（世界缩放的倒数）：数字的字号、偏移与飘动都乘它，屏幕上大小固定（P1 v0.1）。 */
  setUiScale(k: number): void;
  frame(nowMs: number): void;
  activeCount(): number;
  destroy(): void;
}

export function createDamageLayer(parent: Container, colors: DamagePalette, rand: () => number = Math.random, strokeColor: number | null = null): DamageLayer {
  const live: Live[] = [];
  let uiScale = 1;
  const pool: Text[] = [];
  const stacks = createStackTracker(cfg.stackWindowMs);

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

  return {
    spawn(targetId, specs, at, nowMs, bodyPx) {
      const foot = worldToScreen({ x: at.x, y: at.y });
      const originY = floaterOriginY(foot.sy, uiScale, bodyPx ?? undefined);
      for (const spec of specs) {
        const off = floaterOffset(stacks.next(targetId, nowMs));
        while (live.length >= cfg.maxActive) {
          const oldest = live.shift();
          if (oldest) release(oldest);
        }
        const node = take();
        node.text = spec.text;
        node.style.fontSize = spec.kind === "crit" ? cfg.critFontPx : cfg.fontPx;
        node.style.fill = colors[spec.kind];
        live.push({ node, kind: spec.kind, bornMs: nowMs, originX: foot.sx + off.dx * uiScale, originY: originY + off.dy * uiScale, drift: driftOf(rand, cfg.driftPx) });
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
