import { useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import { th } from "../../../i18n/hud";
import config from "./hud-config.json";
import type { HudIconRenderer, HudPhase, NetLevel } from "./hud-types";
import { Slot } from "./HudSlot";
import type { DragPhase } from "./skill-drag";
import { SkillKey } from "./SkillKey";
import { skillKeyState } from "./skill-state";
import type { AimPreview, HudSkill, HudSkillBar, SkillCast, SkillSlot } from "./skill-types";
import "./skill.css";

export interface SkillBarProps {
  readonly bar: HudSkillBar;
  readonly phase: HudPhase;
  readonly net: NetLevel;
  readonly alive: boolean;
  readonly icon: HudIconRenderer;
  readonly onCast: (cast: SkillCast) => void;
  readonly onAim: (preview: AimPreview | null) => void;
}

const SLOT_ID: Readonly<Record<SkillSlot, string>> = { basic: "skill-basic", s1: "skill-1", s2: "skill-2", s3: "skill-3" };

interface Reason {
  readonly skillId: string;
  readonly text: string;
}

function useReason(failure: HudSkillBar["failure"]): { reason: Reason | null; show: (skillId: string, text: string) => void } {
  const [reason, setReason] = useState<Reason | null>(null);
  const timer = useRef(0);
  const show = useCallback((skillId: string, text: string): void => {
    setReason({ skillId, text });
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setReason(null), config.reasonMs);
  }, []);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  // 服务端拒绝：n 每次递增，同样的原因再来一次也重新显示。
  useEffect(() => {
    if (failure !== null) show(failure.skillId, failure.text);
  }, [failure, show]);
  return { reason, show };
}

function Note({ text }: { readonly text: string }): ReactElement {
  return (
    <Slot id="skill-basic">
      <p className="hud-skill-note" data-testid="hud-skill-note">
        {text}
      </p>
    </Slot>
  );
}

// UI-HUD-003 技能区：普攻键加三个门派技能键（药品与神通位本阶段不显示）。
// 键的状态来自 skillKeyState；冷却倒计时来自服务端到期时刻换成的剩余毫秒，这里不算冷却。
export function SkillBar({ bar, phase, net, alive, icon, onCast, onAim }: SkillBarProps): ReactElement {
  const { reason, show } = useReason(bar.failure);
  const [drag, setDrag] = useState<DragPhase | "idle">("idle");
  const cancelEl = useRef<HTMLDivElement>(null);
  const cancelRect = useCallback((): DOMRect | null => cancelEl.current?.getBoundingClientRect() ?? null, []);
  const ctx = { net, casting: bar.casting, pendingSkillId: bar.pendingSkillId, alive };

  const keys = (bar.skills as readonly HudSkill[]).map((skill) => (
    <Slot key={skill.skillId} id={SLOT_ID[skill.slot]}>
      <SkillKey skill={skill} state={skillKeyState(skill, ctx)} icon={icon} cancelRect={cancelRect} onCast={onCast} onAim={onAim} onPhase={setDrag} onBlocked={show} />
      {reason?.skillId === skill.skillId ? (
        <span className="hud-reason hud-reason--above" data-testid="hud-reason" role="status">
          {reason.text}
        </span>
      ) : null}
    </Slot>
  ));

  let body: ReactElement;
  if (phase !== "ready") body = <Note text={phase === "loading" ? th("loc.ui.hud.skill.loading") : th("loc.ui.hud.skill.net_locked")} />;
  else if (bar.skills.length === 0) body = <Note text={th("loc.ui.hud.skill.empty")} />;
  else body = <>{keys}</>;

  return (
    <div className="hud-skillbar" data-testid="hud-skillbar" role="group" aria-label={th("loc.ui.hud.skill.label")}>
      {body}
      <Slot id="skill-cancel" active={drag !== "idle"}>
        <div ref={cancelEl} className="hud-skill-cancel" data-testid="skill-cancel" data-active={drag !== "idle"} data-hover={drag === "cancel"}>
          {th("loc.ui.hud.skill.cancel_zone")}
        </div>
      </Slot>
    </div>
  );
}
