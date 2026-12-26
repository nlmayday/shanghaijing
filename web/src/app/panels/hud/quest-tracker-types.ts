// HUD 任务追踪的展示数据（P2-C08；04_ux/02 §5.1；02_requirements/14 §3）。普通数据，由世界侧从任务视图取出后交给 HUD。
// 条目数不设上限（数据层可装 02_requirements/14 §3 的 8 条）；显示几条读 hud-config.json 的 questTrackerVisible。

export interface HudQuestTrack {
  readonly questId: string;
  readonly titleKey: string;
  /** 当前目标的文案键（服务端挑出要显示的那一条目标）。 */
  readonly objectiveKey: string;
  readonly current: number;
  readonly required: number;
  readonly submittable: boolean;
  /** 当前目标的提示文案键（P2-S07e hint_key），空或缺省不显示。 */
  readonly hintKey?: string;
  /** 当前目标被前置目标锁住时，前置目标的文案键（P2-B21，字段待后端定）；没锁为缺省。 */
  readonly lockedByKey?: string;
}

export type HudQuestTracker = {
  readonly entries: readonly HudQuestTrack[];
  /** 正在寻路去的任务；没有为空。寻路本身由世界层做（navigation.route.result 也由世界层发）。 */
  readonly navigatingId: string | null;
  /** 连续重算失败、寻路已停止。 */
  readonly navigationFailed: boolean;
  /** 点的是可提交的任务（目标全部完成）：提示回去找交付人，不当寻路失败报错。 */
  readonly navigationCompleted?: boolean;
} & ({ readonly phase: "loading" | "ready" | "error" } | { readonly phase: "disabled"; readonly disabledReason: string });
