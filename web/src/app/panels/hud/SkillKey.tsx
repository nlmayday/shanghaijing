import { useRef, type PointerEvent as ReactPointerEvent, type ReactElement } from "react";
import { cssNumbers } from "../../../ui/css-vars";
import config from "./hud-config.json";
import { manualIconId } from "./hud-model";
import { th } from "../../../i18n/hud";
import { isCastable } from "./skill-state";
import { KeyLabel } from "./KeyLabel";
import type { HudIconRenderer } from "./hud-types";
import { createDragTracker, type DragPhase, type DragTracker } from "./skill-drag";
import type { AimPreview, HudSkill, SkillCast, SkillKeyState } from "./skill-types";

export interface SkillKeyProps {
  readonly skill: HudSkill;
  readonly state: SkillKeyState;
  readonly icon: HudIconRenderer;
  /** 取消区当前的屏幕矩形；没有为 null。 */
  readonly cancelRect: () => DOMRect | null;
  readonly onCast: (cast: SkillCast) => void;
  readonly onAim: (preview: AimPreview | null) => void;
  /** 指向阶段变化：给取消区高亮；松手或取消后回到 idle。 */
  readonly onPhase: (phase: DragPhase | "idle") => void;
  /** 被禁用的键被按下（或键盘激活）：显示原因。 */
  readonly onBlocked: (skillId: string, reason: string) => void;
}

const MS_PER_S = 1000;

/** 1 个设计单位对应的屏幕像素（HUD 随视口等比放大，--u 就是放大系数）。 */
function unitPx(): number {
  const raw = Number.parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--u"));
  return Number.isFinite(raw) && raw > 0 ? raw : 1;
}

const inRect = (r: DOMRect | null, x: number, y: number): boolean => r !== null && x >= r.left && x <= r.right && y >= r.top && y <= r.bottom;

interface Press {
  readonly ox: number;
  readonly oy: number;
  readonly unit: number;
  readonly tracker: DragTracker;
  aimed: boolean;
}

// 一个技能键。可用时：点一下提交默认指向；方向与落点类技能可按住拖出指向，松手提交，拖入取消区松手取消。
// 不可用时：点按只显示原因（04_ux/01 §5），不发请求；用 aria-disabled 而不是 disabled，触屏也能看到原因。
export function SkillKey({ skill, state, icon, cancelRect, onCast, onAim, onPhase, onBlocked }: SkillKeyProps): ReactElement {
  const press = useRef<Press | null>(null);
  const aimable = skill.aimKind === "direction" || skill.aimKind === "ground";
  const ready = isCastable(state);
  const left = Math.ceil(skill.cooldownLeftMs / MS_PER_S);
  // 冷却读数与遮罩只看服务端下发的剩余冷却，不看键的状态：动作锁定、等回执等更优先的状态叠在冷却上时照常显示（总指挥 2026-12-18）。
  // 例外是二段窗口开着（P2-C12）：这一段的冷却从窗口结束才算，窗口里不显示冷却。窗口倒计时也只看服务端下发的窗口，
  // 受控等更优先的状态叠在上面时照常显示（服务端窗口继续计时，F04）。
  const recasting = skill.unlocked && (skill.recastLeftMs ?? 0) > 0;
  const cooling = skill.unlocked && skill.cooldownLeftMs > 0 && !recasting;
  const ratio = skill.cooldownTotalMs > 0 ? Math.min(1, skill.cooldownLeftMs / skill.cooldownTotalMs) : 0;

  const vectorOf = (p: Press, x: number, y: number): Omit<AimPreview, "skillId" | "cancel"> => {
    const dxPx = x - p.ox;
    const dyPx = y - p.oy;
    const lengthPx = Math.hypot(dxPx, dyPx);
    return { dxPx, dyPx, lengthPx, fraction: Math.min(1, lengthPx / (config.aimMaxPx * p.unit)) };
  };

  const down = (e: ReactPointerEvent<HTMLButtonElement>): void => {
    if (!ready) {
      if (state.reason !== undefined) onBlocked(skill.skillId, state.reason);
      return;
    }
    const unit = unitPx();
    const tracker = createDragTracker({ thresholdPx: config.aimThresholdPx * unit });
    tracker.down(e.clientX, e.clientY);
    press.current = { ox: e.clientX, oy: e.clientY, unit, tracker, aimed: false };
    if (aimable) e.currentTarget.setPointerCapture?.(e.pointerId);
  };

  const move = (e: ReactPointerEvent<HTMLButtonElement>): void => {
    const p = press.current;
    if (p === null || !aimable) return;
    const phase = p.tracker.move(e.clientX, e.clientY, inRect(cancelRect(), e.clientX, e.clientY));
    if (phase === "press") return;
    p.aimed = true;
    onPhase(phase);
    onAim({ skillId: skill.skillId, ...vectorOf(p, e.clientX, e.clientY), cancel: phase === "cancel" });
  };

  const up = (e: ReactPointerEvent<HTMLButtonElement>): void => {
    const p = press.current;
    press.current = null;
    if (p === null) return;
    // 单体与以自己为中心的技能没有指向，拖动也按点按处理。
    const result = aimable ? p.tracker.up() : ({ kind: "tap" } as const);
    if (p.aimed) {
      onAim(null);
      onPhase("idle");
    }
    if (result.kind === "tap") onCast({ skillId: skill.skillId, aim: { kind: "quick" } });
    else if (result.kind === "aim") onCast({ skillId: skill.skillId, aim: { kind: "drag", ...vectorOf(p, e.clientX, e.clientY) } });
  };

  const cancel = (): void => {
    const p = press.current;
    press.current = null;
    if (p?.aimed === true) {
      onAim(null);
      onPhase("idle");
    }
  };

  // 键盘（回车、空格）激活的 click 的 detail 为 0；触摸与鼠标的 click 已由指针事件处理，这里忽略。
  const click = (e: { readonly detail: number }): void => {
    if (e.detail !== 0) return;
    if (ready) onCast({ skillId: skill.skillId, aim: { kind: "quick" } });
    else if (state.reason !== undefined) onBlocked(skill.skillId, state.reason);
  };

  return (
    <button
      type="button"
      className="hud-skill"
      data-testid={`skill-key-${skill.skillId}`}
      data-state={state.kind}
      data-slot={skill.slot}
      data-cooling={cooling ? true : undefined}
      aria-label={skill.name}
      aria-disabled={!ready}
      aria-busy={state.kind === "pending" ? true : undefined}
      style={cssNumbers({ "--cd": ratio })}
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={up}
      onPointerCancel={cancel}
      onClick={click}
    >
      {icon(manualIconId(skill.skillId), skill.name)}
      {cooling ? (
        <span className="hud-skill__cd" data-testid={`skill-cd-${skill.skillId}`}>
          {left}
        </span>
      ) : null}
      {state.kind === "pending" ? <span className="hud-skill__wait" aria-hidden="true" /> : null}
      {state.kind === "locked" ? <span className="hud-skill__lock" aria-hidden="true" /> : null}
      {/* 受控字样与二段倒计时、冷却读数同占整个键面：有读数时只显示读数，受控由键的禁用态与点按原因表达。 */}
      {state.kind === "controlled" && !recasting && !cooling ? <span className="hud-skill__ctl">{state.reason}</span> : null}
      {recasting ? (
        <span className="hud-skill__recast" data-testid={`skill-recast-${skill.skillId}`} title={state.kind === "recast" ? state.reason : undefined}>
          <small>{th("loc.ui.hud.skill.recast_short")}</small>
          {Math.ceil((skill.recastLeftMs ?? 0) / MS_PER_S)}
        </span>
      ) : null}
      <KeyLabel slot={skill.slot} />
    </button>
  );
}
