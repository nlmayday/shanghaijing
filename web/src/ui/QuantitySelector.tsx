import { useState, type ReactElement } from "react";
import { t } from "../i18n";
import { StateView } from "./StateView";
import type { ViewState } from "./types";
import "./quantity.css";

interface QuantityBase {
  /** 无障碍名称与可见标题（已过文案表）。 */
  readonly label: string;
  readonly value: number;
  /** 下限，至少为 1。 */
  readonly min: number;
  /** 上限，由服务端给出（背包空间、库存、余额折算等）。 */
  readonly max: number;
  /** 上限的原因，到达上限时显示。 */
  readonly maxReason: string;
  readonly onChange: (next: number) => void;
}

export type QuantitySelectorProps = QuantityBase & ViewState;

const DIGITS = /^\d+$/u;

function clamp(n: number, min: number, max: number): number {
  return Math.min(Math.max(n, min), max);
}

interface StepButtonProps {
  readonly label: string;
  readonly text: string;
  readonly blocked: boolean;
  readonly onPress: () => void;
}

function StepButton({ label, text, blocked, onPress }: StepButtonProps): ReactElement {
  return (
    <button type="button" className="ui-qty__btn" aria-label={label} aria-disabled={blocked} onClick={blocked ? undefined : onPress}>
      {text}
    </button>
  );
}

// 数量选择器（P2-C02）：− / + / 输入 / 最大；输入超出范围按边界算，到上限时说明原因。禁用必须带原因。
export function QuantitySelector(props: QuantitySelectorProps): ReactElement {
  const { label, value, maxReason, onChange } = props;
  const min = Math.max(1, props.min);
  const max = Math.max(min, props.max);
  const [draft, setDraft] = useState<string | null>(null);
  if (props.view === "loading" || props.view === "empty") {
    return (
      <div className="ui-qty" data-state={props.view}>
        <StateView state={props} />
      </div>
    );
  }
  const off = props.view === "disabled";
  const set = (n: number): void => {
    setDraft(null);
    if (!off) onChange(clamp(n, min, max));
  };
  const type = (text: string): void => {
    if (text === "") return setDraft("");
    if (!DIGITS.test(text)) return;
    set(Number(text));
  };
  // 禁用原因为空：原因由旁边的按钮显示，这里不再重复。
  const note = off ? props.disabledReason || null : props.view === "error" ? props.errorText : value >= max ? maxReason : null;
  return (
    <div className="ui-qty" data-state={props.view}>
      <span className="ui-qty__label">{label}</span>
      <span className="ui-qty__row">
        <StepButton label={t("loc.ui.quantity.decrease")} text={"−"} blocked={off || value <= min} onPress={() => set(value - 1)} />
        <input
          className="ui-qty__input"
          type="text"
          inputMode="numeric"
          aria-label={label}
          value={draft ?? String(value)}
          disabled={off}
          onChange={(e) => type(e.target.value)}
          onBlur={() => setDraft(null)}
        />
        <StepButton label={t("loc.ui.quantity.increase")} text="+" blocked={off || value >= max} onPress={() => set(value + 1)} />
        <StepButton label={t("loc.ui.quantity.max")} text={t("loc.ui.quantity.max")} blocked={off || value >= max} onPress={() => set(max)} />
      </span>
      {note !== null ? (
        <span className="ui-qty__note" data-kind={off ? "disabled" : props.view === "error" ? "error" : "max"} role={props.view === "error" ? "alert" : undefined}>
          {note}
        </span>
      ) : null}
    </div>
  );
}
