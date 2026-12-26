// 背包装备提示的对比（P2-C04）：取服务端对比回复（服务端整体重算后相减，空位也给），不用客户端按展示属性相减的行；
// 回复到之前对比区显示加载中，不能穿时写服务端给的原因。面板变化量与这里预告的都来自服务端。
import type { CompareState } from "../../../state/asset/compare";
import type { ItemTip } from "../../../ui";
import { comparePropsOf } from "../compare/compare-props";

export function withServerCompare(tip: ItemTip, state: CompareState, equipSlot: string, statLabel: (id: string) => string): ItemTip {
  if (tip.kind !== "equipment") return tip;
  // 实例的部位（slot_id）与回复的穿戴位相同就取那一条；多位部位（戒指 ring → 两个穿戴位）对不上时取服务端排在第一的那条。
  const entries = state.phase === "ready" ? state.reply.entries : [];
  const slot = entries.some((e) => e.equipSlot === equipSlot) ? equipSlot : (entries[0]?.equipSlot ?? equipSlot);
  return { kind: "equipment", detail: tip.detail, compareView: comparePropsOf(state, slot, statLabel) };
}
