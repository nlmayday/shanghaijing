import ladder from "./realm-ladder.json";

// 境界阶梯（境界页的视觉主体）：大境界一节一阶，已过的点亮、当前的高亮、未到的暗。数据见 realm-ladder.json。

export interface LadderRealm {
  readonly id: string;
  readonly nameKey: string;
  readonly nodes: readonly number[];
}

export type StepState = "done" | "current" | "future";

export interface LadderStep extends LadderRealm {
  readonly state: StepState;
  /** 这一大境界里各小阶的状态，顺序同 nodes。 */
  readonly stages: readonly StepState[];
}

export const REALM_LADDER: readonly LadderRealm[] = ladder.realms;

const stateOf = (node: number, current: number): StepState => (node < current ? "done" : node === current ? "current" : "future");

/** 按当前境界节点给出每一阶与每一小阶的状态；节点 0（快照未到）全部为 future。 */
export function ladderOf(currentNode: number): readonly LadderStep[] {
  return REALM_LADDER.map((r) => {
    const first = r.nodes[0] ?? 0;
    const last = r.nodes[r.nodes.length - 1] ?? 0;
    const state: StepState = currentNode > last ? "done" : currentNode >= first && currentNode > 0 ? "current" : "future";
    return { ...r, state, stages: r.nodes.map((n) => stateOf(n, currentNode)) };
  });
}
