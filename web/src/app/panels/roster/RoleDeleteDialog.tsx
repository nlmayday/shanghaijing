// 删除角色确认（P2-C11，UI-ROLE-003；02_requirements/15 §3.3）：输入角色名才能确认，写明回收期、删除次数与照常结算的事项；
// 宗主、个人悬赏、灵脉战名单、删除次数上限等阻止原因全部来自服务端视图，客户端不按次数自行判定。
// 再认证、删除命令（request_id、等待、查询、五种结果）在账号合同落地后接入；决定只交调用方。
import { useEffect, useState, type ReactElement } from "react";
import { trd } from "../../../i18n/role-delete";
import { ConfirmDialog, TextField } from "../../../ui";
import { formatMoment, ROLE_DELETE_SCREEN, type RoleCommand, type RoleDeleteView } from "./role-delete-model";
import "./role-delete.css";

export interface RoleDeleteDialogProps {
  readonly view: RoleDeleteView;
  readonly command: RoleCommand;
  readonly inline: boolean;
  /** 密码只经这一次回调交出，对话框不留存；失败后框内密码清空，要求重输。 */
  readonly onConfirm: (characterId: string, requestId: string, password: string) => void;
  readonly onCancel: () => void;
}

type DialogState =
  | { readonly state: "idle" | "pending" | "querying" | "success" }
  | { readonly state: "error"; readonly errorText: string }
  | { readonly state: "disabled"; readonly disabledReason: string };

function dialogState(view: RoleDeleteView, command: RoleCommand, missingPassword: boolean): DialogState {
  if (missingPassword) return { state: "error", errorText: trd("loc.ui.role_del.need_password") };
  if (command.state === "error") return command;
  const first = view.blocks[0];
  if (first !== undefined && command.state === "idle") return { state: "disabled", disabledReason: trd(`loc.ui.role_del.block.${first}`) };
  return { state: command.state };
}

interface PasswordProps {
  readonly password: string;
  readonly locked: boolean;
  readonly onPassword: (value: string) => void;
}

/** 再验证的密码框：排在输入角色名之后（先确认对象，再验证身份）。 */
function PasswordField({ password, locked, onPassword }: PasswordProps): ReactElement {
  return (
    <div className="role-del role-del--auth">
      <p className="role-del__line role-del__line--dim">{trd("loc.ui.role_del.reauth")}</p>
      <TextField
        label={trd("loc.ui.role_del.password_label")}
        hint={trd("loc.ui.role_del.password_hint")}
        type="password"
        autoComplete="current-password"
        value={password}
        onChange={onPassword}
        view={locked ? "loading" : "ready"}
      />
    </div>
  );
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
    </div>
  );
}

export default function RoleDeleteDialog(props: RoleDeleteDialogProps): ReactElement {
  const { view } = props;
  const [password, setPassword] = useState("");
  const [missing, setMissing] = useState(false);
  const failed = props.command.state === "error";
  // 提交失败后一律清空密码框：令牌一次性、可能已过期，要重新输入密码重新验证。
  useEffect(() => {
    if (failed) setPassword("");
  }, [failed]);
  const st = dialogState(view, props.command, missing && password === "");
  const locked = props.command.state === "pending" || props.command.state === "querying";
  const submit = (requestId: string): void => {
    if (password === "") {
      setMissing(true);
      return;
    }
    props.onConfirm(view.characterId, requestId, password);
  };
  const common = {
    title: trd("loc.ui.role_del.title"),
    facts: { object: view.name, result: trd("loc.ui.role_del.result", { days: view.recycleDays }) },
    confirmLabel: trd("loc.ui.role_del.ok"),
    confirmPhrase: view.name,
    danger: true,
    inline: props.inline,
    onConfirm: submit,
    onCancel: props.onCancel,
    afterPhrase: (
      <PasswordField
        password={password}
        locked={locked}
        onPassword={(v) => {
          setMissing(false);
          setPassword(v);
        }}
      />
    ),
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
