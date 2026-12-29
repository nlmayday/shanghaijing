import { useEffect, useSyncExternalStore, type ReactElement, type ReactNode } from "react";
import { prefetchItemTipCard } from "../../../ui/LazyItemHoverTip";
import { th } from "../../../i18n/hud";
import type { UiTelemetry } from "../../../telemetry/ui-events";
import config from "./hud-config.json";
import { ChatBox } from "./ChatBox";
import type { ChatSize, ChatSizeStore } from "./chat-size";
import type { HudChatFeed, HudChatMessage } from "./chat-types";
import { useChatSize } from "./useChatSize";
import { CycleIcon } from "./hud-icons";
import { Slot } from "./HudSlot";
import { HUD_ICONS, targetDisplayName } from "./hud-model";
import { PanelCorners } from "../../../ui/PanelCorners";
import { HUD_ART, HudArt } from "./HudArt";
import type { HudBossBar, HudIconRenderer, HudMapMark, HudMapShape, HudRecall, HudView } from "./hud-types";
import { hudShows, type HudElement } from "./hud-elements";
import { ExpBar } from "./ExpBar";
import { MapCluster } from "./MapCluster";
import { QuestTracker, type QuestTrackerProps } from "./QuestTracker";
import { DangerPrompt } from "./DangerPrompt";
import { EscortBanner } from "./EscortBanner";
import { ControlAlert } from "./ControlAlert";
import { DeathPanel } from "./DeathPanel";
import { LostDialog, NetBanner, UpdateBanner } from "./NetStatus";
import { ReasonButton } from "./ReasonButton";
import { RecallBar } from "./RecallBar";
import { ResourceArc } from "./ResourceArc";
import { ConnectedLootList, type LootSource } from "../loot/ConnectedLootList";
import { LootList, type LootListProps } from "../loot/LootList";
import { PickupToasts } from "./PickupToasts";
import { SkillBar } from "./SkillBar";
import type { HudHotbar } from "./hotbar-types";
import type { AimPreview, SkillCast } from "./skill-types";
import { DockShape } from "./DockShape";
import { SelfFrame } from "./SelfFrame";
import { StatusIcons } from "./StatusIcons";
import { SystemButtons, type SystemHandlers } from "./SystemButtons";
import { TargetFrame } from "./TargetFrame";
import { useTopAvoid, type TopAvoid } from "./useTopAvoid";
import { BossBar } from "./BossBar";
import { useHudTelemetry } from "./use-hud-telemetry";
import { useHudView } from "./use-hud-view";
import "./hud.css";
import "./hud-skin.css";
import "./hud-pc.css";

export interface HudProps {
  /** 取当前展示数据；HUD 每 100 毫秒调用一次并做比较，没变化不渲染。 */
  readonly read: () => HudView;
  /** 想立刻刷新时（例如选中变化）由世界侧触发；返回取消函数。 */
  readonly subscribe?: (refresh: () => void) => () => void;
  readonly map: HudMapShape;
  /** 位图图标渲染（安全区、死亡、状态图标），由世界页注入。 */
  readonly renderIcon: HudIconRenderer;
  readonly onCycleTarget: () => void;
  /** 玩家按下技能键（点按，或拖出指向后松手）：世界侧换成施放意图。 */
  readonly onCast: (cast: SkillCast) => void;
  /** 指向期间的预览（取消区与松手后为 null），世界侧据此在地面画预览。 */
  readonly onAimPreview: (preview: AimPreview | null) => void;
  /** 点复活：发一次复活意图。结果与失败原因随展示数据回来（HudDeath）。 */
  readonly onRespawn: () => void;
  /** 自动重连放弃后，玩家点“重试连接”。 */
  readonly onRetryNet: () => void;
  /** 有新版本时玩家点“刷新”；缺省刷新整页。 */
  readonly onReload?: () => void;
  /** 被顶号或登录失效后回登录页。 */
  readonly onBackToLogin: () => void;
  readonly telemetry: UiTelemetry;
  readonly now: () => number;
  /** 任务追踪（P2-C08）：给了才显示在左侧中部；点条目报告 onNavigate，寻路由世界层做。 */
  readonly questTracker?: QuestTrackerProps;
  /** 可见元素白名单（P2-C09 强制教学每一步只显示该步需要的元素）：不给时全部显示；断线、被顶号、死亡界面不受影响。 */
  readonly visibleElements?: readonly HudElement[];
  /** 小地图上的地点标记（P2-C10：营地、界碑、区域出口、任务目标），由世界侧给出。 */
  readonly mapMarks?: readonly HudMapMark[];
  /** 回城读条（P2-C10，UI-HUD-007 回城部分）：给了才在技能底座上方显示。 */
  readonly recall?: HudRecall | null;
  /** 回城按钮（小地图左侧那一列）：给了才显示。按下发回城意图，读条中按下即取消，以服务端回城状态为准。 */
  readonly onRecall?: () => void;
  /** 打开地图窗口：给了才把小地图做成按钮、启用世界地图按钮。 */
  readonly onOpenMap?: () => void;
  /** 右下系统按钮里已开放的入口（设置齿轮、角色、背包等，世界页给）；没给的置灰。 */
  readonly systemHandlers?: SystemHandlers;
  /** 拾取列表（P2-C13，UI-HUD-004）：靠近掉落时由世界侧给出，显示在右下的临时格；单取、全取只报意图。 */
  /** 世界页给 LootSource（按轮询读附近掉落）；整屏预览直接给固定视图。 */
  readonly loot?: Omit<LootListProps, "now"> | LootSource | null;
  /** 物品快捷栏（P2-C17）：给了，技能栏里没被已开放技能占用的格可以放消耗品、按键使用。 */
  readonly hotbar?: HudHotbar;
  /** 聊天框的本地消息源（DEC-2026-167）；不给时聊天框显示空状态。 */
  readonly chat?: HudChatFeed;
  /** 聊天框尺寸按角色存取（窗口规格 9）；不给时尺寸只在本次有效。 */
  readonly chatSize?: ChatSizeStore;
}

const NO_MESSAGES: readonly HudChatMessage[] = [];
const NO_FEED: HudChatFeed = { get: () => NO_MESSAGES, subscribe: () => () => undefined };

function cycleReason(view: HudView): string | undefined {
  if (view.self !== null && !view.self.alive) return th("loc.ui.hud.target.cycle_dead");
  return view.canCycle ? undefined : th("loc.ui.hud.target.cycle_none");
}

/** 白名单里有、且有东西可显示时才放出这一格。 */
function Gate({ on, id, children, size }: { readonly on: boolean; readonly id: string; readonly children: ReactNode; readonly size?: ChatSize | undefined }): ReactElement | null {
  return on ? <Slot id={id} {...(size === undefined ? {} : { size })}>{children}</Slot> : null;
}

type Shows = (el: HudElement) => boolean;

/** 首领条（P2-C15）：附近战斗中的首领，不随选中目标出现或消失。 */
function BossSlot({ bar, y, low }: { readonly bar: HudBossBar | null; readonly y: number; readonly low: boolean }): ReactElement | null {
  if (bar === null) return null;
  return (
    <Slot id="boss-bar" y={y} lowered={low}>
      <BossBar name={targetDisplayName({ kind: "monster", name: bar.name, templateId: bar.templateId })} hp={bar.hp} hpMax={bar.hpMax} boss={bar.boss} />
    </Slot>
  );
}

/** 左上与左侧：自身框、安全区标识、目标框与切换按钮、任务追踪。 */
/** 任务追踪空态的“打开任务日志”走系统按钮的任务入口；入口没开放时不放按钮。 */
function withOpenLog(tracker: QuestTrackerProps | undefined, open: (() => void) | undefined): QuestTrackerProps | undefined {
  if (tracker === undefined || open === undefined || tracker.onOpenLog !== undefined) return tracker;
  return { ...tracker, onOpenLog: open };
}

function LeftColumn({ view, shows, icon, questTracker, onCycleTarget, boss }: { readonly view: HudView; readonly shows: Shows; readonly icon: HudIconRenderer; readonly questTracker: QuestTrackerProps | undefined; readonly onCycleTarget: () => void; readonly boss: TopAvoid }): ReactElement {
  const reason = cycleReason(view);
  return (
    <>
      <Gate on={shows("self")} id="self">
        <SelfFrame view={view} icon={icon} />
      </Gate>
      <Gate on={shows("self-status")} id="self-status">
        {/* 增益一排固定占位：没有增益时不画图标，格子仍在，别的元素不进来。 */}
        <div className="hud-buffs" data-testid="hud-self-buffs">
          <StatusIcons statuses={view.self?.statuses ?? []} icon={icon} />
        </div>
      </Gate>
      {/* 战斗中（P2-S07f）与安全区共用自身框右下这一格：战斗中优先（安全区里打不起来）。脱战后淡出。 */}
      <Gate on={shows("self") && view.self?.combat !== undefined} id="safe-zone">
        <div className="hud-combat" data-testid="hud-combat" role="status">
          {view.self?.combat !== undefined && view.self.combat.leavesInS > 0 ? th("loc.ui.hud.combat", { seconds: view.self.combat.leavesInS }) : th("loc.ui.hud.combat_ending")}
        </div>
      </Gate>
      <Gate on={shows("safe-zone") && view.self?.inSafeZone === true && view.self.combat === undefined} id="safe-zone">
        <div className="hud-safe" data-testid="hud-safe-zone">
          <span className="hud-safe__icon">{icon(HUD_ICONS.safeZone, th("loc.ui.hud.safe_zone"))}</span>
          <span>{th("loc.ui.hud.safe_zone")}</span>
        </div>
      </Gate>
      <Gate on={shows("quest-tracker") && questTracker !== undefined} id="quest-tracker">
        {/* 任务追踪始终带“任务”标题面板（方案 C），空状态在面板里。 */}
        <section className="hud-panel hud-quest-panel" aria-label={th("loc.ui.hud.quest.title")}>
          <h2 className="hud-panel__title">{th("loc.ui.hud.quest.title")}</h2>
          {questTracker !== undefined ? <QuestTracker {...questTracker} /> : null}
          <PanelCorners />
        </section>
      </Gate>
      <Gate on={shows("target") && view.target !== null} id="target">
        <TargetFrame target={view.target} icon={icon} />
      </Gate>
      {/* 目标的状态图标（总指挥 2026-12-29）：目标框正下方两行，超出收成“+N”。 */}
      <Gate on={shows("target") && view.target !== null && view.target.statuses.length > 0} id="target-status">
        <div className="hud-target-buffs" data-testid="hud-target-buffs">
          <StatusIcons statuses={view.target?.statuses ?? []} icon={icon} max={config.targetStatusMax} />
        </div>
      </Gate>
      <BossSlot bar={shows("target") ? (view.bossBar ?? null) : null} y={boss.bossY} low={boss.bossLow} />
      <Gate on={shows("target-cycle")} id="target-cycle">
        <ReasonButton round label={th("loc.ui.hud.target.cycle")} icon={<CycleIcon />} onPress={onCycleTarget} {...(reason !== undefined ? { disabledReason: reason } : {})} />
      </Gate>
    </>
  );
}

interface DockProps {
  readonly view: HudView;
  readonly shows: Shows;
  readonly props: HudProps;
}

/** 底部居中：技能底座（普攻、两侧月弧资源槽、两排 20 格技能）与回城读条。 */
function SkillDock({ view, shows, props }: DockProps): ReactElement {
  const self = view.self;
  const dim = self !== null && !self.alive;
  const anyBar = shows("skill-basic") || shows("skills");
  const recall = props.recall ?? view.recall ?? null;
  return (
    <>
      {anyBar ? (
        <Slot id="skill-dock" active={false}>
          <div className="hud-dock" aria-hidden="true">
            <DockShape />
            {(["left", "right"] as const).map((side) => (
              <span key={side} className="hud-dock__cloud" data-side={side}>
                <HudArt id={HUD_ART.arcEnd} slot={`arc-end-${side}`} icon={props.renderIcon} />
              </span>
            ))}
            {(["left", "right"] as const).map((side) => (
              <span key={side} className="hud-dock__corner" data-side={side}>
                <HudArt id={HUD_ART.panelCorner} slot={`corner-${side}`} icon={props.renderIcon} />
              </span>
            ))}
          </div>
        </Slot>
      ) : null}
      <Gate on={shows("self")} id="hp-arc">
        <ResourceArc kind="hp" side="left" value={self?.hp ?? null} max={self?.hpMax ?? null} dim={dim} />
      </Gate>
      <Gate on={shows("self")} id="mp-arc">
        <ResourceArc kind="mp" side="right" value={self?.mp ?? null} max={self?.mpMax ?? null} dim={dim} />
      </Gate>
      {anyBar ? (
        <SkillBar bar={view.skillBar} phase={view.phase} net={view.net} alive={self?.alive ?? true} inSafeZone={self?.inSafeZone ?? false} control={view.control?.kind ?? null} icon={props.renderIcon} onCast={props.onCast} onAim={props.onAimPreview} show={{ basic: shows("skill-basic"), skills: shows("skills") }} {...(props.hotbar === undefined ? {} : { hotbar: props.hotbar })} />
      ) : null}
      {recall !== null ? (
        <Slot id="recall-bar">
          <RecallBar recall={recall} now={props.now} />
        </Slot>
      ) : null}
    </>
  );
}

/** 左下聊天框与贴底经验条（教学白名单元素 chat、exp）。 */
function ChatAndExp({ view, feed, shows, sizeStore }: { readonly view: HudView; readonly feed: HudChatFeed; readonly shows: Shows; readonly sizeStore: ChatSizeStore | undefined }): ReactElement {
  const messages = useSyncExternalStore(feed.subscribe, feed.get);
  const chat = useChatSize(sizeStore);
  return (
    <>
      <Gate on={shows("chat")} id="chat" size={chat.custom}>
        <ChatBox phase={view.phase} messages={messages} size={chat.current} onResize={chat.set} onResizeEnd={chat.commit} />
      </Gate>
      <Gate on={shows("exp")} id="exp">
        <ExpBar phase={view.phase} exp={view.exp} />
      </Gate>
    </>
  );
}

const reloadPage = (): void => window.location.reload();

/** 连接与生死：断线横幅、被顶号、死亡界面不受白名单影响。 */
function Overlays({ view, props, netY }: { readonly view: HudView; readonly props: HudProps; readonly netY: number }): ReactElement {
  if (view.link.lost !== null) return <LostDialog lost={view.link.lost} onBackToLogin={props.onBackToLogin} />;
  return (
    <>
      {view.net === "reconnecting" || view.net === "down" ? (
        <Slot id="net-banner" y={netY}>
          <NetBanner level={view.net} link={view.link} onRetry={props.onRetryNet} />
        </Slot>
      ) : view.link.newBuild === true ? (
        <Slot id="net-banner" y={netY}>
          <UpdateBanner onReload={props.onReload ?? reloadPage} />
        </Slot>
      ) : null}
      {view.escort != null && view.death === null ? <EscortBanner escort={view.escort} /> : null}
      {view.danger != null ? <DangerPrompt danger={view.danger} /> : null}
      {view.control != null ? <ControlAlert control={view.control} icon={props.renderIcon} /> : null}
      {view.death !== null ? <DeathPanel death={view.death} net={view.net} icon={props.renderIcon} onRespawn={props.onRespawn} /> : null}
    </>
  );
}

// UI-HUD-001 世界 HUD 的布局骨架（DEC-2026-167 PC 布局，方案 C）。位置全部取自 hud-layout.ts。
/** 只放出背包时显示的系统按钮。 */
const BAG_ONLY = ["sys-bag"] as const;

export default function Hud(props: HudProps): ReactElement {
  const { read, subscribe, map, renderIcon, telemetry, now, questTracker, visibleElements, mapMarks, onRecall, onOpenMap, loot, systemHandlers } = props;
  const view = useHudView(read, config.pollMs, subscribe);
  useHudTelemetry(telemetry, now, view);
  // 快捷栏物品提示的卡片单独成包（HUD 分包减重）：HUD 挂上就预取，第一次悬停与原来一样立即出。
  useEffect(() => void prefetchItemTipCard(), []);
  const shows: Shows = (el) => hudShows(visibleElements, el);
  const avoid = useTopAvoid(shows("target") && view.target !== null);
  return (
    <div className="hud" data-viewport="hud-pc" data-testid="hud" role="group" aria-label={th("loc.ui.hud.label")}>
      <LeftColumn view={view} shows={shows} icon={renderIcon} questTracker={withOpenLog(questTracker, systemHandlers?.quest)} onCycleTarget={props.onCycleTarget} boss={avoid} />
      <MapCluster view={view} map={map} {...(mapMarks !== undefined ? { marks: mapMarks } : {})} {...(onOpenMap !== undefined ? { onOpenMap } : {})} {...(onRecall !== undefined ? { onRecall } : {})} show={{ minimap: shows("minimap"), net: shows("net"), recall: shows("recall") }} icon={renderIcon} />
      <SkillDock view={view} shows={shows} props={props} />
      <ChatAndExp view={view} feed={props.chat ?? NO_FEED} shows={shows} sizeStore={props.chatSize} />
      {shows("settings") || shows("bag") ? <SystemButtons phase={view.phase} handlers={systemHandlers ?? {}} icon={renderIcon} {...(shows("settings") ? {} : { only: BAG_ONLY })} /> : null}
      {loot !== undefined && loot !== null && shows("loot") ? (
        // 格子本身放行指针（列表短时空出来的部分照常点地），列表贴底向上长，列表自身拦住指针。
        <Slot id="loot-list" active={false}>
          <div className="hud-loot-dock">
            {"read" in loot ? <ConnectedLootList source={loot} now={now} /> : <LootList {...loot} now={now} />}
          </div>
        </Slot>
      ) : null}
      {loot !== undefined && loot !== null && "read" in loot && loot.gains !== undefined ? (
        // 拾取提示只看不点：整格放行指针，不吞技能栏正上方的点地（2026-12-25 西南门走不过去）。
        <Slot id="pickup-toasts" active={false}>
          <PickupToasts read={loot.gains} />
        </Slot>
      ) : null}
      <Overlays view={view} props={props} netY={avoid.netY} />
    </div>
  );
}
