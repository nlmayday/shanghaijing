import type { ReactNode } from "react";
import { rid, type ResourceId } from "../../assets/manifest";
import type { ConnectionState } from "../../net/connection";
import { t } from "../../i18n";
import { th } from "../../i18n/hud";
import { createCharacterSample, rosterSample, takeoverSample } from "./gallery-roster-samples";
import { dangerSample, deathSample, hudSample, netStatusSample, skillBarSample, skillTipSample } from "./gallery-hud-samples";
import { combatFxSample } from "./gallery-fx-samples";
import { arcSample, chatSample, expSample, mapFrameSample, systemSample } from "./gallery-hud-pc-samples";
import { contextMenuSample, tooltipSample, windowSample } from "./gallery-interaction-samples";
import { bagSample, characterSample } from "./gallery-panel-samples";
import { tb } from "../../i18n/bag";
import { tc } from "../../i18n/character";
import { tw } from "../../i18n/warehouse";
import { accountWarehouseSample, warehouseSample } from "./gallery-warehouse-samples";
import { tr } from "../../i18n/realm-panel";
import { artsSample, realmSample } from "./gallery-realm-samples";
import { tsp } from "../../i18n/shop";
import { shopBuybackSample, shopSample, shopSellSample } from "./gallery-shop-samples";
import { tq } from "../../i18n/quest";
import { dialogueSample, questSample, questTrackerSample } from "./gallery-quest-samples";
import { tt } from "../../i18n/tutorial";
import { tutorialHelpSample, tutorialSample } from "./gallery-tutorial-samples";
import { tm } from "../../i18n/map";
import { mapRegionSample, mapSample, recallSample, teleportListSample, teleportSample } from "./gallery-map-samples";
import { roleDeleteGalleryTitle, roleDeleteSample, roleRecycleGalleryTitle, roleRecycleSample, settingsGalleryTitle, settingsSample } from "./gallery-settings-samples";
import { tl } from "../../i18n/loot";
import { lootSample } from "./gallery-loot-samples";
import { tn } from "../../i18n/npc-menu";
import { npcMenuSample } from "./gallery-npc-samples";
import { announcementSample, checkboxSample, loginSample, serverPickerSample, startupSample, textFieldSample } from "./gallery-account-samples";
import { compareSample, confirmSample, itemTooltipSample, quantitySample, slotSample, stackTooltipSample, virtualListSample } from "./gallery-item-samples";
import { Button, Panel, ProgressBar, Tabs, Toast, ToastRegion, Unopened } from "../../ui";

// 样张页的样本：每个控件五种状态各一个。新控件先加到这里（AGENTS.md §7）。

export const BUTTON_STATES = ["idle", "pending", "success", "error", "disabled"] as const;
export const VIEW_STATES = ["loading", "empty", "ready", "error", "disabled"] as const;

export type SampleState = (typeof BUTTON_STATES)[number] | (typeof VIEW_STATES)[number];

export interface GalleryControl {
  readonly id: "button" | "panel" | "item-slot" | "toast" | "confirm" | "tabs" | "progress" | "text-field" | "startup-check" | "login" | "checkbox" | "server-picker" | "announcement" | "roster" | "create-character" | "takeover" | "hud" | "hud-arc" | "hud-chat" | "hud-exp" | "hud-map" | "hud-system" | "danger" | "death" | "net-status" | "skill-bar" | "skill-tip" | "combat-fx" | "tooltip" | "window" | "bag" | "character" | "item-tooltip" | "stack-tooltip" | "compare" | "quantity" | "context-menu" | "virtual-list" | "warehouse" | "warehouse-account" | "realm" | "arts" | "shop" | "shop-sell" | "shop-buyback" | "quest" | "quest-tracker" | "dialogue" | "tutorial" | "tutorial-help" | "map" | "map-region" | "teleport" | "teleport-list" | "recall" | "settings" | "role-delete" | "role-recycle" | "loot" | "npc-menu" | "unopened";
  readonly title: string;
  readonly states: readonly SampleState[];
  readonly render: (state: SampleState) => ReactNode;
}

const noop = (): void => undefined;

function buttonSample(state: SampleState): ReactNode {
  const label = t("loc.ui.gallery.sample.buy");
  if (state === "error") return <Button label={label} state="error" errorText={t("loc.ui.gallery.sample.timeout")} onPress={noop} />;
  if (state === "disabled") return <Button label={label} state="disabled" disabledReason={t("loc.ui.gallery.sample.no_stone")} onPress={noop} />;
  if (state === "pending" || state === "success" || state === "idle") return <Button label={label} state={state} onPress={noop} />;
  return null;
}

function panelSample(state: SampleState): ReactNode {
  const title = t("loc.ui.gallery.sample.bag");
  switch (state) {
    case "loading":
      return <Panel title={title} view="loading" onClose={noop} />;
    case "empty":
      return <Panel title={title} view="empty" emptyText={t("loc.ui.gallery.sample.bag_empty")} onClose={noop} />;
    case "error":
      return <Panel title={title} view="error" errorText={t("loc.ui.gallery.sample.load_failed")} onRetry={noop} onClose={noop} />;
    case "disabled":
      return <Panel title={title} view="disabled" disabledReason={t("loc.ui.gallery.sample.in_combat")} onClose={noop} />;
    default:
      return (
        <Panel title={title} view="ready" onClose={noop}>
          <p>{t("loc.ui.gallery.sample.bag_content")}</p>
        </Panel>
      );
  }
}

function unopenedSample(): ReactNode {
  return (
    <span className="gallery-col">
      <Unopened />
      <Unopened text={th("loc.ui.hud.chat.input_unopened")} />
    </span>
  );
}

function toastSample(state: SampleState): ReactNode {
  switch (state) {
    case "loading":
      return <Toast kind="pending" text={t("loc.ui.gallery.sample.timeout")} />;
    case "empty":
      return (
        <span className="gallery-col">
          <ToastRegion toasts={[]} />
          <small>{t("loc.ui.gallery.sample.toast_empty")}</small>
        </span>
      );
    case "error":
      return <Toast kind="error" text={t("loc.ui.gallery.sample.toast_error")} />;
    case "disabled":
      return (
        <Toast
          kind="warn"
          text={t("loc.ui.gallery.sample.toast_info")}
          action={{ label: t("loc.ui.gallery.sample.view"), onPress: noop, disabledReason: t("loc.ui.gallery.sample.in_combat") }}
        />
      );
    default:
      return (
        <span className="gallery-col">
          <Toast kind="info" text={t("loc.ui.gallery.sample.toast_info")} action={{ label: t("loc.ui.gallery.sample.view"), onPress: noop }} />
          <Toast kind="success" text={t("loc.ui.gallery.sample.toast_info")} />
        </span>
      );
  }
}

function tabsSample(state: SampleState): ReactNode {
  const tabs = [
    { id: "gear", label: t("loc.ui.gallery.sample.tab_gear") },
    { id: "soul", label: t("loc.ui.gallery.sample.tab_soul"), disabledReason: t("loc.ui.gallery.sample.tab_locked") },
  ];
  const common = { tabs, activeId: "gear", onChange: noop };
  switch (state) {
    case "loading":
      return <Tabs {...common} view="loading" />;
    case "empty":
      return <Tabs {...common} view="empty" emptyText={t("loc.ui.gallery.sample.tab_empty")} />;
    case "error":
      return <Tabs {...common} view="error" errorText={t("loc.ui.gallery.sample.load_failed")} onRetry={noop} />;
    case "disabled":
      return <Tabs {...common} view="disabled" disabledReason={t("loc.ui.gallery.sample.in_combat")} />;
    default:
      return (
        <Tabs {...common} view="ready">
          <p>{t("loc.ui.gallery.sample.bag_content")}</p>
        </Tabs>
      );
  }
}

function progressSample(state: SampleState): ReactNode {
  const label = t("loc.ui.gallery.sample.exp");
  switch (state) {
    case "loading":
      return <ProgressBar label={label} view="loading" />;
    case "empty":
      return <ProgressBar label={label} view="empty" emptyText={t("loc.ui.gallery.sample.exp_empty")} />;
    case "error":
      return <ProgressBar label={label} view="error" errorText={t("loc.ui.gallery.sample.load_failed")} />;
    case "disabled":
      return <ProgressBar label={label} view="disabled" disabledReason={t("loc.ui.gallery.sample.exp_disabled")} />;
    default:
      return <ProgressBar label={label} view="ready" value={1440} max={2400} />;
  }
}

export const GALLERY_CONTROLS: readonly GalleryControl[] = [
  { id: "button", title: t("loc.ui.gallery.control.button"), states: BUTTON_STATES, render: buttonSample },
  { id: "panel", title: t("loc.ui.gallery.control.panel"), states: VIEW_STATES, render: panelSample },
  { id: "item-slot", title: t("loc.ui.gallery.control.item_slot"), states: VIEW_STATES, render: slotSample },
  { id: "item-tooltip", title: t("loc.ui.gallery.control.item_tooltip"), states: VIEW_STATES, render: itemTooltipSample },
  { id: "stack-tooltip", title: t("loc.ui.gallery.control.stack_tooltip"), states: VIEW_STATES, render: stackTooltipSample },
  { id: "compare", title: t("loc.ui.gallery.control.compare"), states: VIEW_STATES, render: compareSample },
  { id: "quantity", title: t("loc.ui.gallery.control.quantity"), states: VIEW_STATES, render: quantitySample },
  { id: "virtual-list", title: t("loc.ui.gallery.control.virtual_list"), states: VIEW_STATES, render: virtualListSample },
  { id: "context-menu", title: tb("loc.ui.bag.sample.menu_label"), states: VIEW_STATES, render: contextMenuSample },
  { id: "tooltip", title: t("loc.ui.gallery.control.tooltip"), states: VIEW_STATES, render: tooltipSample },
  { id: "window", title: t("loc.ui.gallery.control.window"), states: VIEW_STATES, render: windowSample },
  { id: "toast", title: t("loc.ui.gallery.control.toast"), states: VIEW_STATES, render: toastSample },
  // 未开放是静态说明，五态同一个样子（WINDOW_SPEC 第 17 节）：通用说法与带具体说明两种用法。
  { id: "unopened", title: t("loc.ui.gallery.control.unopened"), states: VIEW_STATES, render: unopenedSample },
  { id: "confirm", title: t("loc.ui.gallery.control.confirm"), states: VIEW_STATES, render: confirmSample },
  { id: "tabs", title: t("loc.ui.gallery.control.tabs"), states: VIEW_STATES, render: tabsSample },
  { id: "progress", title: t("loc.ui.gallery.control.progress"), states: VIEW_STATES, render: progressSample },
  { id: "text-field", title: t("loc.ui.gallery.control.text_field"), states: VIEW_STATES, render: textFieldSample },
  { id: "startup-check", title: t("loc.ui.gallery.control.startup_check"), states: VIEW_STATES, render: startupSample },
  { id: "checkbox", title: t("loc.ui.gallery.control.checkbox"), states: VIEW_STATES, render: checkboxSample },
  { id: "server-picker", title: t("loc.ui.gallery.control.server_picker"), states: VIEW_STATES, render: serverPickerSample },
  { id: "announcement", title: t("loc.ui.gallery.control.announcement"), states: VIEW_STATES, render: announcementSample },
  { id: "login", title: t("loc.ui.gallery.control.login"), states: VIEW_STATES, render: loginSample },
  { id: "roster", title: t("loc.ui.gallery.control.roster"), states: VIEW_STATES, render: rosterSample },
  { id: "create-character", title: t("loc.ui.gallery.control.create_character"), states: VIEW_STATES, render: createCharacterSample },
  { id: "role-delete", title: roleDeleteGalleryTitle(), states: VIEW_STATES, render: roleDeleteSample },
  { id: "role-recycle", title: roleRecycleGalleryTitle(), states: VIEW_STATES, render: roleRecycleSample },
  { id: "takeover", title: t("loc.ui.gallery.control.takeover"), states: VIEW_STATES, render: takeoverSample },
  { id: "hud", title: th("loc.ui.hud.gallery_title"), states: VIEW_STATES, render: hudSample },
  { id: "hud-arc", title: th("loc.ui.hud.arc.gallery_title"), states: VIEW_STATES, render: arcSample },
  { id: "hud-chat", title: th("loc.ui.hud.chat.gallery_title"), states: VIEW_STATES, render: chatSample },
  { id: "hud-exp", title: th("loc.ui.hud.exp.gallery_title"), states: VIEW_STATES, render: expSample },
  { id: "hud-map", title: th("loc.ui.hud.map.gallery_title"), states: VIEW_STATES, render: mapFrameSample },
  { id: "hud-system", title: th("loc.ui.hud.system.gallery_title"), states: VIEW_STATES, render: systemSample },
  { id: "danger", title: th("loc.ui.hud.danger.gallery_title"), states: VIEW_STATES, render: dangerSample },
  { id: "death", title: th("loc.ui.hud.gallery_death_title"), states: BUTTON_STATES, render: deathSample },
  { id: "net-status", title: th("loc.ui.hud.gallery_net_title"), states: VIEW_STATES, render: netStatusSample },
  { id: "skill-bar", title: th("loc.ui.hud.skill.gallery_title"), states: VIEW_STATES, render: skillBarSample },
  { id: "skill-tip", title: th("loc.ui.hud.skill.tip.gallery_title"), states: VIEW_STATES, render: skillTipSample },
  { id: "combat-fx", title: th("loc.ui.hud.fx.gallery_title"), states: VIEW_STATES, render: combatFxSample },
  { id: "bag", title: tb("loc.ui.bag.gallery_title"), states: VIEW_STATES, render: bagSample },
  { id: "character", title: tc("loc.ui.char.gallery_title"), states: VIEW_STATES, render: characterSample },
  { id: "warehouse", title: tw("loc.ui.wh.gallery_title.character"), states: VIEW_STATES, render: warehouseSample },
  { id: "warehouse-account", title: tw("loc.ui.wh.gallery_title.account"), states: VIEW_STATES, render: accountWarehouseSample },
  { id: "realm", title: tr("loc.ui.realm.gallery_title.realm"), states: VIEW_STATES, render: realmSample },
  { id: "arts", title: tr("loc.ui.realm.gallery_title.arts"), states: VIEW_STATES, render: artsSample },
  { id: "shop", title: tsp("loc.ui.shop.gallery_title.buy"), states: VIEW_STATES, render: shopSample },
  { id: "shop-sell", title: tsp("loc.ui.shop.gallery_title.sell"), states: VIEW_STATES, render: shopSellSample },
  { id: "shop-buyback", title: tsp("loc.ui.shop.gallery_title.buyback"), states: VIEW_STATES, render: shopBuybackSample },
  { id: "quest", title: tq("loc.ui.quest.gallery_title"), states: VIEW_STATES, render: questSample },
  { id: "quest-tracker", title: th("loc.ui.hud.quest.gallery_title"), states: VIEW_STATES, render: questTrackerSample },
  { id: "dialogue", title: t("loc.ui.gallery.control.dialogue"), states: VIEW_STATES, render: dialogueSample },
  { id: "tutorial", title: tt("loc.ui.tutorial.gallery_title"), states: VIEW_STATES, render: tutorialSample },
  { id: "tutorial-help", title: tt("loc.ui.tutorial.help.gallery_title"), states: VIEW_STATES, render: tutorialHelpSample },
  { id: "map", title: tm("loc.ui.map.gallery_title.world"), states: VIEW_STATES, render: mapSample },
  { id: "map-region", title: tm("loc.ui.map.gallery_title.region"), states: VIEW_STATES, render: mapRegionSample },
  { id: "teleport", title: tm("loc.ui.map.gallery_title.teleport"), states: VIEW_STATES, render: teleportSample },
  { id: "teleport-list", title: tm("loc.ui.map.gallery_title.teleport_list"), states: VIEW_STATES, render: teleportListSample },
  { id: "recall", title: th("loc.ui.hud.recall.gallery_title"), states: VIEW_STATES, render: recallSample },
  { id: "loot", title: tl("loc.ui.loot.gallery_title"), states: VIEW_STATES, render: lootSample },
  { id: "npc-menu", title: tn("loc.ui.npc.gallery_title"), states: VIEW_STATES, render: npcMenuSample },
  { id: "settings", title: settingsGalleryTitle(), states: VIEW_STATES, render: settingsSample },
];

export function stateLabel(state: SampleState): string {
  return t(`loc.ui.gallery.state.${state}`);
}

/** 连接状态样张：状态机的全部状态。 */
export const CONNECTION_SAMPLES: readonly Pick<ConnectionState, "status" | "attempt" | "copyKey">[] = [
  { status: "idle", attempt: 0 },
  { status: "connecting", attempt: 0 },
  { status: "handshaking", attempt: 0 },
  { status: "online", attempt: 0 },
  { status: "reconnecting", attempt: 2 },
  { status: "gave-up", attempt: 6 },
  { status: "upgrade-required", attempt: 0, copyKey: "loc.err.version_incompatible" },
  { status: "closed", attempt: 0 },
];

/** 图标样张：四类资源各若干（ID 取占位图生成器的夹具登记清单），外加一个清单里没有的 ID。 */
export const ICON_SAMPLES: readonly { readonly group: "skill" | "equipment" | "soul" | "item" | "missing"; readonly ids: readonly ResourceId[] }[] = [
  { group: "skill", ids: ["SKL_QMJA1_DEFAULT_ICON_V001", "SKL_QMJS2_DEFAULT_ICON_V001", "SKL_BCDA1_DEFAULT_ICON_V001", "SKL_BCDD2_DEFAULT_ICON_V001"].map(rid) },
  { group: "equipment", ids: ["EQP_EQHSWPNQM_DEFAULT_ICON_V001", "EQP_EQHSWRIST_DEFAULT_ICON_V001"].map(rid) },
  { group: "soul", ids: ["SOL_QIONGQI_DEFAULT_ICON_V001", "SOL_BIFANG_DEFAULT_ICON_V001"].map(rid) },
  {
    group: "item",
    ids: ["EQP_MATREFHS_DEFAULT_ICON_V001", "UI_CURRENCY_SPIRITSTONE_ICON_V001", "UI_CURRENCY_SOULESSENCE_ICON_V001", "UI_CURRENCY_SOULFRAGMENT_ICON_V001"].map(rid),
  },
  { group: "missing", ids: [rid("SKL_NOTREGISTERED_DEFAULT_ICON_V001")] },
];
