// 游戏页里的设置窗口（P2-C11 世界接线，懒加载分包）。设备项写设备存储，世界层订阅它即时生效；
// 账号设置合同落地前，账号项暂存本地（local 模式，行上标“同步即将开放”），合同落地后换成服务端视图与提交命令。
import { useSyncExternalStore, type ReactElement } from "react";
import type { WindowProps } from "../../../ui";
import type { AccountSettingsStore } from "./server-account-settings";
import type { DeviceSettingsStore } from "./settings-store";
import { SettingsWindow } from "./SettingsWindow";
import type { KeymapStore } from "../../keymap/keymap-store";
import type { TutorialHelpEntry } from "../tutorial/tutorial-model";
import type { TutorialHelpProps } from "../tutorial/TutorialHelp";
import { tt } from "../../../i18n/tutorial";

/** 帮助页要的教学列表（世界页的教学命令，P2-B15；字段与 world/tutorial-commands 的状态一致）。 */
export interface TutorialHelpSnapshot {
  readonly help: { readonly phase: "idle" | "loading" | "ready" | "error"; readonly entries: readonly TutorialHelpEntry[] };
  readonly replayingId: string | null;
}

export interface TutorialHelpSource {
  get(): TutorialHelpSnapshot;
  subscribe(listener: () => void): () => void;
  requestHelp(): void;
  replay(flowId: string): void;
}

export interface GameSettingsWindowProps {
  readonly device: DeviceSettingsStore;
  /** 账号项：服务端同步（createServerAccountSettings，带 pending）或本地暂存。 */
  readonly account: AccountSettingsStore;
  /** 改键（UI-SET-002，本机存）；不给时快捷键列表只读。 */
  readonly keymap?: KeymapStore;
  /** 教学列表与重看；不给时帮助页显示空列表。 */
  readonly tutorial?: TutorialHelpSource;
  readonly initial: WindowProps["initial"];
  readonly onClose: () => void;
  /** 进入 HUD 布局编辑（UI-SET-002）。 */
  readonly onEditHudLayout?: () => void;
}

const NO_PENDING: readonly string[] = [];
const noPending = (): readonly string[] => NO_PENDING;
const noop = (): void => undefined;

const EMPTY_HELP: TutorialHelpSnapshot = { help: { phase: "ready", entries: [] }, replayingId: null };
const NO_HELP: TutorialHelpSource = { get: () => EMPTY_HELP, subscribe: () => noop, requestHelp: noop, replay: noop };

function helpPropsOf(snap: TutorialHelpSnapshot, source: TutorialHelpSource): TutorialHelpProps {
  const common = { entries: snap.help.entries, replayingId: snap.replayingId, onReplay: (flowId: string) => source.replay(flowId) };
  switch (snap.help.phase) {
    case "ready":
      return { ...common, view: "ready" };
    case "error":
      return { ...common, view: "error", errorText: tt("loc.ui.tutorial.help.load_failed"), onRetry: () => source.requestHelp() };
    default:
      return { ...common, view: "loading" };
  }
}

export default function GameSettingsWindow({ device, account, keymap, tutorial = NO_HELP, initial, onClose, onEditHudLayout }: GameSettingsWindowProps): ReactElement {
  const values = useSyncExternalStore(account.subscribe, account.get);
  const pending = useSyncExternalStore(account.subscribe, account.pending ?? noPending);
  const help = useSyncExternalStore(tutorial.subscribe, tutorial.get);
  return (
    <SettingsWindow
      accountMode={account.pending === undefined ? "local" : "server"}
      phase="ready"
      account={values}
      accountPending={pending}
      device={device}
      {...(keymap === undefined ? {} : { keymap })}
      help={helpPropsOf(help, tutorial)}
      onHelpOpened={() => tutorial.requestHelp()}
      initial={initial}
      onClose={onClose}
      {...(onEditHudLayout === undefined ? {} : { onEditHudLayout })}
      onAccountChange={account.set}
      onAccountReset={account.reset}
    />
  );
}
