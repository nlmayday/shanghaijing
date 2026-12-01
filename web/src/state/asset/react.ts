// 面板用的资产命令 hook（P2-C01）：订阅资产会话，把命令表映射成 Button / ConfirmDialog 的属性。
// 用法：const cmd = useAssetCommand(session, spec); <Button label=… {...cmd.button} onPress={cmd.submit} />
import { useCallback, useSyncExternalStore } from "react";
import type { AssetCommandSpec } from "./command";
import { buttonStateOf, commandControl, dialogStateOf, type ButtonStateProps, type CommandControl, type DialogStateProps } from "./control";
import type { AssetSession } from "./session";
import type { AssetSnapshot } from "./table";

export interface AssetCommandHandle {
  readonly control: CommandControl;
  readonly button: ButtonStateProps;
  readonly dialog: DialogStateProps;
  /** 提交（控件的 onPress / onConfirm）。控件自己生成的请求 ID 不用：request_id 由命令表管理。 */
  readonly submit: () => void;
  /** 结果未知时手动再查一次。 */
  readonly query: () => void;
  /** 收起结果，按钮回到可执行。 */
  readonly dismiss: () => void;
}

export function useAssetSnapshot(session: AssetSession): AssetSnapshot {
  return useSyncExternalStore(session.subscribe, session.get);
}

export function useAssetCommand(session: AssetSession, spec: AssetCommandSpec): AssetCommandHandle {
  const snapshot = useAssetSnapshot(session);
  const control = commandControl(snapshot, spec);
  const submit = useCallback(() => void session.submit(spec), [session, spec]);
  const query = useCallback(() => session.query(spec.key), [session, spec.key]);
  const dismiss = useCallback(() => session.dismiss(spec.key), [session, spec.key]);
  return { control, button: buttonStateOf(control), dialog: dialogStateOf(control), submit, query, dismiss };
}
