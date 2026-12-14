// 境界页视图（P2-C06，B09）：节点、修为、圆满与突破入口取自服务端 CultivationState；下一次免费扩容取背包与角色仓库视图的
// next_expansion。客户端不算修为、不判开关，突破目标就是下一节点。
import { ContainerKind, ExpansionKind } from "../../../gen/shj/v1/asset_types_pb";
import { formatAttr, type AttrRow } from "../character/character-model";
import type { FreeExpandView, NodeUpAttr, NodeUpView, RealmView } from "./realm-model";
import { tc } from "../../../i18n/character";
import { containerOf, type AssetState } from "../../../state/asset/view";
import type { CultivationProgress, NodeUp } from "../../../state/world/types";

/** B09 后续字段（breakthrough_enabled = 6、next_unlock_ids = 7）上线前可缺省。 */
export interface RealmCultivation extends CultivationProgress {
  readonly breakthroughEnabled?: boolean;
  readonly nextUnlockIds?: readonly string[];
}

export interface RealmSelf {
  readonly realmNode: number;
  readonly cultivation: RealmCultivation | null;
}

function realmExpand(assets: AssetState, kind: ContainerKind): { readonly node: number; readonly slots: number } | null {
  const n = containerOf(assets, kind)?.nextExpansion;
  return n === undefined || n.kind !== ExpansionKind.REALM_BREAKTHROUGH ? null : { node: n.node, slots: n.bonusSlots };
}

/** 背包与角色仓库的下一次突破扩容；两边节点不同时取较早的，另一边在那个节点没有赠送记 0。 */
function freeExpandOf(assets: AssetState): FreeExpandView | null {
  const bag = realmExpand(assets, ContainerKind.BAG);
  const wh = realmExpand(assets, ContainerKind.CHAR_WAREHOUSE);
  const node = Math.min(bag?.node ?? Infinity, wh?.node ?? Infinity);
  if (node === Infinity) return null;
  return { node, bagSlots: bag?.node === node ? bag.slots : 0, warehouseSlots: wh?.node === node ? wh.slots : 0 };
}

export function realmViewOf(self: RealmSelf, assets: AssetState, skillName: (id: string) => string): RealmView | null {
  const c = self.cultivation;
  if (c === null) return null;
  return {
    node: self.realmNode,
    cultivation: { current: c.current, needed: c.required },
    full: c.breakthroughReady,
    nextNode: self.realmNode + 1,
    nextUnlocks: (c.nextUnlockIds ?? []).map(skillName),
    nextFreeExpand: freeExpandOf(assets),
    breakthroughEntry: c.breakthroughEnabled === true ? { temporary: true } : null,
  };
}

const attrText = (r: AttrRow): string => (r.max === undefined ? formatAttr(r.effective, r.unit) : tc("loc.ui.char.range", { min: formatAttr(r.effective, r.unit), max: formatAttr(r.max, r.unit) }));

/** 提升提示：前后两次面板里变化的属性（服务端值）与新解锁的技能。 */
export function nodeUpOf(up: NodeUp, before: readonly AttrRow[], after: readonly AttrRow[], skillName: (id: string) => string, attrLabel: (id: string) => string): NodeUpView {
  const attrs: NodeUpAttr[] = after.flatMap((a) => {
    const b = before.find((r) => r.id === a.id);
    if (b === undefined) return [];
    const was = attrText(b);
    const now = attrText(a);
    return was === now ? [] : [{ label: attrLabel(a.id), before: was, after: now }];
  });
  return { node: up.toNode, attrs, unlocks: up.unlockIds.map(skillName) };
}
