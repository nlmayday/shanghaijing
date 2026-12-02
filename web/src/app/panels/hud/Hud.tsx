import type { ReactElement, ReactNode } from "react";
import { th } from "../../../i18n/hud";
import type { UiTelemetry } from "../../../telemetry/ui-events";
import config from "./hud-config.json";
import { CycleIcon, MenuIcon, RecallIcon, SettingsIcon } from "./hud-icons";
import { Slot } from "./HudSlot";
import { HUD_ICONS } from "./hud-model";
import type { HudIconRenderer, HudMapMark, HudMapShape, HudRecall, HudView } from "./hud-types";
import { hudShows, type HudElement } from "./hud-elements";
import { MiniMap } from "./MiniMap";
import { QuestTracker, type QuestTrackerProps } from "./QuestTracker";
import { DeathPanel } from "./DeathPanel";
import { LostDialog, NetBadge, NetBanner } from "./NetStatus";
import { ReasonButton } from "./ReasonButton";
import { RecallBar } from "./RecallBar";
import { LootList, type LootListProps } from "../loot/LootList";
import { SkillBar } from "./SkillBar";
import type { AimPreview, SkillCast } from "./skill-types";
import { SelfFrame } from "./SelfFrame";
import { StatusIcons } from "./StatusIcons";
import { TargetFrame } from "./TargetFrame";
import { useHudTelemetry } from "./use-hud-telemetry";
import { useHudView } from "./use-hud-view";
import "./hud.css";
import "./hud-skin.css";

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
  /** 回城读条（P2-C10，UI-HUD-007 回城部分）：给了才在技能栏上方显示。 */
  readonly recall?: HudRecall | null;
  /** 回城按钮（P2-C10 总指挥裁决：小地图下方那排）：给了才显示。按下发回城意图，读条中按下即取消，以服务端回城状态为准。 */
  readonly onRecall?: () => void;
  /** 打开地图窗口（P2-C10 世界接线）：给了才把小地图做成按钮，点了打开地图。 */
  readonly onOpenMap?: () => void;
  /** 打开设置窗口（P2-C11）：给了才启用设置按钮；不给时按钮禁用并说明“设置面板未开放”。世界页的接线在后面做。 */
  readonly onOpenSettings?: () => void;
  /** 打开系统菜单（总指挥 2026-12-02）：给了才显示右下的系统菜单按钮。 */
  readonly onOpenMenu?: () => void;
  /** 拾取列表（P2-C13，UI-HUD-004）：靠近掉落时由世界侧给出，显示在右下的临时格；单取、全取只报意图。 */
  readonly loot?: Omit<LootListProps, "now"> | null;
}

function SettingsButton({ onOpen }: { readonly onOpen: (() => void) | undefined }): ReactElement {
  const label = th("loc.ui.hud.settings");
  if (onOpen === undefined) return <ReasonButton label={label} icon={<SettingsIcon />} onPress={() => undefined} disabledReason={th("loc.ui.hud.settings_disabled")} />;
  return <ReasonButton label={label} icon={<SettingsIcon />} onPress={onOpen} />;
}

/** 给了打开地图的回调时，小地图整块是一个按钮（名字带地图快捷键）；没给时原样。 */
function MapOpener({ onOpen, children }: { readonly onOpen: (() => void) | undefined; readonly children: ReactNode }): ReactElement {
  if (onOpen === undefined) return <>{children}</>;
  return (
    <button type="button" className="hud-map-open" aria-label={th("loc.ui.hud.minimap.open", { key: config.keyLabels.map })} onClick={onOpen}>
      {children}
    </button>
  );
}

function cycleReason(view: HudView): string | undefined {
  if (view.self !== null && !view.self.alive) return th("loc.ui.hud.target.cycle_dead");
  return view.canCycle ? undefined : th("loc.ui.hud.target.cycle_none");
}

/** 白名单里有、且有东西可显示时才放出这一格。 */
function Gate({ on, id, children }: { readonly on: boolean; readonly id: string; readonly children: ReactNode }): ReactElement | null {
  return on ? <Slot id={id}>{children}</Slot> : null;
}

// UI-HUD-001 世界 HUD 的布局骨架。未实现的系统入口（背包、聊天等）不显示。
export default function Hud({ read, subscribe, map, renderIcon, onCycleTarget, onCast, onAimPreview, onRespawn, onRetryNet, onBackToLogin, telemetry, now, questTracker, visibleElements, mapMarks, recall, onRecall, onOpenMap, onOpenSettings, onOpenMenu, loot }: HudProps): ReactElement {
  const view = useHudView(read, config.pollMs, subscribe);
  useHudTelemetry(telemetry, now, view);
  const reason = cycleReason(view);
  const shows = (el: HudElement): boolean => hudShows(visibleElements, el);
  return (
    <div className="hud" data-viewport="hud-pc" data-testid="hud" role="group" aria-label={th("loc.ui.hud.label")}>
      <Gate on={shows("self")} id="self">
        <SelfFrame view={view} icon={renderIcon} />
      </Gate>
      <Gate on={shows("safe-zone") && view.self?.inSafeZone === true} id="safe-zone">
        <div className="hud-safe" data-testid="hud-safe-zone">
          <span className="hud-safe__icon">{renderIcon(HUD_ICONS.safeZone, th("loc.ui.hud.safe_zone"))}</span>
          <span>{th("loc.ui.hud.safe_zone")}</span>
        </div>
      </Gate>
      <Gate on={shows("self-status") && view.self !== null && view.self.statuses.length > 0} id="self-status">
        <StatusIcons statuses={view.self?.statuses ?? []} icon={renderIcon} />
      </Gate>
      <Gate on={shows("quest-tracker") && questTracker !== undefined} id="quest-tracker">
        {questTracker !== undefined ? <QuestTracker {...questTracker} /> : null}
      </Gate>
      <Gate on={shows("target")} id="target">
        <TargetFrame target={view.target} icon={renderIcon} />
      </Gate>
      <Gate on={shows("target-cycle")} id="target-cycle">
        <ReasonButton label={th("loc.ui.hud.target.cycle")} icon={<CycleIcon />} onPress={onCycleTarget} {...(reason !== undefined ? { disabledReason: reason } : {})} />
      </Gate>
      <Gate on={shows("minimap")} id="minimap">
        <MapOpener onOpen={onOpenMap}>
          <MiniMap shape={map} self={view.selfPos} facingMdeg={view.selfFacingMdeg} dots={view.dots} {...(mapMarks !== undefined ? { marks: mapMarks } : {})} />
        </MapOpener>
      </Gate>
      {onRecall !== undefined ? (
        <Gate on={shows("recall")} id="recall">
          <ReasonButton label={th("loc.ui.hud.recall.button", { key: config.keyLabels.recall })} icon={<RecallIcon />} onPress={onRecall} />
        </Gate>
      ) : null}
      {onOpenMenu !== undefined ? (
        <Slot id="system-menu">
          <ReasonButton label={th("loc.ui.hud.menu.open")} icon={<MenuIcon />} onPress={onOpenMenu} />
        </Slot>
      ) : null}
      <Gate on={shows("settings")} id="settings">
        <SettingsButton onOpen={onOpenSettings} />
      </Gate>
      {shows("skill-basic") || shows("skills") ? (
        <SkillBar bar={view.skillBar} phase={view.phase} net={view.net} alive={view.self?.alive ?? true} icon={renderIcon} onCast={onCast} onAim={onAimPreview} show={{ basic: shows("skill-basic"), skills: shows("skills") }} />
      ) : null}
      {recall !== undefined && recall !== null ? (
        <Slot id="recall-bar">
          <RecallBar recall={recall} now={now} />
        </Slot>
      ) : null}
      {loot !== undefined && loot !== null && shows("loot") ? (
        // 格子本身放行指针（列表短时空出来的部分照常点地），列表贴底向上长，列表自身拦住指针。
        <Slot id="loot-list" active={false}>
          <div className="hud-loot-dock">
            <LootList {...loot} now={now} />
          </div>
        </Slot>
      ) : null}
      <Gate on={shows("net")} id="net">
        <NetBadge level={view.net} link={view.link} />
      </Gate>
      {view.link.lost !== null ? (
        <LostDialog lost={view.link.lost} onBackToLogin={onBackToLogin} />
      ) : (
        <>
          {view.net === "reconnecting" || view.net === "down" ? (
            <Slot id="net-banner">
              <NetBanner level={view.net} link={view.link} onRetry={onRetryNet} />
            </Slot>
          ) : null}
          {view.death !== null ? <DeathPanel death={view.death} net={view.net} icon={renderIcon} onRespawn={onRespawn} /> : null}
        </>
      )}
    </div>
  );
}
