// 境界阶梯（窗口规格设计稿，总指挥 2026-12-16 通过）：五个大境界自高到低竖排，当前大境界放大高亮并列出四个小阶，
// 节点与连线全用 CSS 画。大境界与小阶的划分来自 realm-ladder.json（与配置表交叉校验）。
import type { ReactElement } from "react";
import { hasCopy, lookupCopy } from "../../../i18n";
import { realmNodeLabel } from "../../../i18n/realm";
import { tr } from "../../../i18n/realm-panel";
import { ladderOf } from "./realm-ladder";

const copyOf = (key: string): string => (hasCopy(key) ? lookupCopy(key) : "");

export function RealmLadder({ node }: { readonly node: number }): ReactElement {
  const steps = [...ladderOf(node)].reverse();
  return (
    <ol className="realm-ladder" data-testid="realm-ladder" aria-label={tr("loc.ui.realm.tab.realm")}>
      {steps.map((s) => (
        <li key={s.id} className="realm-ladder__step" data-step={s.id} data-state={s.state} aria-current={s.state === "current" ? "step" : undefined}>
          <span className="realm-ladder__node" aria-hidden="true" />
          <span className="realm-ladder__name">{copyOf(s.nameKey)}</span>
          {s.state === "current" ? (
            <span className="realm-ladder__stages">
              {s.stages.map((st, i) => (
                <span key={s.nodes[i]} className="realm-ladder__pip" data-pip={st} title={realmNodeLabel(s.nodes[i] ?? 0)} />
              ))}
            </span>
          ) : null}
        </li>
      ))}
    </ol>
  );
}

/** 当前大境界的名字（右栏水印用）；节点超出阶梯时为空。 */
export function currentMajorName(node: number): string {
  const step = ladderOf(node).find((s) => s.state === "current");
  return step === undefined ? "" : copyOf(step.nameKey);
}
