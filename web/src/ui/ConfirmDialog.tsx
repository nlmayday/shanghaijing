import { useId, useState, type KeyboardEvent, type ReactElement, type ReactNode } from "react";
import { t } from "../i18n";
import { Button, type ButtonProps } from "./Button";
import "./dialog.css";

/**
 * 确认框（04_ux/01 §6、04_ux/02 §5.4）：
 * - 勾选项一律默认不选中，全部勾上才能确认；不设强制倒计时；
 * - 高价值操作可要求输入名称，完全一致才能提交；
 * - 进行中时 Esc 与取消都不生效，防止重复点击或返回键绕过。
 */
/** 确认框的结构化事实（04_ux/01 §6）：对象、数量、费用、结果，文字由服务端视图或调用方给好。 */
export interface ConfirmFacts {
  readonly object: string;
  readonly quantity?: string | undefined;
  readonly cost?: string | undefined;
  readonly result: string;
}

interface DialogBase {
  readonly title: string;
  readonly facts?: ConfirmFacts;
  readonly children: ReactNode;
  readonly acknowledgements?: readonly string[];
  readonly confirmPhrase?: string;
  /** 排在输入确认词之后、按钮之前的内容（例如删除角色时先填名字、再填密码）。 */
  readonly afterPhrase?: ReactNode;
  readonly confirmLabel?: string;
  readonly danger?: boolean;
  /** 样张页里就地显示，不盖住整个画面。 */
  readonly inline?: boolean;
  readonly onConfirm: (requestId: string) => void;
  readonly onCancel: () => void;
}

/**
 * querying：结果未知（超时、断线），正在查原请求的结果（04_ux/02 §7）。期间确认、取消、Esc 都不生效，
 * 查到结果后由调用方按五种结果之一切换：成功关闭，确定失败才回到可重试的 error。
 */
export type ConfirmDialogProps = DialogBase &
  (
    | { readonly state: "idle" | "pending" | "success" | "querying" }
    | { readonly state: "error"; readonly errorText: string }
    | { readonly state: "disabled"; readonly disabledReason: string }
  );

type ButtonCommon = Pick<ButtonProps, "label" | "variant" | "onPress" | "hideNote">;

function confirmButton(props: ConfirmDialogProps, blockedReason: string | null, common: ButtonCommon): ButtonProps {
  if (props.state === "disabled") return { ...common, state: "disabled", disabledReason: props.disabledReason };
  if (props.state === "querying") return { ...common, state: "disabled", disabledReason: t("loc.ui.confirm.querying") };
  if (blockedReason !== null && props.state !== "pending") {
    return { ...common, state: "disabled", disabledReason: blockedReason };
  }
  if (props.state === "error") return { ...common, state: "error", errorText: props.errorText };
  return { ...common, state: props.state };
}

/** 按钮行下方的一行说明（与各状态排版一致）：错误、查询中、禁用原因、未勾选或未输入的提示。 */
function noteOf(props: ConfirmDialogProps, blockedReason: string | null): { readonly text: string; readonly kind: "error" | "status" | "hint" } | null {
  if (props.state === "error") return { text: props.errorText, kind: "error" };
  if (props.state === "querying") return { text: t("loc.ui.confirm.querying"), kind: "status" };
  if (props.state === "disabled") return { text: props.disabledReason, kind: "hint" };
  if (blockedReason !== null && props.state !== "pending") return { text: blockedReason, kind: "hint" };
  return null;
}

function FactList({ facts }: { readonly facts: ConfirmFacts }): ReactElement {
  const rows = [
    { key: "object", label: t("loc.ui.confirm.fact_object"), value: facts.object },
    { key: "quantity", label: t("loc.ui.confirm.fact_quantity"), value: facts.quantity },
    { key: "cost", label: t("loc.ui.confirm.fact_cost"), value: facts.cost },
    { key: "result", label: t("loc.ui.confirm.fact_result"), value: facts.result },
  ];
  return (
    <dl className="ui-dialog__facts">
      {rows
        .filter((r) => r.value !== undefined)
        .map((r) => (
          <div key={r.key} className="ui-dialog__fact" data-fact={r.key}>
            <dt className="ui-dialog__fact-key">{r.label}</dt>
            <dd className="ui-dialog__fact-val">{r.value}</dd>
          </div>
        ))}
    </dl>
  );
}

export function ConfirmDialog(props: ConfirmDialogProps): ReactElement {
  const { title, children, acknowledgements = [], confirmPhrase, onConfirm, onCancel } = props;
  const [checked, setChecked] = useState<readonly boolean[]>(() => acknowledgements.map(() => false));
  const [typed, setTyped] = useState("");
  const titleId = useId();
  // 进行中与查询结果中：取消、Esc、勾选与输入都不生效。
  const pending = props.state === "pending" || props.state === "querying";

  const allChecked = checked.every(Boolean);
  const phraseOk = confirmPhrase === undefined || typed === confirmPhrase;
  const blockedReason = !allChecked
    ? t("loc.ui.confirm.need_ack")
    : !phraseOk
      ? t("loc.ui.confirm.need_phrase")
      : null;

  const cancel = (): void => {
    if (!pending) onCancel();
  };
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>): void => {
    if (e.key === "Escape") cancel();
  };
  const toggle = (i: number): void => setChecked((prev) => prev.map((v, j) => (j === i ? !v : v)));

  const confirm = confirmButton(props, blockedReason, {
    label: props.confirmLabel ?? t("loc.ui.common.confirm"),
    variant: props.danger ? "danger" : "primary",
    onPress: onConfirm,
    hideNote: true,
  });
  const note = noteOf(props, blockedReason);

  return (
    <div className={props.inline ? "ui-dialog-scrim ui-dialog-scrim--inline" : "ui-dialog-scrim"}>
      <div
        className="ui-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        data-state={props.state}
        onKeyDown={onKeyDown}
        tabIndex={-1}
      >
        <h2 id={titleId} className="ui-dialog__title">
          {title}
        </h2>
        {props.facts ? <FactList facts={props.facts} /> : null}
        <div className="ui-dialog__body">{children}</div>
        {acknowledgements.map((text, i) => (
          <label key={text} className="ui-dialog__check">
            <input type="checkbox" checked={checked[i] ?? false} disabled={pending} onChange={() => toggle(i)} />
            <span>{text}</span>
          </label>
        ))}
        {confirmPhrase !== undefined ? (
          <label className="ui-dialog__phrase">
            <span>{t("loc.ui.confirm.type_phrase", { phrase: confirmPhrase })}</span>
            <input
              className="ui-dialog__input"
              type="text"
              value={typed}
              disabled={pending}
              autoComplete="off"
              onChange={(e) => setTyped(e.target.value)}
            />
          </label>
        ) : null}
        {props.afterPhrase ?? null}
        <div className="ui-dialog__actions">
          <button
            type="button"
            className="ui-button ui-button--secondary"
            aria-disabled={pending}
            data-state={pending ? "disabled" : "idle"}
            onClick={cancel}
          >
            {t("loc.ui.common.cancel")}
          </button>
          <Button {...confirm} />
        </div>
        {note === null ? null : (
          <p className="ui-dialog__note" data-kind={note.kind} role={note.kind === "error" ? "alert" : note.kind === "status" ? "status" : undefined}>
            {note.text}
          </p>
        )}
      </div>
    </div>
  );
}
