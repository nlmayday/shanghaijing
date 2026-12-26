import { useEffect, useRef, type ReactElement } from "react";
import { t } from "../i18n";
import { useRequestIdGenerator } from "./request-context";
import "./shared.css";
import "./button.css";

/**
 * 服务器按钮（04_ux/01 §5）：
 * - idle 允许一次请求；pending 禁止重复提交并保留请求 ID；
 * - error 显示原因，重试沿用同一个请求 ID（服务端按幂等键返回原结果）；
 * - success 之后下一次操作换新 ID；disabled 必须带原因，不发送请求。
 */
interface ButtonBase {
  readonly label: string;
  readonly onPress: (requestId: string) => void;
  readonly variant?: "primary" | "secondary" | "danger";
  /** small：窗口内的小按钮（卡片右上角的切换等，与工具条图标按钮同高，窗口规格 4）。 */
  readonly size?: "normal" | "small" | "combat" | "hero";
  /** 快捷键标注（如 Enter），画在按钮内；按钮的可访问名称仍是 label。 */
  readonly hotkey?: string;
  /** 原因与错误不画在按钮下面（由外层统一放在按钮行下方，例如确认框）。 */
  readonly hideNote?: boolean;
  /** 本地操作（打开确认框、放大缩小、选预设）：不等服务端结果，每次按都触发，不上“等待结果”的锁。 */
  readonly local?: boolean;
}

export type ButtonProps = ButtonBase &
  (
    | { readonly state: "idle" | "pending" | "success" }
    | { readonly state: "error"; readonly errorText: string }
    | {
        readonly state: "disabled";
        readonly disabledReason: string;
        /**
         * 待填写：可预期的未就绪（还没填完、还没选角色）。仍是禁用、原因在按钮下方，但保持外形只降亮度；
         * 真正不可用（维护、版本不符、服务端拒绝）不给它，用参考单的禁用样式（总指挥 2026-12-02 裁决）。
         */
        readonly awaiting?: boolean;
      }
  );

export function Button(props: ButtonProps): ReactElement {
  const { label, onPress, state, variant = "primary", size = "normal" } = props;
  const nextId = useRequestIdGenerator();
  // 当前这次操作的请求 ID 与“已发出、等待结果”的锁。用 ref：两次点击可能落在同一次渲染之前。
  const requestId = useRef<string | null>(null);
  const inFlight = useRef(false);

  useEffect(() => {
    if (state === "pending") return;
    inFlight.current = false;
    if (state === "success" || state === "idle") requestId.current = null;
  }, [state]);

  const press = (): void => {
    if (state === "pending" || state === "disabled" || inFlight.current) return;
    requestId.current ??= nextId();
    inFlight.current = props.local !== true;
    onPress(requestId.current);
  };

  const note =
    props.hideNote === true ? null : props.state === "disabled" ? props.disabledReason : props.state === "error" ? props.errorText : null;

  return (
    <span className="ui-button-wrap">
      <button
        type="button"
        className={`ui-button ui-button--${variant}${size === "combat" ? " ui-button--combat" : ""}${size === "hero" ? " ui-button--hero" : ""}${size === "small" ? " ui-button--small" : ""}`}
        aria-label={props.hotkey !== undefined ? label : undefined}
        data-state={state}
        data-awaiting={props.state === "disabled" && props.awaiting === true ? true : undefined}
        data-request-id={requestId.current ?? undefined}
        aria-busy={state === "pending"}
        aria-disabled={state === "disabled" || state === "pending"}
        onClick={press}
      >
        {state === "pending" ? <span className="ui-spinner" aria-hidden="true" /> : null}
        {state === "success" ? <span className="ui-button__done" aria-label={t("loc.ui.common.done")} /> : null}
        <span>{label}</span>
        {props.hotkey !== undefined ? (
          <kbd className="ui-button__key" aria-hidden="true">
            {props.hotkey}
          </kbd>
        ) : null}
      </button>
      {note !== null ? (
        <span className={`ui-button__note ui-button__note--${state}`} role={state === "error" ? "alert" : undefined}>
          {note}
        </span>
      ) : null}
    </span>
  );
}
