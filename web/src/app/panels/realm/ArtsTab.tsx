// 功法页（P2 界面骨架，UI-ART-001，04_ux/02 §4.3；02_requirements/06 §11，02_requirements/04 §2.2）：
// 左为两条功法与节点说明、切换按钮（费用、是否免费、冷却剩余都读视图；战斗中、安全区外禁用并说明）；
// 右为技能装配（草稿只在界面里，保存时报告意图；规则是否成立由服务端或校验给出）。
// 冷却只按视图里的绝对到期时间显示，换功法或换装配不会刷新显示。
import { useRef, useState, type ReactElement } from "react";
import { hasCopy, lookupCopy } from "../../../i18n";
import { realmNodeLabel } from "../../../i18n/realm";
import { tr } from "../../../i18n/realm-panel";
import { Button, ConfirmDialog, Icon, type ButtonProps } from "../../../ui";
import { useMoreBelow } from "../../../ui/more-below";
import { placeSkill, REALM_SCREEN, remainingSeconds, removeSkill, switchBlock, type ArtsView, type LoadoutSlot, type ManualView, type SkillView, type SwitchBlock } from "./realm-model";

export type ConfirmDecision = "confirm" | "cancel";

export interface ArtsCallbacks {
  /** 确认切换到该功法（命令与等待在 P2 合同接入）。 */
  readonly onConfirmSwitch: (manualId: string) => void;
  /** 确认框的决定，调用方据此发 `ui.confirm.decided`。 */
  readonly onDecision: (decision: ConfirmDecision) => void;
  /** 装配草稿变化（调用方可据此向服务端或校验取 ruleViolation）。 */
  readonly onDraftLoadout: (ids: readonly (string | null)[]) => void;
  readonly onSubmitLoadout: (ids: readonly (string | null)[]) => void;
}

export interface ArtsTabProps extends ArtsCallbacks {
  readonly arts: ArtsView;
  /** 切换命令进行中与被拒原因（P2-A09）。 */
  readonly switchState: { readonly pending: boolean; readonly error: string | null };
  readonly nowMs: number;
  readonly inCombat: boolean;
  readonly outsideSafeZone: boolean;
  readonly inline: boolean;
}

const copyOf = (key: string): string => (hasCopy(key) ? lookupCopy(key) : "");
const SECONDS_PER_MINUTE = 60;

function blockText(block: SwitchBlock, seconds: number, unlockNode: number): string {
  if (block === "manual_locked") return tr("loc.ui.art.block.manual_locked", { node: realmNodeLabel(unlockNode) });
  if (block === "cooldown") return tr("loc.ui.art.block.cooldown", { minutes: Math.floor(seconds / SECONDS_PER_MINUTE), seconds: seconds % SECONDS_PER_MINUTE });
  return tr(`loc.ui.art.block.${block}`);
}

export function ArtsTab(props: ArtsTabProps): ReactElement {
  const { arts } = props;
  const [confirming, setConfirming] = useState<ManualView | null>(null);
  // 通用按钮按下后要等状态变化才解锁；打开确认框不是命令，关框后按次数重建功法列，切换按钮才能再按。
  const [closed, setClosed] = useState(0);
  const decide = (decision: ConfirmDecision): void => {
    props.onDecision(decision);
    if (decision === "confirm" && confirming !== null) props.onConfirmSwitch(confirming.id);
    setConfirming(null);
    setClosed((n) => n + 1);
  };
  return (
    <div className="arts" data-screen={REALM_SCREEN.arts} data-arts-state={arts.manuals.length === 0 ? "empty" : "ready"}>
      <ManualColumn key={closed} {...props} onPick={setConfirming} />
      <LoadoutColumn arts={arts} nowMs={props.nowMs} inCombat={props.inCombat} onDraftLoadout={props.onDraftLoadout} onSubmitLoadout={props.onSubmitLoadout} />
      {confirming === null ? null : <SwitchConfirm manual={confirming} arts={arts} inline={props.inline} onDecide={decide} />}
    </div>
  );
}

function ManualColumn(props: ArtsTabProps & { readonly onPick: (m: ManualView) => void }): ReactElement {
  const { arts } = props;
  // 左列内容超出时同样底部渐隐（总指挥 2026-12-26；原来只有装配列挂了）。
  const col = useRef<HTMLElement>(null);
  const more = useMoreBelow(col);
  if (arts.manuals.length === 0) {
    return (
      <section ref={col} className="arts__col" aria-label={tr("loc.ui.art.manuals")} data-overflow={more ? true : undefined}>
        <p className="realm__note" data-testid="art-first-empty">
          {tr("loc.ui.art.first_empty", { node: realmNodeLabel(arts.manualUnlockNode) })}
        </p>
      </section>
    );
  }
  const block = switchBlock({ inCombat: props.inCombat, outsideSafeZone: props.outsideSafeZone, readyAtMs: arts.switchReadyAtMs, nowMs: props.nowMs, realmNode: arts.realmNode ?? null, unlockNode: arts.manualUnlockNode });
  const blocked = block === null ? null : blockText(block, remainingSeconds(arts.switchReadyAtMs, props.nowMs), arts.manualUnlockNode);
  const reason = blocked ?? (props.switchState.pending ? tr("loc.ui.art.switch_pending") : null);
  return (
    <section ref={col} className="arts__col" aria-label={tr("loc.ui.art.manuals")} data-overflow={more ? true : undefined}>
      <div className="arts__head">
        <h3 className="realm__card-title">{tr("loc.ui.art.manuals")}</h3>
        <p className="arts__cost" data-testid="art-switch-cost">
          {arts.switchCost.free ? tr("loc.ui.art.switch_free") : tr("loc.ui.art.switch_cost", { amount: arts.switchCost.amount ?? 0 })}
        </p>
      </div>
      {blocked === null ? null : (
        <p className="arts__block" data-testid="art-switch-block">
          {blocked}
        </p>
      )}
      {props.switchState.error === null ? null : (
        <p className="arts__block" data-testid="art-switch-error" role="alert">
          {props.switchState.error}
        </p>
      )}
      {arts.manuals.map((m) => (
        <ManualCard key={m.id} manual={m} reason={reason} onPick={() => props.onPick(m)} />
      ))}
    </section>
  );
}

function ManualCard({ manual, reason, onPick }: { readonly manual: ManualView; readonly reason: string | null; readonly onPick: () => void }): ReactElement {
  const name = copyOf(manual.nameKey);
  const button: ButtonProps =
    reason === null
      ? { label: tr("loc.ui.art.switch"), state: "idle", variant: "secondary", size: "small", onPress: () => onPick() }
      : { label: tr("loc.ui.art.switch"), state: "disabled", disabledReason: reason, hideNote: true, variant: "secondary", size: "small", onPress: () => undefined };
  return (
    <article className="arts__manual" data-testid="art-manual" data-active={manual.active ? true : undefined}>
      <header className="arts__manual-head">
        {manual.iconId === undefined ? null : <Icon id={manual.iconId} label={name} />}
        <span className="arts__manual-name">{name}</span>
        {/* 卡片右上角：生效中的标“生效中”，其余放小号切换按钮（总指挥 2026-12-16）。 */}
        {manual.active ? <span className="arts__active">{tr("loc.ui.art.active")}</span> : <Button {...button} />}
      </header>
      <ol className="arts__nodes">
        {manual.nodes.map((n) => (
          <li key={n.node} className="arts__node" data-unlocked={n.unlocked ? true : undefined}>
            <span>{n.text}</span>
            {n.unlocked ? null : <span className="arts__lock">{tr("loc.ui.art.node_locked", { node: realmNodeLabel(n.node) })}</span>}
          </li>
        ))}
      </ol>
    </article>
  );
}

interface SwitchConfirmProps {
  readonly manual: ManualView;
  readonly arts: ArtsView;
  readonly inline: boolean;
  readonly onDecide: (decision: ConfirmDecision) => void;
}

function SwitchConfirm({ manual, arts, inline, onDecide }: SwitchConfirmProps): ReactElement {
  const name = copyOf(manual.nameKey);
  const cost = arts.switchCost.free ? tr("loc.ui.art.confirm.cost_free") : tr("loc.ui.art.confirm.cost", { amount: arts.switchCost.amount ?? 0 });
  return (
    <ConfirmDialog
      title={tr("loc.ui.art.confirm.title")}
      facts={{ object: name, cost, result: tr("loc.ui.art.confirm.result", { name }) }}
      confirmLabel={tr("loc.ui.art.confirm.ok")}
      state="idle"
      inline={inline}
      onConfirm={() => onDecide("confirm")}
      onCancel={() => onDecide("cancel")}
    >
      {tr("loc.ui.art.confirm.body")}
    </ConfirmDialog>
  );
}

interface LoadoutProps {
  readonly arts: ArtsView;
  readonly nowMs: number;
  readonly inCombat: boolean;
  readonly onDraftLoadout: (ids: readonly (string | null)[]) => void;
  readonly onSubmitLoadout: (ids: readonly (string | null)[]) => void;
}

/** 草稿跟着服务端视图走：视图里的槽换了（保存成功或别处改动），草稿回到新视图。 */
function useDraft(slots: readonly LoadoutSlot[]): [readonly LoadoutSlot[], (next: readonly LoadoutSlot[]) => void] {
  const [state, setState] = useState({ base: slots, draft: slots });
  const draft = state.base === slots ? state.draft : slots;
  return [draft, (next) => setState({ base: slots, draft: next })];
}

const idsOf = (slots: readonly LoadoutSlot[]): readonly (string | null)[] => slots.map((s) => s.skillId);

function LoadoutColumn(props: LoadoutProps): ReactElement {
  const { arts, nowMs } = props;
  const [draft, setDraft] = useDraft(arts.slots);
  const change = (next: readonly LoadoutSlot[]): void => {
    if (next === draft) return;
    setDraft(next);
    props.onDraftLoadout(idsOf(next));
  };
  const reason = props.inCombat ? tr("loc.ui.art.loadout_combat") : arts.ruleViolation === null ? null : tr("loc.ui.art.violation", { rule: arts.ruleViolation });
  const byId = new Map(arts.skills.map((s) => [s.id, s]));
  const col = useRef<HTMLElement>(null);
  const more = useMoreBelow(col);
  // 保存放在整页底部右侧（不随装配栏滚动，定高窗口里总能看到；窗口规格 6）。
  return (
    <>
      <section ref={col} className="arts__col arts__col--loadout" aria-label={tr("loc.ui.art.loadout")} data-overflow={more ? true : undefined}>
        <h3 className="realm__card-title">{tr("loc.ui.art.loadout")}</h3>
        <div className="arts__slots">
          {draft.map((slot, i) => (
            <SlotCell key={i} slot={slot} skill={slot.skillId === null ? undefined : byId.get(slot.skillId)} onPress={() => change(removeSkill(draft, i))} />
          ))}
        </div>
        <h3 className="realm__card-title">{tr("loc.ui.art.skills")}</h3>
        <div className="arts__skills">
          {arts.skills.map((s) => (
            <SkillTile key={s.id} skill={s} nowMs={nowMs} onPress={() => change(placeSkill(draft, s.id))} />
          ))}
        </div>
      </section>
      <SubmitRow reason={reason} inCombat={props.inCombat} onSubmit={() => props.onSubmitLoadout(idsOf(draft))} />
    </>
  );
}

function SubmitRow({ reason, inCombat, onSubmit }: { readonly reason: string | null; readonly inCombat: boolean; readonly onSubmit: () => void }): ReactElement {
  const label = tr("loc.ui.art.submit");
  return (
    <div className="arts__submit">
      {reason === null ? null : (
        <p className="arts__block" data-testid={inCombat ? "art-loadout-block" : "art-violation"}>
          {reason}
        </p>
      )}
      {reason === null ? <Button label={label} state="idle" onPress={() => onSubmit()} /> : <Button label={label} state="disabled" disabledReason={reason} hideNote onPress={() => undefined} />}
    </div>
  );
}

function SlotCell({ slot, skill, onPress }: { readonly slot: LoadoutSlot; readonly skill: SkillView | undefined; readonly onPress: () => void }): ReactElement {
  if (slot.unlockNode !== null) {
    const full = tr("loc.ui.art.slot_locked", { node: realmNodeLabel(slot.unlockNode) });
    return (
      <div className="arts__slot" data-testid="art-slot" data-locked aria-disabled="true" title={full} aria-label={full}>
        <span className="arts__slot-lock" aria-hidden="true" />
        <span className="arts__skill-name">{tr("loc.ui.art.slot_locked_short")}</span>
      </div>
    );
  }
  const name = skill === undefined ? "" : copyOf(skill.nameKey);
  return (
    <button type="button" className="arts__slot" data-testid="art-slot" data-empty={skill === undefined ? true : undefined} onClick={skill === undefined ? undefined : onPress}>
      {skill?.iconId === undefined ? null : <Icon id={skill.iconId} label={name} />}
      <span className="arts__skill-name">{skill === undefined ? tr("loc.ui.art.slot_empty") : name}</span>
    </button>
  );
}

function SkillTile({ skill, nowMs, onPress }: { readonly skill: SkillView; readonly nowMs: number; readonly onPress: () => void }): ReactElement {
  const name = copyOf(skill.nameKey);
  const locked = skill.unlockNode !== null;
  const left = remainingSeconds(skill.readyAtMs, nowMs);
  return (
    <button type="button" className="arts__skill" data-testid="art-skill" data-skill-id={skill.id} aria-disabled={locked} data-locked={locked ? true : undefined} onClick={locked ? undefined : onPress}>
      {skill.iconId === undefined ? null : <Icon id={skill.iconId} label={name} />}
      <span className="arts__skill-name">{name}</span>
      {skill.unlockNode === null ? null : <span className="arts__lock">{tr("loc.ui.art.skill_locked", { node: realmNodeLabel(skill.unlockNode) })}</span>}
      {left > 0 ? (
        <span className="arts__cd" data-testid="art-skill-cd">
          {tr("loc.ui.art.skill_cd", { seconds: left })}
        </span>
      ) : null}
    </button>
  );
}
