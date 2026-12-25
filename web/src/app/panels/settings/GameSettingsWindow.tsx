// 游戏页里的设置窗口（P2-C11 世界接线，懒加载分包）。设备项写设备存储，世界层订阅它即时生效；
// 账号设置合同落地前，账号项暂存本地（local 模式，行上标“同步即将开放”），合同落地后换成服务端视图与提交命令。
import { useSyncExternalStore, type ReactElement } from "react";
import type { WindowProps } from "../../../ui";
import type { DeviceSettingsStore } from "./settings-store";
import { SettingsWindow } from "./SettingsWindow";
import type { KeymapStore } from "../../keymap/keymap-store";

export interface GameSettingsWindowProps {
  readonly device: DeviceSettingsStore;
  /** 账号项的本地暂存（createLocalAccountSettingsStore）。 */
  readonly accountLocal: DeviceSettingsStore;
  /** 改键（UI-SET-002，本机存）；不给时快捷键列表只读。 */
  readonly keymap?: KeymapStore;
  readonly initial: WindowProps["initial"];
  readonly onClose: () => void;
}

const NO_PENDING: readonly string[] = [];
const noop = (): void => undefined;

export default function GameSettingsWindow({ device, accountLocal, keymap, initial, onClose }: GameSettingsWindowProps): ReactElement {
  const account = useSyncExternalStore(accountLocal.subscribe, accountLocal.get);
  return (
    <SettingsWindow
      accountMode="local"
      phase="ready"
      account={account}
      accountPending={NO_PENDING}
      device={device}
      {...(keymap === undefined ? {} : { keymap })}
      help={{ view: "ready", entries: [], onReplay: noop }}
      initial={initial}
      onClose={onClose}
      onAccountChange={accountLocal.set}
      onAccountReset={accountLocal.reset}
    />
  );
}
