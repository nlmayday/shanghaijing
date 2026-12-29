// 设置窗口外壳（P2-C11；04_ux/02 §4.9 UI-SET-001；02_requirements/15 §12；04_ux/01 §9）。
// 画面、音频、操作、镜头四个分类加“帮助”（教学重看列表，P2-C09 的 TutorialHelp）；社交、通知在后续阶段，不渲染。
// 账号同步的项只读服务端视图、改动只报告意图（onAccountChange / onAccountReset）；仅本设备的项写本地存储（settings-store）。
// 账号设置的视图与提交命令在合同落地后接入；之前游戏页用 local 模式（GameSettingsWindow），账号项暂存本地。
import type { KeymapStore } from "../../keymap/keymap-store";
import { AccessPreview } from "./AccessPreview";
import { useRef, useState, useSyncExternalStore, type ReactElement } from "react";
import { tset } from "../../../i18n/settings";
import { Button, Tabs, Window, type WindowProps } from "../../../ui";
import { TutorialHelp, type TutorialHelpProps } from "../tutorial/TutorialHelp";
import { liveWindowHeight, WINDOW_SIZE } from "../window-layout";
import { SETTING_DEFS, SETTINGS_SCREEN, SETTINGS_TABS, resetPlan, valueOf, type SettingCategory, type SettingDef, type SettingValue, type SettingValues, type SettingsTab } from "./settings-model";
import type { DeviceSettingsStore } from "./settings-store";
import { SettingRow, type AccountMode } from "./SettingRow";
import { SettingsReset } from "./SettingsReset";
import { HotkeyList } from "./HotkeyList";
import { useMoreBelow } from "../../../ui/more-below";
import "./settings.css";

const SIZE = WINDOW_SIZE.settings;
const STATUS_MIN_HEIGHT_U = 200;

export interface SettingsWindowProps {
  /**
   * 账号项的来源（P2-C11 世界接线）：server（默认）显示服务端视图、标“账号同步”；
   * local 是账号设置合同落地前的过渡：调用方把账号项存本地、照常给 account 与回调，行上标“同步即将开放”。
   */
  readonly accountMode?: AccountMode;
  /** 改键（UI-SET-002，本机存）；不给时操作页的快捷键列表只读。 */
  readonly keymap?: KeymapStore;
  readonly phase: "loading" | "ready" | "error" | "disabled";
  /** 账号同步项的服务端值；还没取到为空（账号项禁用并说明，设备项照常可改）。 */
  readonly account: SettingValues | null;
  /** 已提交、等服务端回执的账号项 ID。 */
  readonly accountPending: readonly string[];
  /** 上一次账号设置提交失败的原因（服务端错误码对应的文案）。 */
  readonly accountError?: string;
  readonly device: DeviceSettingsStore;
  /** 帮助一栏：教学重看列表。 */
  readonly help: TutorialHelpProps;
  /** 切到“帮助”页时报告（游戏页据此向服务端要教学列表，P2-B15）。 */
  readonly onHelpOpened?: () => void;
  readonly errorText?: string;
  readonly disabledReason?: string;
  readonly onRetry?: () => void;
  readonly initial: WindowProps["initial"];
  readonly inline?: boolean;
  readonly initialTab?: SettingsTab;
  /** 进入 HUD 布局编辑（UI-SET-002，只存本机）；游戏页才给，样张页与登录前没有入口。 */
  readonly onEditHudLayout?: () => void;
  readonly onClose: () => void;
  /** 改了一项账号同步设置：只报告意图，值以服务端下发为准。 */
  readonly onAccountChange: (id: string, value: SettingValue) => void;
  /** 恢复默认里的账号同步项：只报告意图。 */
  readonly onAccountReset: (ids: readonly string[]) => void;
}

export function SettingsWindow(props: SettingsWindowProps): ReactElement {
  const base = { title: tset("loc.ui.settings.title"), initial: props.initial, widthU: SIZE.w, inline: props.inline ?? false, onClose: props.onClose } as const;
  // 高度不超过当前视口里技能栏上方的空间（1280×720 下矮于规格，内容在窗口里滚动；总指挥 2026-12-28）。
  const height = liveWindowHeight("settings", props.inline ?? false);
  const common = { ...base, minHeightU: STATUS_MIN_HEIGHT_U, maxHeightU: height } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  if (props.phase === "disabled") return <Window {...common} view="disabled" disabledReason={props.disabledReason ?? ""} />;
  if (props.phase === "loading") return <Window {...common} view="loading" />;
  return (
    <Window {...base} heightU={height} view="ready">
      <SettingsBody {...props} />
    </Window>
  );
}

function SettingsBody(props: SettingsWindowProps): ReactElement {
  const [tab, setTab] = useState<SettingsTab>(props.initialTab ?? "graphics");
  const [resetting, setResetting] = useState<SettingCategory | null>(null);
  const tabs = SETTINGS_TABS.map((id) => ({ id, label: tset(`loc.ui.settings.tab.${id}`) }));
  const change = (id: string): void => {
    const next = SETTINGS_TABS.find((x) => x === id) ?? "graphics";
    if (next === "help" && tab !== "help") props.onHelpOpened?.();
    setTab(next);
  };
  const confirmReset = (category: SettingCategory): void => {
    const plan = resetPlan(category);
    props.device.reset(plan.device.map((d) => d.id));
    if (plan.account.length > 0) props.onAccountReset(plan.account.map((d) => d.id));
    setResetting(null);
  };
  return (
    <div className="settings" data-screen={SETTINGS_SCREEN}>
      <Tabs view="ready" variant="window" tabs={tabs} activeId={tab} onChange={change}>
        <div className="settings__page">{tab === "help" ? <TutorialHelp {...props.help} /> : <CategoryPage {...props} category={tab} onReset={() => setResetting(tab)} />}</div>
      </Tabs>
      {resetting === null ? null : <SettingsReset category={resetting} inline={props.inline ?? false} accountMode={props.accountMode ?? "server"} onConfirm={() => confirmReset(resetting)} onCancel={() => setResetting(null)} />}
    </div>
  );
}

type CategoryProps = SettingsWindowProps & { readonly category: SettingCategory; readonly onReset: () => void };

function CategoryPage(props: CategoryProps): ReactElement {
  const device = useSyncExternalStore(props.device.subscribe, props.device.get);
  const mode = props.accountMode ?? "server";
  const defs = SETTING_DEFS.filter((d) => d.category === props.category);
  const rowOf = (def: SettingDef): ReactElement => {
    const isAccount = def.scope === "account";
    const value = valueOf(def, isAccount ? props.account?.[def.id] : device[def.id]);
    const disabledReason = isAccount && props.account === null ? tset("loc.ui.settings.account_unavailable") : null;
    const onChange = (v: SettingValue): void => (isAccount ? props.onAccountChange(def.id, v) : props.device.set(def.id, v));
    return <SettingRow key={def.id} def={def} accountMode={mode} value={value} disabledReason={disabledReason} syncing={isAccount && props.accountPending.includes(def.id)} onChange={onChange} />;
  };
  const hasAccount = defs.some((d) => d.scope === "account");
  const scroll = useRef<HTMLDivElement>(null);
  const more = useMoreBelow(scroll);
  return (
    <div className="settings__category">
      {props.category === "graphics" ? <p className="settings__protected">{tset("loc.ui.settings.protected")}</p> : null}
      {props.category === "access" ? <p className="settings__protected">{tset("loc.ui.settings.access_protected")}</p> : null}
      {hasAccount && props.accountError !== undefined ? (
        <p className="settings__error" role="alert">
          {tset("loc.ui.settings.account_error", { reason: props.accountError })}
        </p>
      ) : null}
      <div ref={scroll} className="settings__scroll" data-overflow={more ? true : undefined}>
        <ul className="settings__list">{defs.map(rowOf)}</ul>
        {props.category === "controls" ? <HotkeyList {...(props.keymap === undefined ? {} : { keymap: props.keymap })} /> : null}
        {props.category === "controls" && props.onEditHudLayout !== undefined ? <HudLayoutEntry onEdit={props.onEditHudLayout} /> : null}
        {props.category === "access" ? <AccessPreview /> : null}
      </div>
      <div className="settings__foot">
        <p className="settings__legend">{tset(mode === "local" ? "loc.ui.settings.scope_legend_local" : "loc.ui.settings.scope_legend")}</p>
        {/* 本地动作（只打开确认框），不是服务器按钮，用通用按钮的样式。 */}
        <button type="button" className="ui-button ui-button--secondary settings__reset" onClick={props.onReset}>
          {tset("loc.ui.settings.reset")}
        </button>
      </div>
    </div>
  );
}

/** HUD 布局编辑入口：本地动作（关设置窗、进编辑模式），用通用按钮的本地模式。 */
function HudLayoutEntry({ onEdit }: { readonly onEdit: () => void }): ReactElement {
  return (
    <div className="settings__hud-layout" data-testid="settings-hud-layout">
      <Button label={tset("loc.ui.settings.hud_layout.edit")} state="idle" local variant="secondary" size="small" onPress={onEdit} />
      <p className="settings__legend">{tset("loc.ui.settings.hud_layout.sync_off")}</p>
    </div>
  );
}
