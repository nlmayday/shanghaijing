import type { ReactElement } from "react";
import { lookupCopy, t } from "../../../i18n";
import type { AccountError } from "../../../state/account";
import { ConfirmDialog } from "../../../ui";

export const TAKEOVER_SCREEN_ID = "UI-ACC-004";

export interface TakeoverDialogProps {
  readonly pending: boolean;
  readonly error: AccountError | null;
  readonly onConfirm: () => void;
  readonly onCancel: () => void;
  /** 样张页里就地显示。 */
  readonly inline?: boolean;
}

// UI-ACC-004 顶号确认：旧会话仍在线时让玩家决定吊销旧会话还是取消。
export function TakeoverDialog(props: TakeoverDialogProps): ReactElement {
  const { pending, error } = props;
  const common = {
    title: t("loc.ui.takeover.title"),
    confirmLabel: t("loc.ui.takeover.confirm"),
    onConfirm: () => props.onConfirm(),
    onCancel: props.onCancel,
    ...(props.inline === true ? { inline: true } : {}),
  };
  const body = <p>{t("loc.ui.takeover.body")}</p>;
  if (pending) return <ConfirmDialog {...common} state="pending">{body}</ConfirmDialog>;
  if (error !== null) {
    return (
      <ConfirmDialog {...common} state="error" errorText={lookupCopy(error.copyKey)}>
        {body}
      </ConfirmDialog>
    );
  }
  return <ConfirmDialog {...common} state="idle">{body}</ConfirmDialog>;
}
