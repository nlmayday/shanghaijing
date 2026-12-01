// 删除角色确认（P2-C11，UI-ROLE-003；02_requirements/15 §3.3）：输入角色名才能确认，写明回收期、删除次数与照常结算的事项；
// 宗主、个人悬赏、灵脉战名单、删除次数上限等阻止原因全部来自服务端视图，客户端不按次数自行判定。
// 再认证、删除命令（request_id、等待、查询、五种结果）在账号合同落地后接入；决定只交调用方。
import type { ReactElement } from "react";
import { trd } from "../../../i18n/role-delete";
import { ConfirmDialog } from "../../../ui";
import { formatMoment, ROLE_DELETE_SCREEN, type RoleCommand, type RoleDeleteView } from "./role-delete-model";
import "./role-delete.css";

export interface RoleDeleteDialogProps {
  readonly view: RoleDeleteView;
  readonly command: RoleCommand;
  readonly inline: boolean;
  readonly onConfirm: (characterId: string, requestId: string) => void;
  readonly onCancel: () => void;
}

type DialogState =
  | { readonly state: "idle" | "pending" | "querying" | "success" }
  | { readonly state: "error"; readonly errorText: string }
  | { readonly state: "disabled"; readonly disabledReason: string };

function dialogState(view: RoleDeleteView, command: RoleCommand): DialogState {
  if (command.state === "error") return command;
  const first = view.blocks[0];
  if (first !== undefined && command.state === "idle") return { state: "disabled", disabledReason: trd(`loc.ui.role_del.block.${first}`) };
  return { state: command.state };
}

function Body({ view }: { readonly view: RoleDeleteView }): ReactElement {
  const { quota } = view;
  return (
    <div className="role-del">
      <p className="role-del__line">{trd("loc.ui.role_del.quota", { days: quota.windowDays, limit: quota.limit, used: quota.used })}</p>
      {quota.nextAvailableAtMs !== null ? <p className="role-del__line">{trd("loc.ui.role_del.quota_next", { at: formatMoment(quota.nextAvailableAtMs) })}</p> : null}
      {view.blocks.length > 0 ? (
        <div className="role-del__blocks">
          <p className="role-del__line role-del__line--warn">{trd("loc.ui.role_del.blocks")}</p>
          <ul className="role-del__list">
            {view.blocks.map((b) => (
              <li key={b} data-block={b}>
                {trd(`loc.ui.role_del.block.${b}`)}
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      {view.notes.length > 0 ? (
        <ul className="role-del__list">
          {view.notes.map((n) => (
            <li key={n} data-note={n}>
              {trd(`loc.ui.role_del.note.${n}`)}
            </li>
          ))}
        </ul>
      ) : null}
      <p className="role-del__line role-del__line--dim">{trd("loc.ui.role_del.reauth")}</p>
    </div>
  );
}

export default function RoleDeleteDialog(props: RoleDeleteDialogProps): ReactElement {
  const { view } = props;
  const st = dialogState(view, props.command);
  const common = {
    title: trd("loc.ui.role_del.title"),
    facts: { object: view.name, result: trd("loc.ui.role_del.result", { days: view.recycleDays }) },
    confirmLabel: trd("loc.ui.role_del.ok"),
    confirmPhrase: view.name,
    danger: true,
    inline: props.inline,
    onConfirm: (requestId: string) => props.onConfirm(view.characterId, requestId),
    onCancel: props.onCancel,
  } as const;
  const body = <Body view={view} />;
  return (
    <div className="role-del-host" data-screen={ROLE_DELETE_SCREEN}>
      {st.state === "error" ? (
        <ConfirmDialog {...common} state="error" errorText={st.errorText}>
          {body}
        </ConfirmDialog>
      ) : st.state === "disabled" ? (
        <ConfirmDialog {...common} state="disabled" disabledReason={st.disabledReason}>
          {body}
        </ConfirmDialog>
      ) : (
        <ConfirmDialog {...common} state={st.state}>
          {body}
        </ConfirmDialog>
      )}
    </div>
  );
}

export { RoleDeleteDialog };
