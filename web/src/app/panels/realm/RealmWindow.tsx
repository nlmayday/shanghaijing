// 境界与功法窗口外壳（P2 界面骨架，UI-REALM-001 境界与修为、UI-ART-001 功法与技能，04_ux/02 §4.3、§7）。
import { Unopened } from "../../../ui/Unopened";
// 一个窗口两个页签：境界页显示当前节点、修为进度、下一节点解锁、下一次免费扩容、突破入口与节点提升提示；
// 功法页见 ArtsTab。只显示传进来的服务端视图；突破、切换功法、保存装配只报告意图，命令与等待在 P2 合同接入。
// 试炼、渡劫、追赶、月契各栏本阶段隐藏（不渲染占位）。
import { useState, type ReactElement } from "react";
import { realmNodeLabel } from "../../../i18n/realm";
import { tr } from "../../../i18n/realm-panel";
import { Button, ProgressBar, Tabs, Window, type WindowProps } from "../../../ui";
import { WINDOW_SIZE } from "../window-layout";
import { ArtsTab, type ArtsCallbacks } from "./ArtsTab";
import { currentMajorName, RealmLadder } from "./RealmLadder";
import { REALM_SCREEN, type ArtsView, type NodeUpView, type RealmTab, type RealmView } from "./realm-model";
import "./realm.css";

/** 境界与功法两页共用一个定高窗口，切页签不跳（窗口规格 2，总指挥 2026-12-16）。 */
const SIZE = WINDOW_SIZE.realm;

export interface RealmWindowProps extends ArtsCallbacks {
  readonly phase: "loading" | "ready" | "error" | "disabled";
  readonly initialTab: RealmTab;
  readonly realm: RealmView | null;
  readonly arts: ArtsView | null;
  /** 节点提升提示（服务端在突破成功后给出）；没有时为空。 */
  readonly nodeUp: NodeUpView | null;
  /** 当前时间（毫秒），与视图里的绝对到期时间对照显示剩余时间。 */
  readonly nowMs: number;
  readonly inCombat: boolean;
  readonly outsideSafeZone: boolean;
  readonly errorText?: string;
  readonly disabledReason?: string;
  readonly onRetry?: () => void;
  readonly initial: WindowProps["initial"];
  readonly inline?: boolean;
  readonly onClose: () => void;
  readonly onBreakthrough: () => void;
  readonly onDismissNodeUp: () => void;
  /** 突破命令的进行状态与服务端拒绝原因（文案已按错误码解好）；不给按空闲。 */
  readonly breakthrough?: BreakthroughState;
  /** 功法切换命令的进行状态与服务端拒绝原因（P2-A09）；不给按空闲。 */
  readonly switchState?: BreakthroughState;
}

export interface BreakthroughState {
  readonly pending: boolean;
  readonly error: string | null;
}

const IDLE: BreakthroughState = { pending: false, error: null };

export function RealmWindow(props: RealmWindowProps): ReactElement {
  // 说明“?”属于窗口，两个页签都显示（总指挥 2026-12-16）。
  const common = { title: tr("loc.ui.realm.title"), help: tr("loc.ui.realm.help"), initial: props.initial, memoryKey: "realm", widthU: SIZE.w, heightU: SIZE.h, inline: props.inline ?? false, onClose: props.onClose } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  if (props.phase === "disabled") return <Window {...common} view="disabled" disabledReason={props.disabledReason ?? ""} />;
  if (props.phase === "loading" || props.realm === null) return <Window {...common} view="loading" />;
  return (
    <Window {...common} view="ready">
      <RealmBody {...props} realm={props.realm} />
    </Window>
  );
}

type BodyProps = RealmWindowProps & { readonly realm: RealmView };

function RealmBody(props: BodyProps): ReactElement {
  const [tab, setTab] = useState<RealmTab>(props.initialTab);
  const tabs = [
    { id: "realm", label: tr("loc.ui.realm.tab.realm") },
    { id: "arts", label: tr("loc.ui.realm.tab.arts") },
  ];
  return (
    <div className="realm-win">
      <Tabs view="ready" variant="window" tabs={tabs} activeId={tab} onChange={(id) => setTab(id === "arts" ? "arts" : "realm")}>
        {tab === "realm" ? (
          <RealmPage realm={props.realm} nodeUp={props.nodeUp} breakthrough={props.breakthrough ?? IDLE} onBreakthrough={props.onBreakthrough} onDismissNodeUp={props.onDismissNodeUp} />
        ) : props.arts === null ? (
          // 功法与装配协议上线前：境界页照常可用，功法页只写即将开放。
          <Unopened text={tr("loc.ui.realm.arts_soon")} testId="realm-arts-soon" />
        ) : (
          <ArtsTab arts={props.arts} switchState={props.switchState ?? IDLE} nowMs={props.nowMs} inCombat={props.inCombat} outsideSafeZone={props.outsideSafeZone} inline={props.inline ?? false} onConfirmSwitch={props.onConfirmSwitch} onDecision={props.onDecision} onDraftLoadout={props.onDraftLoadout} onSubmitLoadout={props.onSubmitLoadout} />
        )}
      </Tabs>
    </div>
  );
}

interface RealmPageProps {
  readonly realm: RealmView;
  readonly nodeUp: NodeUpView | null;
  readonly breakthrough: BreakthroughState;
  readonly onBreakthrough: () => void;
  readonly onDismissNodeUp: () => void;
}

function breakthroughButton(b: BreakthroughState, onPress: () => void): ReactElement {
  const label = tr("loc.ui.realm.breakthrough");
  if (b.pending) return <Button label={label} state="pending" onPress={onPress} />;
  if (b.error !== null) return <Button label={label} state="error" errorText={b.error} onPress={onPress} />;
  return <Button label={label} state="idle" onPress={onPress} />;
}

/** 境界页：左侧境界阶梯是视觉主体；右栏当前节点与修为条、下一节点卡、免费扩容卡，底部左“已满”、右突破入口。 */
function RealmPage({ realm, nodeUp, breakthrough, onBreakthrough, onDismissNodeUp }: RealmPageProps): ReactElement {
  return (
    <div className="realm" data-screen={REALM_SCREEN.realm} data-realm-state={realm.nextNode === null ? "empty" : "ready"}>
      <RealmLadder node={realm.node} />
      <div className="realm__main">
        <span className="realm__mark" aria-hidden="true">
          {currentMajorName(realm.node)}
        </span>
        <section className="realm__now">
          <p className="realm__current" data-testid="realm-current">
            {realmNodeLabel(realm.node)}
          </p>
          <ProgressBar view="ready" label={tr("loc.ui.realm.cultivation")} value={realm.cultivation.current} max={realm.cultivation.needed} />
        </section>
        <NextNode realm={realm} />
        <p className="realm__card realm__card--row" data-testid="realm-expand">
          {realm.nextFreeExpand === null ? (
            tr("loc.ui.realm.next_expand_none")
          ) : (
            // 节点一行、格数一行，格数不在词中间断开（总指挥 2026-12-15）。
            <>
              <span className="realm__dim">{tr("loc.ui.realm.next_expand", { node: realmNodeLabel(realm.nextFreeExpand.node) })}</span>
              <span className="realm__nowrap">{tr("loc.ui.realm.next_expand_slots", { bag: realm.nextFreeExpand.bagSlots, warehouse: realm.nextFreeExpand.warehouseSlots })}</span>
            </>
          )}
        </p>
        {nodeUp === null ? null : <NodeUpNotice notice={nodeUp} onDismiss={onDismissNodeUp} />}
        <footer className="realm__foot">
          {realm.full ? (
            <span className="realm__full" data-testid="realm-full">
              {tr("loc.ui.realm.full")}
            </span>
          ) : null}
          {realm.breakthroughEntry === null ? null : (
            <div className="realm__breakthrough" data-testid="realm-breakthrough">
              {breakthroughButton(breakthrough, () => onBreakthrough())}
            </div>
          )}
        </footer>
      </div>
    </div>
  );
}

function NextNode({ realm }: { readonly realm: RealmView }): ReactElement {
  if (realm.nextNode === null) {
    return (
      <div className="realm__card" data-testid="realm-next">
        <p className="realm__note">{tr("loc.ui.realm.top")}</p>
      </div>
    );
  }
  return (
    <div className="realm__card" data-testid="realm-next">
      <h3 className="realm__card-title">{tr("loc.ui.realm.next_node", { node: realmNodeLabel(realm.nextNode) })}</h3>
      <ul className="realm__list">
        {realm.nextUnlocks.map((text) => (
          <li key={text}>{text}</li>
        ))}
      </ul>
    </div>
  );
}

/** 节点提升提示：属性变化（前后值）与新解锁内容，全部来自服务端视图。 */
export function NodeUpNotice({ notice, onDismiss }: { readonly notice: NodeUpView; readonly onDismiss: () => void }): ReactElement {
  return (
    <section className="realm__nodeup" data-testid="realm-node-up" role="status">
      <h3 className="realm__heading">{tr("loc.ui.realm.nodeup.title", { node: realmNodeLabel(notice.node) })}</h3>
      {notice.attrs.length > 0 ? (
        <dl className="realm__attrs" aria-label={tr("loc.ui.realm.nodeup.attrs")}>
          {notice.attrs.map((a) => (
            <div key={a.label} className="realm__attr">
              <dt>{a.label}</dt>
              <dd>{tr("loc.ui.realm.nodeup.change", { before: a.before, after: a.after })}</dd>
            </div>
          ))}
        </dl>
      ) : null}
      {notice.unlocks.length > 0 ? (
        <div>
          <span className="realm__sub">{tr("loc.ui.realm.nodeup.unlocks")}</span>
          <ul className="realm__list">
            {notice.unlocks.map((text) => (
              <li key={text}>{text}</li>
            ))}
          </ul>
        </div>
      ) : null}
      <Button label={tr("loc.ui.realm.nodeup.dismiss")} state="idle" variant="secondary" onPress={() => onDismiss()} />
    </section>
  );
}
