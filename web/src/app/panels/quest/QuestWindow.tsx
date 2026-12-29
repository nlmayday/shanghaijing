// 任务窗口外壳（P2-C08；UI-QUEST-001 任务日志、UI-QUEST-002 任务详情；04_ux/02 §4.6、§7、§8；02_requirements/14 §3、§4）。
// 一个窗口：页签按任务类型（本阶段主线、支线；悬赏、试炼、周任务页签隐藏），左日志右详情。只显示服务端视图，
// 追踪、取消追踪、提交、放弃只报告意图；查看后清红点记在客户端本地（quest-seen.ts）；任务视图、命令与埋点在 P2 任务合同落地后接入。
import { useState, type ReactElement } from "react";
import { questText, tq } from "../../../i18n/quest";
import { Tabs, Window, type WindowProps } from "../../../ui";
import { WINDOW_SIZE } from "../window-layout";
import { QuestDetail } from "./QuestDetail";
import { QuestLog } from "./QuestLog";
import { entriesOf, QUEST_SCREEN, QUEST_TABS, showsRedDot, type QuestLogView, type QuestSubmit, type QuestTab } from "./quest-model";
import { createQuestSeenStore, seenKey, type QuestSeenStore } from "./quest-seen";
import "./quest.css";

const SIZE = WINDOW_SIZE.quest;
/** 按内容定高的最小高度（设计单位）。 */
const MIN_HEIGHT_U = 280;

export interface QuestWindowProps {
  readonly phase: "loading" | "ready" | "error" | "disabled";
  readonly log: QuestLogView;
  /** 当前这笔提交命令的状态（调用方按服务端结果给出）。 */
  readonly submit: QuestSubmit;
  /** 背包已满（服务端视图给出）：提交时提示奖励进入奖励暂存。 */
  readonly bagFull: boolean;
  readonly errorText?: string;
  readonly disabledReason?: string;
  readonly onRetry?: () => void;
  readonly initial: WindowProps["initial"];
  readonly inline?: boolean;
  readonly initialTab?: QuestTab;
  /** 打开时选中的任务（如从 HUD 追踪或 NPC 处打开）。 */
  readonly initialQuestId?: string;
  /** 服务端文案键的取法；默认先查主表再查任务表，缺键显示键名并上报。 */
  readonly resolve?: (key: string) => string;
  readonly onClose: () => void;
  readonly onTrack: (questId: string) => void;
  readonly onUntrack: (questId: string) => void;
  readonly onSubmit: (questId: string, requestId: string) => void;
  /** 只有支线能放弃。 */
  readonly onAbandon: (questId: string, requestId: string) => void;
  /** 追踪是否可由玩家改（默认可以）；服务端没有追踪命令时给 false，详情不出追踪按钮。 */
  readonly trackEditable?: boolean;
  /** 最近一次放弃被拒的原因文案。 */
  readonly abandonError?: string;
  /** 手动置顶（P2-C22）：给了才出置顶按钮；pin 为 true 置顶、false 取消。 */
  readonly onPin?: (questId: string, pin: boolean) => void;
  /** 置顶顺序里上移（-1）、下移（1）。 */
  readonly onMovePin?: (questId: string, dir: -1 | 1) => void;
  /** 当前置顶顺序（服务端 track_order）；给了才能判断上移、下移是否到头。 */
  readonly pinOrder?: readonly string[];
  /** 置顶命令进行中。 */
  readonly pinPending?: boolean;
  /** 最近一次置顶被拒的原因文案。 */
  readonly pinError?: string;
  /** 红点已看记录（客户端本地，按角色；世界接线时传 createQuestSeenStore(browserSeenStorage(), 角色 ID)）。不给时只记在本窗口内存里。 */
  readonly seenStore?: QuestSeenStore;
}

export function QuestWindow(props: QuestWindowProps): ReactElement {
  const common = { title: tq("loc.ui.quest.title"), initial: props.initial, widthU: SIZE.w, minHeightU: MIN_HEIGHT_U, maxHeightU: SIZE.h, inline: props.inline ?? false, onClose: props.onClose } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  if (props.phase === "disabled") return <Window {...common} view="disabled" disabledReason={props.disabledReason ?? ""} />;
  if (props.phase === "loading") return <Window {...common} view="loading" />;
  // 空状态也用两栏与页签，说明写在列表区（巡检 2026-12-29，总指挥裁定 3）。
  const allEmpty = !props.log.entries.some((q) => (QUEST_TABS as readonly string[]).includes(q.type));
  return (
    <Window {...common} view="ready">
      <QuestBody {...props} allEmpty={allEmpty} />
    </Window>
  );
}

function firstTab(props: QuestWindowProps): QuestTab {
  if (props.initialTab !== undefined) return props.initialTab;
  const picked = props.log.entries.find((q) => q.questId === props.initialQuestId);
  return QUEST_TABS.find((t) => t === picked?.type) ?? QUEST_TABS.find((t) => entriesOf(props.log.entries, t).length > 0) ?? "main";
}

function QuestBody(props: QuestWindowProps & { readonly allEmpty: boolean }): ReactElement {
  const resolve = props.resolve ?? questText;
  const [tab, setTab] = useState<QuestTab>(() => firstTab(props));
  const [selectedId, setSelectedId] = useState<string | null>(props.initialQuestId ?? null);
  const [store] = useState<QuestSeenStore>(() => props.seenStore ?? createQuestSeenStore(null, ""));
  const [seen, setSeen] = useState<ReadonlySet<string>>(() => store.keys());
  const markSeen = (id: string): void => {
    const entry = props.log.entries.find((q) => q.questId === id);
    if (entry === undefined || !showsRedDot(entry, seen)) return;
    store.add(seenKey(entry));
    setSeen(store.keys());
  };
  const select = (id: string): void => {
    setSelectedId(id);
    markSeen(id);
  };
  const change = (id: string): void => setTab(QUEST_TABS.find((x) => x === id) ?? "main");
  const entries = entriesOf(props.log.entries, tab);
  const selected = entries.find((q) => q.questId === selectedId) ?? null;
  const tabs = QUEST_TABS.map((id) => ({ id, label: tq(`loc.ui.quest.tab.${id}`), dot: entriesOf(props.log.entries, id).some((q) => showsRedDot(q, seen)) }));
  const tracked = props.log.entries.filter((q) => q.tracked).length;
  return (
    <div className="quest" data-testid="quest-tabs" data-quest-state={props.allEmpty ? "empty" : "ready"}>
      <Tabs view="ready" variant="window" tabs={tabs} activeId={tab} onChange={change}>
        <div className="quest__page">
          <p className="quest__count">{tq("loc.ui.quest.tracked_count", { count: tracked, limit: props.log.trackLimit })}</p>
          <div className="quest__columns">
            <div className="quest__log" data-screen={QUEST_SCREEN.log}>
              <QuestLog entries={entries} selectedId={selected?.questId ?? null} seen={seen} resolve={resolve} onSelect={select} emptyText={tq(props.allEmpty ? "loc.ui.quest.empty" : "loc.ui.quest.tab_empty")} />
            </div>
            <QuestDetail
              entry={selected}
              hint={tq(props.allEmpty ? "loc.ui.quest.detail_empty" : "loc.ui.quest.pick_hint")}
              trackFull={tracked >= props.log.trackLimit}
              trackLimit={props.log.trackLimit}
              submit={props.submit}
              bagFull={props.bagFull}
              inline={props.inline ?? false}
              resolve={resolve}
              onTrack={props.onTrack}
              onUntrack={props.onUntrack}
              onSubmit={(id, requestId) => {
                markSeen(id);
                props.onSubmit(id, requestId);
              }}
              onAbandon={props.onAbandon}
              trackEditable={props.trackEditable ?? true}
              abandonError={props.abandonError}
              {...(props.onPin === undefined ? {} : { pin: { onPin: props.onPin, onMove: props.onMovePin, ...(props.pinOrder === undefined ? {} : { order: props.pinOrder }), full: props.log.entries.filter((e) => e.pinned === true).length >= props.log.trackLimit, pending: props.pinPending ?? false, error: props.pinError ?? "" } })}
            />
          </div>
        </div>
      </Tabs>
    </div>
  );
}
