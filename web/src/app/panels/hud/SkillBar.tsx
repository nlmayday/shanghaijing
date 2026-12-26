import { useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import { th } from "../../../i18n/hud";
import config from "./hud-config.json";
import type { HudControlKind, HudIconRenderer, HudPhase, NetLevel } from "./hud-types";
import { Slot } from "./HudSlot";
import type { DragPhase } from "./skill-drag";
import { Tooltip } from "../../../ui/Tooltip";
import { ROW1_KEYS, ROW2_KEYS, skillCellId } from "./hud-layout";
import { KeyLabel } from "./KeyLabel";
import { LockedSlotTip, SkillTip } from "./SkillTip";
import { manualIconId } from "./hud-model";
import { SkillKey } from "./SkillKey";
import { useHotbarKeys } from "./hotbar-input";
import type { HudHotbar } from "./hotbar-types";
import { reasonKey, useHotbarCells } from "./use-hotbar-cells";
import { skillKeyState } from "./skill-state";
import type { AimPreview, HudSkill, HudSkillBar, SkillCast, SkillSlot } from "./skill-types";
import "./skill.css";
import "./hud-skin.css";

export interface SkillBarProps {
  readonly bar: HudSkillBar;
  readonly phase: HudPhase;
  readonly net: NetLevel;
  readonly alive: boolean;
  /** 自己在安全区内：攻击技能键禁用并显示“安全区”原因。 */
  readonly inSafeZone?: boolean;
  /** 身上最重的控制（服务端状态）；被控的键显示“被控”（P2-C12）。 */
  readonly control?: HudControlKind | null;
  readonly icon: HudIconRenderer;
  readonly onCast: (cast: SkillCast) => void;
  readonly onAim: (preview: AimPreview | null) => void;
  /** 显示普攻键、门派技能键（含锁定空槽）；不给时都显示（P2-C09 强制教学按步放出）。 */
  readonly show?: SkillBarShow;
  /** 物品快捷栏（P2-C17）：给了，没被已开放技能占用的格可以放消耗品；不给时这些格照旧显示锁定。 */
  readonly hotbar?: HudHotbar;
}

export interface SkillBarShow {
  readonly basic: boolean;
  readonly skills: boolean;
}

const SHOW_ALL: SkillBarShow = { basic: true, skills: true };

const BAR_SLOTS = ["s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8"] as const satisfies readonly SkillSlot[];
const SLOT_ID: Readonly<Record<SkillSlot, string>> = {
  basic: "skill-basic",
  ...(Object.fromEntries(BAR_SLOTS.map((s, i) => [s, `skill-${i + 1}`])) as Record<(typeof BAR_SLOTS)[number], string>),
};

/** 技能位对应的键名（1–8）。 */
const SLOT_KEY: Readonly<Record<SkillSlot, string>> = { basic: "", ...(Object.fromEntries(BAR_SLOTS.map((s, i) => [s, String(i + 1)])) as Record<(typeof BAR_SLOTS)[number], string>) };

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

interface EmptySlotProps {
  readonly slot: SkillSlot;
  readonly reason: Reason | null;
  readonly onBlocked: (key: string, text: string) => void;
}

// 没装配技能的门派位：锁定空槽（境界节点开放前的位，设计规定 P1 节点 1 只解锁两个），点按只说明原因。
function EmptySlot({ slot, reason, onBlocked }: EmptySlotProps): ReactElement {
  const key = `slot:${slot}`;
  const tell = (): void => onBlocked(key, th("loc.ui.hud.skill.slot_locked_reason"));
  return (
    <Slot id={SLOT_ID[slot]}>
      <Tooltip block content={<LockedSlotTip slot={slot} />}>
        <button
          type="button"
          className="hud-skill hud-skill--empty"
          data-testid={`skill-slot-empty-${slot}`}
          data-state="locked"
          data-slot={slot}
          aria-label={th("loc.ui.hud.skill.slot_locked")}
          aria-disabled={true}
          onPointerDown={tell}
          onClick={(e) => (e.detail === 0 ? tell() : undefined)}
        >
          <span className="hud-skill__lock" aria-hidden="true" />
          <KeyLabel slot={slot} />
        </button>
      </Tooltip>
      {reason?.skillId === key ? (
        <span className="hud-reason hud-reason--above" data-testid="hud-reason" role="status">
          {reason.text}
        </span>
      ) : null}
    </Slot>
  );
}

/** 1–8 之外的格（第一排 9、0，第二排 Q–P）：DEC-2026-167 的 20 格技能栏里暂未开放的位置，只显示键名与锁。 */
const EXTRA_KEYS: readonly string[] = [...ROW1_KEYS.slice(BAR_SLOTS.length), ...ROW2_KEYS];

function ExtraSlot({ keyName, reason, onBlocked }: { readonly keyName: string; readonly reason: Reason | null; readonly onBlocked: (key: string, text: string) => void }): ReactElement {
  const key = `extra:${keyName}`;
  const tell = (): void => onBlocked(key, th("loc.ui.hud.skill.slot_closed_reason"));
  const tip = (
    <>
      <span className="ui-tip__title">{th("loc.ui.hud.skill.slot_closed")}</span>
      <span className="ui-tip__line">{th("loc.ui.hud.skill.tip_key", { key: keyName })}</span>
      <span className="ui-tip__line">{th("loc.ui.hud.skill.slot_closed_reason")}</span>
    </>
  );
  return (
    <Slot id={skillCellId(keyName)}>
      <Tooltip block content={tip}>
        <button
          type="button"
          className="hud-skill hud-skill--empty"
          data-testid={`skill-slot-extra-${keyName.toLowerCase()}`}
          data-state="locked"
          aria-label={th("loc.ui.hud.skill.slot_closed")}
          aria-disabled={true}
          onPointerDown={tell}
          onClick={(e) => (e.detail === 0 ? tell() : undefined)}
        >
          <span className="hud-skill__lock" aria-hidden="true" />
          <span className="hud-skill__key" aria-hidden="true">
            {keyName}
          </span>
        </button>
      </Tooltip>
      {reason?.skillId === key ? (
        <span className="hud-reason hud-reason--above" data-testid="hud-reason" role="status">
          {reason.text}
        </span>
      ) : null}
    </Slot>
  );
}

// UI-HUD-003 技能区：普攻键加 1–8 号技能位，以及 DEC-2026-167 双排 20 格里其余暂未开放的格（只显示键名与锁，不绑定按键）。
// 键的状态来自 skillKeyState；冷却倒计时来自服务端到期时刻换成的剩余毫秒，这里不算冷却。
export function SkillBar({ bar, phase, net, alive, inSafeZone = false, control = null, icon, onCast, onAim, show: visible = SHOW_ALL, hotbar }: SkillBarProps): ReactElement {
  const { reason, show } = useReason(bar.failure);
  const [drag, setDrag] = useState<DragPhase | "idle">("idle");
  const cancelEl = useRef<HTMLDivElement>(null);
  const cancelRect = useCallback((): DOMRect | null => cancelEl.current?.getBoundingClientRect() ?? null, []);
  const ctx = { net, casting: bar.casting, pendingSkillId: bar.pendingSkillId, alive, inSafeZone, control };

  const items = useHotbarCells({ hotbar, skills: bar.skills, reason, show });
  useHotbarKeys(items.pressKeys, items.press);
  // 服务端拒绝一次使用：原因显示在那一格上（n 每次递增，同样的原因再来一次也重新显示）。
  const failure = hotbar?.failure ?? null;
  useEffect(() => {
    if (failure !== null) show(reasonKey(failure.key), "text" in failure ? failure.text : th("loc.ui.hud.hotbar.offline"));
  }, [failure, show]);
  const shown = (bar.skills as readonly HudSkill[]).filter((skill) => (skill.slot === "basic" ? visible.basic : visible.skills) && !items.free(SLOT_KEY[skill.slot]));
  const keys = shown.map((skill) => (
    <Slot key={skill.skillId} id={SLOT_ID[skill.slot]}>
      <Tooltip block suppressed={reason?.skillId === skill.skillId} content={<SkillTip skill={skill} icon={icon(manualIconId(skill.skillId), skill.name)} />}>
        <SkillKey skill={skill} state={skillKeyState(skill, ctx)} icon={icon} cancelRect={cancelRect} onCast={onCast} onAim={onAim} onPhase={setDrag} onBlocked={show} />
      </Tooltip>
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
  else {
    const filled = new Set(bar.skills.filter((sk) => !items.free(SLOT_KEY[sk.slot])).map((sk) => sk.slot));
    const empties = BAR_SLOTS.filter((slot) => visible.skills && !filled.has(slot)).map((slot) => items.cellFor(SLOT_KEY[slot]) ?? <EmptySlot key={slot} slot={slot} reason={reason} onBlocked={show} />);
    const extras = visible.skills ? EXTRA_KEYS.map((k) => items.cellFor(k) ?? <ExtraSlot key={k} keyName={k} reason={reason} onBlocked={show} />) : null;
    body = (
      <>
        {keys}
        {empties}
        {extras}
      </>
    );
  }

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
