// 对白的内容规则校验（03_content/09 §1、02_requirements/14 §13）：单屏汉字数与连续屏数。
// 这是内容规则，不是显示规则：对话框照常显示全文，不截断；开发构建里发现超限只警告，供内容与测试发现问题。
import config from "./ui-config.json";

export const DIALOGUE_LIMITS = { maxHanPerScreen: config.dialogueMaxHanPerScreen, maxScreens: config.dialogueMaxScreens } as const;

export interface DialogueIssue {
  readonly kind: "screen-too-long" | "too-many-screens";
  /** 超长的是第几屏（从 0 起）；屏数超限为 -1。 */
  readonly index: number;
  readonly count: number;
  readonly limit: number;
}

const HAN = /\p{Script=Han}/gu;

/** 汉字个数：标点、数字、字母、变量占位都不计。 */
export function countHan(text: string): number {
  return text.match(HAN)?.length ?? 0;
}

/** 一段连续对白（每屏一句，已取好文案）的超限项；合规为空。 */
export function checkDialogueScript(screens: readonly string[], limits: typeof DIALOGUE_LIMITS = DIALOGUE_LIMITS): readonly DialogueIssue[] {
  const long = screens.flatMap((text, index): DialogueIssue[] => {
    const count = countHan(text);
    return count > limits.maxHanPerScreen ? [{ kind: "screen-too-long", index, count, limit: limits.maxHanPerScreen }] : [];
  });
  const many: DialogueIssue[] = screens.length > limits.maxScreens ? [{ kind: "too-many-screens", index: -1, count: screens.length, limit: limits.maxScreens }] : [];
  return [...long, ...many];
}
