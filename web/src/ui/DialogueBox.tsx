import { useEffect, useRef, useState, type ReactElement } from "react";
import { lookupCopy, t } from "../i18n";
import { Button } from "./Button";
import { checkDialogueScript } from "./dialogue-rules";
import { StateView } from "./StateView";
import type { ViewState } from "./types";
import "./dialogue-box.css";

/**
 * 对话框（P2-C08；02_requirements/14 §13、03_content/09 §1）：NPC 对白逐屏显示，可跳过，最后一屏给选项并标明是否影响任务结果。
 * 放在通用控件里：任务对白、新手引导（P2-C09）与其他 NPC 交互共用同一个对话框。
 * 自己不发埋点、不发命令：每屏出现时报告 onLinePresented（调用方发 dialogue.line.presented），选项与跳过只报告意图。
 * 文本全是文案键，经 resolve 取（默认查主表）；缺键时显示键名并上报。单屏字数与屏数是内容规则，只在开发构建里警告，不截断。
 */
export interface DialogueLine {
  readonly lineKey: string;
  readonly speakerKey: string;
}

export interface DialogueOption {
  readonly optionId: string;
  readonly textKey: string;
  /** 是否影响任务结果（配置 flavor_only 的反面，服务端给出）。 */
  readonly affectsResult: boolean;
}

interface DialogueBase {
  readonly lines: readonly DialogueLine[];
  readonly options: readonly DialogueOption[];
  readonly skippable: boolean;
  readonly resolve?: (key: string) => string;
  /** 样张页里就地显示，不固定在画面下方。 */
  readonly inline?: boolean;
  readonly onLinePresented: (lineKey: string) => void;
  readonly onSkip: () => void;
  readonly onChoose: (optionId: string) => void;
  readonly onFinish: () => void;
}

export type DialogueBoxProps = ViewState & DialogueBase;

export function DialogueBox(props: DialogueBoxProps): ReactElement {
  const empty = props.view === "ready" && props.lines.length === 0;
  return (
    <section className={props.inline === true ? "ui-dialogue ui-dialogue--inline" : "ui-dialogue"} role="dialog" aria-label={t("loc.ui.dialogue.label")} data-state={props.view}>
      <StateView state={empty ? { view: "empty", emptyText: "" } : props}>
        <DialogueBody {...props} />
      </StateView>
    </section>
  );
}

/** 每一屏只报告一次（同一屏重渲染不重复报告）。 */
function usePresented(lineKey: string | undefined, index: number, report: (lineKey: string) => void): void {
  const last = useRef(-1);
  useEffect(() => {
    if (lineKey === undefined || last.current === index) return;
    last.current = index;
    report(lineKey);
  }, [lineKey, index, report]);
}

/** 开发构建里校验内容规则：超限只警告，照常显示全文。 */
function useScriptCheck(texts: readonly string[]): void {
  const joined = texts.join("\n");
  useEffect(() => {
    if (!import.meta.env.DEV) return;
    const issues = checkDialogueScript(joined.split("\n"));
    if (issues.length > 0) console.warn("[dialogue] content limits exceeded", issues);
  }, [joined]);
}

function DialogueBody(props: DialogueBase): ReactElement | null {
  const resolve = props.resolve ?? lookupCopy;
  const [index, setIndex] = useState(0);
  const line = props.lines[index];
  usePresented(line?.lineKey, index, props.onLinePresented);
  useScriptCheck(props.lines.map((l) => resolve(l.lineKey)));
  if (line === undefined) return null;
  const last = index >= props.lines.length - 1;
  return (
    <div className="ui-dialogue__body">
      <h2 className="ui-dialogue__speaker">{resolve(line.speakerKey)}</h2>
      <p className="ui-dialogue__text" data-line-key={line.lineKey}>
        {resolve(line.lineKey)}
      </p>
      {last && props.options.length > 0 ? <Options options={props.options} resolve={resolve} onChoose={props.onChoose} /> : null}
      <div className="ui-dialogue__actions">
        {props.skippable ? <Button key="skip" label={t("loc.ui.dialogue.skip")} state="idle" variant="secondary" onPress={() => props.onSkip()} /> : null}
        {!last ? <Button key={`next-${index}`} label={t("loc.ui.dialogue.next")} state="idle" onPress={() => setIndex(index + 1)} /> : null}
        {last && props.options.length === 0 ? <Button key="finish" label={t("loc.ui.dialogue.finish")} state="idle" onPress={() => props.onFinish()} /> : null}
      </div>
    </div>
  );
}

function Options({ options, resolve, onChoose }: { readonly options: readonly DialogueOption[]; readonly resolve: (key: string) => string; readonly onChoose: (optionId: string) => void }): ReactElement {
  return (
    <ul className="ui-dialogue__options">
      {options.map((o) => (
        <li key={o.optionId}>
          <button type="button" className="ui-dialogue__option" data-option-id={o.optionId} onClick={() => onChoose(o.optionId)}>
            <span>{resolve(o.textKey)}</span>
            <span className="ui-dialogue__tag" data-affects={o.affectsResult}>
              {t(o.affectsResult ? "loc.ui.dialogue.affects_result" : "loc.ui.dialogue.flavor_only")}
            </span>
          </button>
        </li>
      ))}
    </ul>
  );
}
