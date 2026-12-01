import type { ReactNode } from "react";
import { rid, type ResourceId } from "../../assets/manifest";
import type { ConnectionState } from "../../net/connection";
import { t } from "../../i18n";
import { th } from "../../i18n/hud";
import { createCharacterSample, rosterSample, takeoverSample } from "./gallery-roster-samples";
import { deathSample, hudSample, netStatusSample, skillBarSample } from "./gallery-hud-samples";
import { combatFxSample } from "./gallery-fx-samples";
import { tooltipSample, windowSample } from "./gallery-interaction-samples";
import { bagSample, characterSample } from "./gallery-panel-samples";
import { tb } from "../../i18n/bag";
import { tc } from "../../i18n/character";
import { loginSample, startupSample, textFieldSample } from "./gallery-account-samples";
import { Button, ConfirmDialog, ItemSlot, Panel, ProgressBar, Tabs, Toast, ToastRegion } from "../../ui";

// 样张页的样本：每个控件五种状态各一个。新控件先加到这里（AGENTS.md §7）。

export const BUTTON_STATES = ["idle", "pending", "success", "error", "disabled"] as const;
export const VIEW_STATES = ["loading", "empty", "ready", "error", "disabled"] as const;

export type SampleState = (typeof BUTTON_STATES)[number] | (typeof VIEW_STATES)[number];

export interface GalleryControl {
  readonly id: "button" | "panel" | "item-slot" | "toast" | "confirm" | "tabs" | "progress" | "text-field" | "startup-check" | "login" | "roster" | "create-character" | "takeover" | "hud" | "death" | "net-status" | "skill-bar" | "combat-fx" | "tooltip" | "window" | "bag" | "character";
  readonly title: string;
  readonly states: readonly SampleState[];
  readonly render: (state: SampleState) => ReactNode;
}

const noop = (): void => undefined;
const sword = () => ({ name: t("loc.ui.gallery.sample.sword"), quality: "bao" as const, count: 1, bound: true });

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

function slotSample(state: SampleState): ReactNode {
  switch (state) {
    case "loading":
    case "empty":
      return <ItemSlot view={state} />;
    case "error":
      return <ItemSlot view="error" />;
    case "disabled":
      return <ItemSlot view="disabled" disabledReason={t("loc.ui.gallery.sample.listed")} item={{ ...sword(), locked: true }} />;
    default:
      return (
        <span className="gallery-row">
          {(["fan", "ling", "bao", "xian", "shen"] as const).map((q) => (
            <ItemSlot key={q} view="ready" item={{ name: t("loc.ui.gallery.sample.sword"), quality: q, count: 3 }} />
          ))}
          <ItemSlot view="ready" item={sword()} />
        </span>
      );
  }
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

function confirmSample(state: SampleState): ReactNode {
  const base = {
    title: t("loc.ui.gallery.sample.confirm_title"),
    inline: true,
    onConfirm: noop,
    onCancel: noop,
    danger: true,
  };
  const body = <p>{t("loc.ui.gallery.sample.confirm_body")}</p>;
  const ack = [t("loc.ui.gallery.sample.confirm_ack")];
  switch (state) {
    case "loading":
      return <ConfirmDialog {...base} state="pending">{body}</ConfirmDialog>;
    case "empty":
      return <ConfirmDialog {...base} danger={false} state="idle">{<p>{t("loc.ui.gallery.sample.confirm_empty")}</p>}</ConfirmDialog>;
    case "error":
      return <ConfirmDialog {...base} state="error" errorText={t("loc.ui.gallery.sample.confirm_error")}>{body}</ConfirmDialog>;
    case "disabled":
      return <ConfirmDialog {...base} state="disabled" disabledReason={t("loc.ui.gallery.sample.confirm_locked")}>{body}</ConfirmDialog>;
    default:
      return (
        <ConfirmDialog {...base} state="idle" acknowledgements={ack} confirmPhrase={t("loc.ui.gallery.sample.sword")}>
          {body}
        </ConfirmDialog>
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
  { id: "tooltip", title: t("loc.ui.gallery.control.tooltip"), states: VIEW_STATES, render: tooltipSample },
  { id: "window", title: t("loc.ui.gallery.control.window"), states: VIEW_STATES, render: windowSample },
  { id: "toast", title: t("loc.ui.gallery.control.toast"), states: VIEW_STATES, render: toastSample },
  { id: "confirm", title: t("loc.ui.gallery.control.confirm"), states: VIEW_STATES, render: confirmSample },
  { id: "tabs", title: t("loc.ui.gallery.control.tabs"), states: VIEW_STATES, render: tabsSample },
  { id: "progress", title: t("loc.ui.gallery.control.progress"), states: VIEW_STATES, render: progressSample },
  { id: "text-field", title: t("loc.ui.gallery.control.text_field"), states: VIEW_STATES, render: textFieldSample },
  { id: "startup-check", title: t("loc.ui.gallery.control.startup_check"), states: VIEW_STATES, render: startupSample },
  { id: "login", title: t("loc.ui.gallery.control.login"), states: VIEW_STATES, render: loginSample },
  { id: "roster", title: t("loc.ui.gallery.control.roster"), states: VIEW_STATES, render: rosterSample },
  { id: "create-character", title: t("loc.ui.gallery.control.create_character"), states: VIEW_STATES, render: createCharacterSample },
  { id: "takeover", title: t("loc.ui.gallery.control.takeover"), states: VIEW_STATES, render: takeoverSample },
  { id: "hud", title: th("loc.ui.hud.gallery_title"), states: VIEW_STATES, render: hudSample },
  { id: "death", title: th("loc.ui.hud.gallery_death_title"), states: BUTTON_STATES, render: deathSample },
  { id: "net-status", title: th("loc.ui.hud.gallery_net_title"), states: VIEW_STATES, render: netStatusSample },
  { id: "skill-bar", title: th("loc.ui.hud.skill.gallery_title"), states: VIEW_STATES, render: skillBarSample },
  { id: "combat-fx", title: th("loc.ui.hud.fx.gallery_title"), states: VIEW_STATES, render: combatFxSample },
  { id: "bag", title: tb("loc.ui.bag.gallery_title"), states: VIEW_STATES, render: bagSample },
  { id: "character", title: tc("loc.ui.char.gallery_title"), states: VIEW_STATES, render: characterSample },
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
