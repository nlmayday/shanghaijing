import type { ReactElement } from "react";

interface HudBarProps {
  readonly kind: "hp" | "mp";
  readonly label: string;
  readonly value: number;
  readonly max: number;
  /** 宿主护盾总量（服务端值）；画成生命条上的一段（P2-C12 护盾条）。 */
  readonly shield?: number;
  /** 护盾文案（已过文案表）；没有护盾时不传。 */
  readonly shieldText?: string;
}

const clamp01 = (n: number): number => Math.min(1, Math.max(0, n));
const pct = (n: number): string => `${Math.round(n * 10000) / 100}%`;

/** 护盾段在条上的位置（比例）：生命加护盾没满时接在生命后面，超过上限时从右端往回画；没有护盾时为 null。 */
export function shieldSpan(value: number, max: number, shield: number): { readonly left: number; readonly width: number } | null {
  if (max <= 0 || shield <= 0) return null;
  const width = clamp01(shield / max);
  const hp = clamp01(value / max);
  const left = hp + width <= 1 ? hp : 1 - width;
  return { left: Math.round(left * 1e6) / 1e6, width: Math.round(width * 1e6) / 1e6 };
}

// HUD 用的紧凑数值条：数值叠在条上，数据来自服务端下发的原值。
export function HudBar({ kind, label, value, max, shield = 0, shieldText }: HudBarProps): ReactElement {
  const ratio = max > 0 ? clamp01(value / max) : 0;
  const span = shieldSpan(value, max, shield);
  return (
    <div className="hud-bar" data-kind={kind} role="progressbar" aria-label={label} aria-valuemin={0} aria-valuemax={max} aria-valuenow={value}>
      <span className="hud-bar__fill" style={{ width: `${ratio * 100}%` }} />
      {span === null ? null : <span className="hud-bar__shield-fill" style={{ left: pct(span.left), width: pct(span.width) }} />}
      <span className="hud-bar__text">{`${value} / ${max}`}</span>
      {shieldText ? <span className="hud-bar__shield">{shieldText}</span> : null}
    </div>
  );
}
