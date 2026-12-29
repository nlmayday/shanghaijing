// 任务详情（UI-QUEST-002）：目标与进度、奖励及其绑定说明、替代路径说明；主线没有放弃按钮（可暂停，不会永久错过，02_requirements/14 §3）。
// 追踪、提交、放弃只报告意图；提交按钮的等待与结果读调用方给的命令状态，连点只发一条。
import { useState, type ReactElement } from "react";
import { lookupCopy } from "../../../i18n";
import { npcName } from "../../../i18n/npc";
import { tq } from "../../../i18n/quest";
import { Button, ConfirmDialog, ProgressBar, Tooltip } from "../../../ui";
import { canAbandon, QUEST_SCREEN, type QuestEntry, type QuestFactionView, type QuestSubmit } from "./quest-model";

export interface QuestDetailProps {
  readonly entry: QuestEntry | null;
  /** 没选任务时右栏的提示；空字符串不写（任务日志全空时，说明已在列表区）。 */
  readonly hint: string;
  readonly trackFull: boolean;
  readonly trackLimit: number;
  readonly submit: QuestSubmit;
  readonly bagFull: boolean;
  readonly inline: boolean;
  readonly resolve: (key: string) => string;
  readonly onTrack: (questId: string) => void;
  readonly onUntrack: (questId: string) => void;
  readonly onSubmit: (questId: string, requestId: string) => void;
  readonly onAbandon: (questId: string, requestId: string) => void;
  /** 能不能追踪、取消追踪（默认能）；追踪由服务端定、没有命令时给 false，不出这两个按钮。 */
  readonly trackEditable?: boolean;
  /** 最近一次放弃被拒的原因文案（调用方按服务端结果给出）；没有为空。 */
  readonly abandonError?: string | undefined;
  /** 手动置顶（P2-C22）；不给不出按钮。full：置顶已达上限（trackLimit）。 */
  readonly pin?: { readonly onPin: (questId: string, pin: boolean) => void; readonly onMove?: ((questId: string, dir: -1 | 1) => void) | undefined; readonly order?: readonly string[]; readonly full: boolean; readonly pending: boolean; readonly error: string };
}

export function QuestDetail(props: QuestDetailProps): ReactElement {
  const { entry, resolve } = props;
  return (
    <div className="quest__detail" data-screen={QUEST_SCREEN.detail} data-testid="quest-detail">
      {entry === null ? (
        props.hint === "" ? null : (
          <p className="quest__note quest__detail-empty" data-testid="quest-detail-empty">
            {props.hint}
          </p>
        )
      ) : (
        <>
          <div className="quest__detail-head">
            <h3 className="quest__detail-title">{resolve(entry.titleKey)}</h3>
            <span className="quest-row__state" data-state={entry.state}>
              {tq(`loc.ui.quest.state.${entry.state}`)}
            </span>
          </div>
          <div className="quest__detail-scroll">
            {entry.summaryKey === "" ? null : <p className="quest__summary">{resolve(entry.summaryKey)}</p>}
            <Objectives entry={entry} resolve={resolve} />
            {entry.rewards.length === 0 ? null : <Rewards entry={entry} resolve={resolve} />}
            {entry.altPathKey !== null ? (
              <section className="quest__section">
                <h4 className="quest__section-title">{tq("loc.ui.quest.alt_path")}</h4>
                <p className="quest__summary">{resolve(entry.altPathKey)}</p>
              </section>
            ) : null}
            {entry.type === "main" ? <p className="quest__note">{tq("loc.ui.quest.main_no_abandon")}</p> : null}
            {props.abandonError === undefined || props.abandonError === "" ? null : (
              <p className="quest__warn" role="alert">
                {props.abandonError}
              </p>
            )}
            {entry.state === "submittable" && props.bagFull ? <p className="quest__warn">{tq("loc.ui.quest.bag_full_stash")}</p> : null}
          </div>
          <Actions key={entry.questId} {...props} entry={entry} />
        </>
      )}
    </div>
  );
}

function Objectives({ entry, resolve }: { readonly entry: QuestEntry; readonly resolve: (key: string) => string }): ReactElement {
  // 前置目标查不到（空串）时只说“先完成前面的目标”，不出半句（P2-B21）。
  const lockText = (key: string): string => (key === "" ? tq("loc.ui.quest.objective.locked_plain") : tq("loc.ui.quest.objective.locked", { name: resolve(key) }));
  return (
    <section className="quest__section">
      <h4 className="quest__section-title">{tq("loc.ui.quest.objectives")}</h4>
      {entry.objectives.map((o) => (
        <div key={o.objectiveId} className="quest__objective" data-locked={o.lockedByKey === undefined ? undefined : "true"}>
          {o.lockedByKey === undefined ? null : (
            <Tooltip content={lockText(o.lockedByKey)}>
              <span className="quest__objective-lock" data-testid="quest-objective-lock" aria-label={lockText(o.lockedByKey)} />
            </Tooltip>
          )}
          <ProgressBar view="ready" label={resolve(o.textKey)} value={o.current} max={o.required} />
          {o.factionViews === undefined ? null : <FactionViews views={o.factionViews} resolve={resolve} />}
          {o.hintKey !== undefined && o.hintKey !== "" && o.current < o.required ? (
            <p className="quest__objective-hint" data-testid="quest-objective-hint">
              {resolve(o.hintKey)}
            </p>
          ) : null}
        </div>
      ))}
    </section>
  );
}

/** 门派视角目标：其余门派的解释，折叠、只读（P2-B19；03_content/11 §7.2）。 */
function FactionViews({ views, resolve }: { readonly views: readonly QuestFactionView[]; readonly resolve: (key: string) => string }): ReactElement {
  return (
    <details className="quest__faction-views" data-testid="quest-faction-views">
      <summary>{tq("loc.ui.quest.faction_views")}</summary>
      <ul>
        {views.map((v) => (
          <li key={v.classId}>{tq("loc.ui.quest.faction_view_line", { faction: lookupCopy(`loc.class.${v.classId}.name`), speaker: npcName(v.speakerNpcId), text: resolve(v.textKey) })}</li>
        ))}
      </ul>
    </details>
  );
}

function Rewards({ entry, resolve }: { readonly entry: QuestEntry; readonly resolve: (key: string) => string }): ReactElement {
  return (
    <section className="quest__section">
      <h4 className="quest__section-title">{tq("loc.ui.quest.rewards")}</h4>
      <ul className="quest__rewards">
        {entry.rewards.map((r) => (
          <li key={r.rewardId} className="quest__reward" data-reward-id={r.rewardId}>
            <span className="quest__reward-name">{tq("loc.ui.quest.reward.amount", { name: resolve(r.nameKey), amount: r.amount })}</span>
            <span className="quest__bind" data-bound={r.bound}>
              {tq(r.bound ? "loc.ui.quest.reward.bound" : "loc.ui.quest.reward.unbound")}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}

type SubmitButtonState = { readonly state: "idle" | "pending" } | { readonly state: "error"; readonly errorText: string };

/** 结果未知（querying）时按等待显示，查到结果前不能再提交；成功后回到可用（任务随新视图变为已完成）。 */
function submitButton(submit: QuestSubmit): SubmitButtonState {
  if (submit.state === "error") return { state: "error", errorText: submit.errorText };
  if (submit.state === "querying") return { state: "pending" };
  return { state: submit.state === "pending" ? "pending" : "idle" };
}

function TrackButton(props: QuestDetailProps & { readonly entry: QuestEntry }): ReactElement {
  const { entry } = props;
  if (entry.tracked) return <Button key="untrack" label={tq("loc.ui.quest.untrack")} state="idle" variant="secondary" onPress={() => props.onUntrack(entry.questId)} />;
  if (props.trackFull) return <Button key="full" label={tq("loc.ui.quest.track")} state="disabled" variant="secondary" disabledReason={tq("loc.ui.quest.track_full", { limit: props.trackLimit })} onPress={() => undefined} />;
  return <Button key="track" label={tq("loc.ui.quest.track")} state="idle" variant="secondary" onPress={() => props.onTrack(entry.questId)} />;
}

function PinButton({ entry, pin, limit }: { readonly entry: QuestEntry; readonly pin: NonNullable<QuestDetailProps["pin"]>; readonly limit: number }): ReactElement {
  const pinned = entry.pinned === true;
  const label = tq(pinned ? "loc.ui.quest.unpin" : "loc.ui.quest.pin");
  const press = (): void => pin.onPin(entry.questId, !pinned);
  if (pin.pending) return <Button key="pin" label={label} state="pending" variant="secondary" onPress={press} />;
  if (!pinned && pin.full) return <Button key="pin-full" label={label} state="disabled" variant="secondary" disabledReason={tq("loc.ui.quest.pin_full", { limit })} onPress={press} />;
  if (pin.error !== "") return <Button key="pin-error" label={label} state="error" errorText={pin.error} variant="secondary" onPress={press} />;
  return <Button key={pinned ? "unpin" : "pin"} label={label} state="idle" variant="secondary" onPress={press} />;
}

interface MoveButtonsProps {
  readonly questId: string;
  readonly onMove: (questId: string, dir: -1 | 1) => void;
  readonly pending: boolean;
  /** 置顶顺序；没给时不判断到头。 */
  readonly order?: readonly string[] | undefined;
}

/** 上移、下移：到头的方向置灰（总指挥 2026-12-26）。 */
function MoveButtons({ questId, onMove, pending, order }: MoveButtonsProps): ReactElement {
  const at = order?.indexOf(questId) ?? -1;
  const edge = (dir: -1 | 1): boolean => order !== undefined && at >= 0 && (dir < 0 ? at === 0 : at === order.length - 1);
  const button = (dir: -1 | 1, key: "loc.ui.quest.pin_up" | "loc.ui.quest.pin_down"): ReactElement => {
    const label = tq(key);
    const onPress = (): void => onMove(questId, dir);
    if (edge(dir)) return <Button key={key} label={label} state="disabled" disabledReason={tq(dir < 0 ? "loc.ui.quest.pin_top" : "loc.ui.quest.pin_bottom")} hideNote variant="secondary" size="small" onPress={onPress} />;
    return <Button key={key} label={label} state={pending ? "pending" : "idle"} variant="secondary" size="small" onPress={onPress} />;
  };
  return (
    <>
      {button(-1, "loc.ui.quest.pin_up")}
      {button(1, "loc.ui.quest.pin_down")}
    </>
  );
}

function Actions(props: QuestDetailProps & { readonly entry: QuestEntry }): ReactElement {
  const { entry } = props;
  const [abandoning, setAbandoning] = useState(false);
  // 本地按钮每次关掉确认框后换一个实例：服务器按钮在 idle 下按过一次就锁住，等状态变化才解锁。
  const [attempt, setAttempt] = useState(0);
  const closeConfirm = (): void => {
    setAbandoning(false);
    setAttempt((n) => n + 1);
  };
  return (
    <div className="quest__actions">
      {props.trackEditable === false ? null : <TrackButton {...props} />}
      {props.pin === undefined ? null : <PinButton entry={entry} pin={props.pin} limit={props.trackLimit} />}
      {props.pin?.onMove !== undefined && entry.pinned === true ? <MoveButtons questId={entry.questId} onMove={props.pin.onMove} pending={props.pin.pending} order={props.pin.order} /> : null}
      {canAbandon(entry) ? <Button key={`abandon-${attempt}`} label={tq("loc.ui.quest.abandon")} state="idle" variant="danger" onPress={() => setAbandoning(true)} /> : null}
      {entry.state === "submittable" ? <Button label={tq("loc.ui.quest.submit")} {...submitButton(props.submit)} onPress={(requestId) => props.onSubmit(entry.questId, requestId)} /> : null}
      {abandoning ? (
        <ConfirmDialog
          title={tq("loc.ui.quest.abandon_confirm.title")}
          facts={{ object: props.resolve(entry.titleKey), result: tq("loc.ui.quest.abandon_confirm.body") }}
          confirmLabel={tq("loc.ui.quest.abandon")}
          danger
          inline={props.inline}
          state="idle"
          onConfirm={(requestId) => {
            closeConfirm();
            props.onAbandon(entry.questId, requestId);
          }}
          onCancel={closeConfirm}
        >
          {null}
        </ConfirmDialog>
      ) : null}
    </div>
  );
}
