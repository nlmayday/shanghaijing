import { Button } from "../../ui/Button";
import { ta } from "../../i18n/account";
import { useState, type ReactElement } from "react";
import { t } from "../../i18n";
import type { ServerEntry, ServerListView, ServerStatus } from "./login-data";
import "./login-panels.css";

interface ServerPickerProps {
  readonly view: ServerListView;
  readonly selectedId: string | null;
  /** 登录进行中：不能换区服。 */
  readonly disabled: boolean;
  readonly onSelect: (id: string) => void;
  readonly onRetry: () => void;
}

const STATUS_COPY = {
  normal: "loc.ui.login.server_status.normal",
  busy: "loc.ui.login.server_status.busy",
  maintenance: "loc.ui.login.server_status.maintenance",
  new: "loc.ui.login.server_status.new",
} as const satisfies Record<ServerStatus, string>;

function Summary({ server }: { readonly server: ServerEntry }): ReactElement {
  return (
    <>
      <span className="server-dot" data-status={server.status} aria-hidden="true" />
      <span className="server-name">{server.name}</span>
      {server.recommended ? <span className="server-tag">{ta("loc.ui.login.server_recommended")}</span> : null}
      <span className="server-status" data-status={server.status}>
        {ta(STATUS_COPY[server.status])}
      </span>
      {server.roleCount !== undefined ? <span className="server-roles">{ta("loc.ui.login.server_roles", { count: server.roleCount })}</span> : null}
    </>
  );
}

// 区服选择：收起时一行显示当前区服（状态、推荐），点开是列表。状态用颜色加文字，不只靠颜色。
export function ServerPicker({ view, selectedId, disabled, onSelect, onRetry }: ServerPickerProps): ReactElement {
  const [open, setOpen] = useState(false);
  if (view.view === "loading") {
    return (
      <p className="server-note" role="status">
        {ta("loc.ui.login.server_loading")}
      </p>
    );
  }
  if (view.view === "error") {
    return (
      <div className="server-note server-note--error" role="alert">
        <span>{ta("loc.ui.login.server_error")}</span>
        <Button state="idle" variant="secondary" label={t("loc.ui.common.retry")} onPress={() => onRetry()} />
      </div>
    );
  }
  const current = view.servers.find((s) => s.id === selectedId) ?? null;
  if (current === null) return <p className="server-note">{ta("loc.ui.login.server_empty")}</p>;
  return (
    <div className="server-picker" data-open={open}>
      <span className="server-picker__label">{ta("loc.ui.login.server_label")}</span>
      <button
        type="button"
        className="server-picker__row"
        aria-expanded={open}
        aria-disabled={disabled}
        aria-label={`${current.name} ${ta("loc.ui.login.server_change")}`}
        onClick={() => (disabled ? undefined : setOpen(!open))}
      >
        <Summary server={current} />
        <span className="server-picker__change" aria-hidden="true">
          {open ? ta("loc.ui.login.server_close") : ta("loc.ui.login.server_change")}
        </span>
      </button>
      {open ? (
        <ul
          className="server-list"
          role="listbox"
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              e.stopPropagation();
              setOpen(false);
            }
          }}
        >
          {view.servers.map((s) => (
            <li
              key={s.id}
              role="option"
              tabIndex={0}
              aria-selected={s.id === selectedId}
              className="server-option"
              onClick={() => {
                onSelect(s.id);
                setOpen(false);
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  e.stopPropagation();
                  onSelect(s.id);
                  setOpen(false);
                }
              }}
            >
              <Summary server={s} />
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}
