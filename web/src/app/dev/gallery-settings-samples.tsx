import type { ReactNode } from "react";
import { tset } from "../../i18n/settings";
import { trd } from "../../i18n/role-delete";
import { t } from "../../i18n";
import type { RosterState } from "../../state/account";
import { RoleDeleteDialog, type RoleDeleteDialogProps } from "../panels/roster/RoleDeleteDialog";
import type { RoleCommand, RoleDeleteView, RoleLifecycle } from "../panels/roster/role-delete-model";
import { RosterScreen, type RosterLifecycle } from "../panels/roster/RosterScreen";
import { character } from "../panels/roster/test-helpers";
import { SETTING_DEFS, type SettingsTab } from "../panels/settings/settings-model";
import { createDeviceSettingsStore } from "../panels/settings/settings-store";
import { createKeymapStore } from "../keymap/keymap-store";
import { SettingsWindow, type SettingsWindowProps } from "../panels/settings/SettingsWindow";
import type { SampleState } from "./gallery-samples";
import { HELP_ENTRIES } from "./gallery-tutorial-samples";

// P2-C11 样张：设置窗口（UI-SET-001）、删除角色确认与回收期（UI-ROLE-003），各五种状态。
// 数据是写死的示例，不连服务端：账号同步项的值、删除阻止原因、删除次数、回收期到期时刻都是示例里的“服务端给的数”。
// 设备项用内存存储（样张不写浏览器本地存储）。

const noop = (): void => undefined;

/** 示例的“现在”：倒计时按它与服务端给的绝对到期时刻算。 */
export const SAMPLE_ROLE_NOW = Date.UTC(2026, 11, 2, 4, 0);
const DAY = 24 * 60 * 60 * 1000;
const sampleNow = (): number => SAMPLE_ROLE_NOW;

const ACCOUNT_VALUES = Object.fromEntries(SETTING_DEFS.filter((d) => d.scope === "account").map((d) => [d.id, d.defaultValue]));

export const settingsSampleProps = (tab: SettingsTab): SettingsWindowProps => ({
  phase: "ready",
  account: ACCOUNT_VALUES,
  accountPending: [],
  device: createDeviceSettingsStore(null),
  keymap: createKeymapStore(null),
  help: { view: "ready", entries: HELP_ENTRIES, onReplay: noop },
  initialTab: tab,
  initial: { x: 0, y: 0 },
  onClose: noop,
  onAccountChange: noop,
  onAccountReset: noop,
});

export function settingsSample(state: SampleState): ReactNode {
  const base = { ...settingsSampleProps("graphics"), inline: true };
  switch (state) {
    case "loading":
      return <SettingsWindow {...base} phase="loading" />;
    case "empty":
      // 账号设置还没取到：操作分类的账号项禁用并说明；帮助一栏没有可重看的教学。
      return <SettingsWindow {...base} account={null} initialTab="controls" help={{ view: "ready", entries: [], onReplay: noop }} />;
    case "error":
      return <SettingsWindow {...base} phase="error" errorText={tset("loc.ui.settings.sample.error")} onRetry={noop} />;
    case "disabled":
      return <SettingsWindow {...base} phase="disabled" disabledReason={tset("loc.ui.settings.sample.disabled")} />;
    default:
      return <SettingsWindow {...base} initialTab="controls" accountPending={["auto_attack"]} accountError={tset("loc.ui.settings.sample.account_error")} />;
  }
}

const DELETE_VIEW: RoleDeleteView = {
  characterId: "c1",
  name: t("loc.ui.gallery.sample.role_a"),
  recycleDays: 7,
  blocks: [],
  quota: { used: 1, limit: 3, windowDays: 30, nextAvailableAtMs: null },
  notes: ["market_escrow", "dividend"],
};

export const roleDeleteSampleProps = (inline: boolean): RoleDeleteDialogProps => ({ view: DELETE_VIEW, command: { state: "idle" }, inline, onConfirm: noop, onCancel: noop });

/** 达到删除次数上限：服务端给出 quota 阻止原因与下一次可删除时刻。 */
export const QUOTA_VIEW: RoleDeleteView = { ...DELETE_VIEW, blocks: ["quota"], quota: { used: 3, limit: 3, windowDays: 30, nextAvailableAtMs: SAMPLE_ROLE_NOW + 12 * DAY }, notes: [] };

export function roleDeleteSample(state: SampleState): ReactNode {
  const base = roleDeleteSampleProps(true);
  switch (state) {
    case "loading":
      return <RoleDeleteDialog {...base} command={{ state: "querying" }} />;
    case "empty":
      // 没有阻止原因、没有要照常结算的事项、本期还没删过角色。
      return <RoleDeleteDialog {...base} view={{ ...DELETE_VIEW, notes: [], quota: { ...DELETE_VIEW.quota, used: 0 } }} />;
    case "error":
      return <RoleDeleteDialog {...base} command={{ state: "error", errorText: trd("loc.ui.role_del.sample.failed") }} />;
    case "disabled":
      return <RoleDeleteDialog {...base} view={QUOTA_VIEW} />;
    default:
      return <RoleDeleteDialog {...base} />;
  }
}

const RECYCLE_ROSTER: Extract<RosterState, { status: "ready" }> = {
  status: "ready",
  slotCount: 4,
  openClassIds: ["qmj"],
  characters: [character({ id: "c1", name: t("loc.ui.gallery.sample.role_a"), login: SAMPLE_ROLE_NOW - DAY }), character({ id: "c2", name: t("loc.ui.gallery.sample.role_b"), node: 2, login: SAMPLE_ROLE_NOW - 3 * DAY })],
};

const PENDING: Extract<RoleLifecycle, { state: "pending_delete" }> = { state: "pending_delete", purgeAtMs: SAMPLE_ROLE_NOW + 6 * DAY + 3 * 60 * 60 * 1000 + 5 * 60 * 1000, restoreBlock: null };

export const recycleLifecycle = (over: { readonly pending?: RoleLifecycle; readonly restoring?: RoleCommand } = {}): RosterLifecycle => ({
  roles: { c1: { state: "active" }, c2: over.pending ?? PENDING },
  restoring: over.restoring === undefined ? {} : { c2: over.restoring },
  now: sampleNow,
  onDelete: noop,
  onRestore: noop,
});

export const RECYCLE_SAMPLE_ROSTER: RosterState = RECYCLE_ROSTER;

export function roleRecycleSample(state: SampleState): ReactNode {
  let lifecycle = recycleLifecycle();
  let roster: RosterState = RECYCLE_ROSTER;
  if (state === "loading") lifecycle = recycleLifecycle({ restoring: { state: "pending" } });
  if (state === "empty") roster = { ...RECYCLE_ROSTER, characters: RECYCLE_ROSTER.characters.slice(1) };
  if (state === "error") lifecycle = recycleLifecycle({ restoring: { state: "error", errorText: trd("loc.ui.role_del.sample.restore_failed") } });
  if (state === "disabled") {
    // 服务端说没有空槽（示例里槽位只有两个、都占着）：恢复禁用并说明。
    lifecycle = recycleLifecycle({ pending: { ...PENDING, restoreBlock: "no_slot" } });
    roster = { ...RECYCLE_ROSTER, slotCount: 2 };
  }
  return (
    <div className="gallery-screen">
      <RosterScreen roster={roster} selectingId={null} enterFailure={null} onEnter={noop} onCreate={noop} onRetry={noop} onLogout={noop} lifecycle={lifecycle} />
    </div>
  );
}

export const settingsGalleryTitle = (): string => tset("loc.ui.settings.gallery_title");
export const roleDeleteGalleryTitle = (): string => trd("loc.ui.role_del.gallery_title.delete");
export const roleRecycleGalleryTitle = (): string => trd("loc.ui.role_del.gallery_title.recycle");
