import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";

export interface ResourceArcProps {
  readonly kind: "hp" | "mp";
  /** 服务端下发的当前值与上限；加载中为 null。 */
  readonly value: number | null;
  readonly max: number | null;
  /** 在技能栏哪一侧：左侧弧向左凸，右侧弧向右凸。 */
  readonly side: "left" | "right";
  /** 倒下等禁用状态：整条变灰。 */
  readonly dim?: boolean;
}

/** 数值字号分档：按当前值与上限里较长的位数；五位缩小一档，六位及以上再缩一档，保证不伸出弧槽。 */
export type ArcValueSize = "normal" | "small" | "tiny";

const SMALL_DIGITS = 5;
const TINY_DIGITS = 6;

export function arcValueSize(value: number, max: number): ArcValueSize {
  const digits = Math.max(String(value).length, String(max).length);
  if (digits >= TINY_DIGITS) return "tiny";
  return digits >= SMALL_DIGITS ? "small" : "normal";
}

/** 弧线的路径（viewBox 42×90），贴着底座最外侧，从下往上画，填充按 pathLength=100 的 stroke-dasharray 截取。 */
const PATHS = {
  left: "M 26 86 A 48 48 0 0 1 26 4",
  right: "M 16 86 A 48 48 0 0 0 16 4",
} as const;

// 月弧资源槽（DEC-2026-167 方案 C）：技能栏两侧的弧形槽，左生命右灵力，内侧写“生命 当前/上限”。
// SVG 就是最终实现（不等底图）：轨道与填充两条同一路径，填充用 pathLength=100 的 stroke-dasharray 截取；比例取服务端的当前/上限，这里不算数值。
export function ResourceArc({ kind, value, max, side, dim = false }: ResourceArcProps): ReactElement {
  const known = value !== null && max !== null;
  const ratio = known && max > 0 ? Math.min(1, Math.max(0, value / max)) : 0;
  const label = th(`loc.ui.hud.arc.${kind}`);
  return (
    <div
      className="hud-arc"
      data-testid={`hud-arc-${kind}`}
      data-kind={kind}
      data-side={side}
      data-dim={dim}
      data-ratio={String(ratio)}
      data-size={known ? arcValueSize(value, max) : "normal"}
      role="progressbar"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={max ?? 0}
      aria-valuenow={value ?? 0}
    >
      <svg className="hud-arc__svg" viewBox="0 0 42 90" preserveAspectRatio="none" aria-hidden="true" focusable="false">
        <path className="hud-arc__track" d={PATHS[side]} pathLength={100} />
        {/* 比例为 0 时不画填充：圆头线帽会把长度 0 的段画成小圆点。 */}
        {ratio > 0 ? <path className="hud-arc__fill" d={PATHS[side]} pathLength={100} strokeDasharray={`${ratio * 100} 100`} /> : null}
      </svg>
      <span className="hud-arc__text">
        <span className="hud-arc__label">{label}</span>
        {/* 数值两行竖排：当前值在上、上限在下。 */}
        <span className="hud-arc__value" data-testid={`hud-arc-${kind}-value`}>
          {known ? value : th("loc.ui.hud.exp.none")}
        </span>
        {known ? (
          <span className="hud-arc__max" data-testid={`hud-arc-${kind}-max`}>
            {max}
          </span>
        ) : null}
      </span>
    </div>
  );
}
