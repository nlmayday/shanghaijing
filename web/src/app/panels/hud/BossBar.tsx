// P2-C15 首领条（UI-HUD-005 首领部分；02_requirements/10§5：阶段演出不超过 1 秒、不全屏白闪）。
// 妖王战时上方居中的宽血条：名字、生命、第几阶段、正在施放的技能、本人贡献对门槛与是否达标。
// 全部取服务端：阶段来自 BossPhaseChanged，贡献来自 ContributionHint，客户端不自己算贡献或判定资格。
import { useEffect, useRef, useState, type ReactElement } from "react";
import { hasCopy, lookupCopy } from "../../../i18n";
import { th } from "../../../i18n/hud";
import { HudBar } from "./HudBar";
import type { HudBoss } from "./hud-types";

/** 阶段切换提示的时长（毫秒，表现参数，10§5 要求不超过 1 秒）。 */
export const PHASE_CUE_MS = 800;

/** 万分比 → 一位小数百分比，向下取：差一点没到门槛时不会显示成门槛值。 */
const percent = (bps: number): string => (Math.floor(bps / 10) / 10).toFixed(1);
/** 差额用向上取：不会让人以为只差更少。 */
const percentUp = (bps: number): string => (Math.ceil(bps / 10) / 10).toFixed(1);

/** 没达标的原因：只在份额确实不到门槛时写还差多少；份额够了服务端仍判未达标时不猜。 */
function Reason({ c }: { readonly c: NonNullable<HudBoss["contribution"]> }): ReactElement | null {
  if (c.eligible || c.bps >= c.thresholdBps) return null;
  return (
    <span className="hud-boss__reason" data-testid="hud-boss-reason">
      {th("loc.ui.hud.boss.reason_short", { gap: percentUp(c.thresholdBps - c.bps) })}
    </span>
  );
}

function usePhaseCue(phaseIndex: number | null): boolean {
  const [shift, setShift] = useState(false);
  const last = useRef(phaseIndex);
  useEffect(() => {
    if (phaseIndex === null || last.current === null || phaseIndex === last.current) {
      last.current = phaseIndex;
      return undefined;
    }
    last.current = phaseIndex;
    setShift(true);
    const id = window.setTimeout(() => setShift(false), PHASE_CUE_MS);
    return () => window.clearTimeout(id);
  }, [phaseIndex]);
  return shift;
}

/** 万分比的满值。 */
const FULL_BPS = 10_000;

/** 阶段刻度（S07g 的血线，如 70%、35%）：叠在血条上；血量已经低于这条线的标为已过。 */
function PhaseMarks({ thresholdsBps, hp, hpMax }: { readonly thresholdsBps: readonly number[]; readonly hp: number; readonly hpMax: number }): ReactElement | null {
  if (thresholdsBps.length === 0) return null;
  const hpBps = hpMax > 0 ? (hp * FULL_BPS) / hpMax : 0;
  return (
    <span className="hud-boss__marks" aria-hidden="true">
      {thresholdsBps.map((t) => (
        <span key={t} className="hud-boss__mark" data-testid="hud-boss-mark" data-passed={hpBps < t ? "true" : "false"} style={{ left: `${t / 100}%` }} />
      ))}
    </span>
  );
}

function Contribution({ c }: { readonly c: NonNullable<HudBoss["contribution"]> }): ReactElement {
  return (
    <span className="hud-boss__contribution" data-testid="hud-boss-contribution" data-eligible={c.eligible ? "true" : "false"}>
      <span>{th("loc.ui.hud.boss.contribution", { share: percent(c.bps), threshold: percent(c.thresholdBps) })}</span>
      <span className="hud-boss__eligible">{th(c.eligible ? "loc.ui.hud.boss.eligible" : "loc.ui.hud.boss.not_eligible")}</span>
      <Reason c={c} />
    </span>
  );
}

export interface BossBarProps {
  readonly name: string;
  readonly hp: number;
  readonly hpMax: number;
  readonly boss: HudBoss;
}

export function BossBar({ name, hp, hpMax, boss }: BossBarProps): ReactElement {
  const shift = usePhaseCue(boss.phaseIndex);
  const castKey = boss.castingSkillId === null ? "" : `loc.skill.${boss.castingSkillId}.name`;
  return (
    <div className="hud-boss" data-testid="hud-boss" data-shift={shift ? "true" : "false"} aria-label={th("loc.ui.hud.boss.label")}>
      <div className="hud-boss__head">
        <span className="hud-boss__name">{name}</span>
        {boss.phaseIndex !== null && boss.phaseCount !== null ? (
          <span className="hud-boss__phase" data-testid="hud-boss-phase">
            {th("loc.ui.hud.boss.phase", { index: boss.phaseIndex, count: boss.phaseCount })}
          </span>
        ) : null}
        {castKey !== "" && hasCopy(castKey) ? (
          <span className="hud-boss__cast" data-testid="hud-boss-cast">
            {th("loc.ui.hud.boss.casting", { skill: lookupCopy(castKey) })}
          </span>
        ) : null}
        {boss.contribution !== null ? <Contribution c={boss.contribution} /> : null}
      </div>
      {/* 生命数字放在条中间做主显示（总指挥 2026-12-26：目标框也有血量，这里为主）。 */}
      <div className="hud-boss__bar">
        <HudBar kind="hp" label={th("loc.ui.hud.target.hp")} value={hp} max={hpMax} />
        <PhaseMarks thresholdsBps={boss.thresholdsBps} hp={hp} hpMax={hpMax} />
      </div>
    </div>
  );
}
