// 删除角色确认的外壳（P2-B16 客户端，UI-ROLE-003）：先读服务端的删除说明，读取中显示加载、失败显示错误与重试，
// 读到后交给 RoleDeleteDialog（输入角色名与密码）。取消在任何阶段都可用。
import type { ReactElement } from "react";
import { trd } from "../../../i18n/role-delete";
import { ConfirmDialog, StateView } from "../../../ui";
import { RoleDeleteDialog } from "./RoleDeleteDialog";
import { ROLE_DELETE_SCREEN, type RoleCommand, type RoleDeleteView } from "./role-delete-model";

export type DeleteDialogPhase =
  | { readonly phase: "loading" }
  | { readonly phase: "error"; readonly errorText: string }
  | { readonly phase: "ready"; readonly view: RoleDeleteView };

export interface RoleDeleteHostProps {
  readonly dialog: DeleteDialogPhase;
  readonly command: RoleCommand;
  readonly onRetry: () => void;
  readonly onConfirm: (characterId: string, requestId: string, password: string) => void;
  readonly onCancel: () => void;
}

export function RoleDeleteHost({ dialog, command, onRetry, onConfirm, onCancel }: RoleDeleteHostProps): ReactElement {
  if (dialog.phase === "ready") {
    return <RoleDeleteDialog view={dialog.view} command={command} inline={false} onConfirm={onConfirm} onCancel={onCancel} />;
  }
  const title = trd("loc.ui.role_del.title");
  const common = { title, danger: false, inline: false, onCancel, children: <StateView state={{ view: "loading" }} /> } as const;
  return (
    <div className="role-del-host" data-screen={ROLE_DELETE_SCREEN}>
      {dialog.phase === "loading" ? (
        <ConfirmDialog {...common} state="disabled" disabledReason={trd("loc.ui.role_del.loading_view")} confirmLabel={trd("loc.ui.role_del.ok")} onConfirm={onRetry} />
      ) : (
        <ConfirmDialog {...common} state="error" errorText={dialog.errorText} confirmLabel={trd("loc.ui.role_del.retry")} onConfirm={onRetry} />
      )}
    </div>
  );
}
