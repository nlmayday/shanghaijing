// 功法页视图（P2-C06，P2-A09、P2-A09b）：功法列表、被动节点、技能的解锁节点与所属功法、主动槽的开放节点、切换费用与冷却
// 全部取自服务端下发的自身状态。客户端不算费用、不判装配规则，只按当前节点标“未解锁”，
// 并按境界阶梯把被动的境界 id（配置里被动按境界给）换成该境界的第一个节点显示。
import { isResourceId, type ResourceId } from "../../../assets/manifest";
import type { SkillDisplay } from "../../../gen/shj/v1/world_combat_pb";
import type { ManualDisplay } from "../../../gen/shj/v1/world_pb";
import type { CooldownState, ManualSwitchView, SelfStatus } from "../../../state/world/types";
import { tr } from "../../../i18n/realm-panel";
import { REALM_LADDER } from "./realm-ladder";
import type { ArtsView, LoadoutSlot, ManualNodeView, ManualView, SkillView } from "./realm-model";

/** 功法页要的自身状态字段（世界状态层 SelfStatus 的子集）。 */
export type ArtsSource = Pick<
  SelfStatus,
  "manualId" | "realmNode" | "manuals" | "slotUnlockNodes" | "equippedSkillIds" | "basicAttackSkillId" | "unlockedSkillIds" | "skills" | "cooldowns" | "manualSwitch"
>;

const effectSeparator = (): string => tr("loc.ui.art.effect_separator");

const iconOf = (id: string): ResourceId | undefined => (id !== "" && isResourceId(id) ? id : undefined);
const withIcon = <T extends object>(base: T, id: string): T & { readonly iconId?: ResourceId } => {
  const icon = iconOf(id);
  return icon === undefined ? base : { ...base, iconId: icon };
};

/** 境界 id → 该境界第一个节点；阶梯里没有的境界返回 null（不显示这一条）。 */
function firstNodeOf(realmId: string): number | null {
  return REALM_LADDER.find((r) => r.id === realmId)?.nodes[0] ?? null;
}

/** effectName：效果名，文案表里没有时返回空串（略去）；一条都没有时用 passiveFallback(节点) 的通用说明。 */
export interface ArtsCopy {
  readonly effectName: (id: string) => string;
  readonly passiveFallback: (node: number) => string;
}

function manualOf(m: ManualDisplay, src: ArtsSource, copy: ArtsCopy): ManualView {
  const nodes: ManualNodeView[] = [];
  for (const p of m.passiveNodes) {
    const node = firstNodeOf(p.realmId);
    if (node === null) continue;
    const names = p.effectIds.map(copy.effectName).filter((n) => n !== "");
    nodes.push({ node, text: names.length > 0 ? names.join(effectSeparator()) : copy.passiveFallback(node), unlocked: src.realmNode >= node });
  }
  return withIcon({ id: m.manualId, nameKey: m.nameKey, active: m.manualId === src.manualId, nodes }, m.iconId);
}

function switchOf(sw: ManualSwitchView | null): Pick<ArtsView, "switchCost" | "switchReadyAtMs" | "manualUnlockNode"> {
  if (sw === null) return { switchCost: { free: false, amount: null }, switchReadyAtMs: null, manualUnlockNode: 0 };
  return { switchCost: { free: sw.nextFree, amount: sw.nextCost }, switchReadyAtMs: sw.readyAtUnixMs > 0 ? sw.readyAtUnixMs : null, manualUnlockNode: sw.unlockNode };
}

/** 槽数取 slot_unlock_nodes；没下发时按技能栏长度、都当作已开放。空串为空槽。 */
function slotsOf(src: ArtsSource): readonly LoadoutSlot[] {
  const count = src.slotUnlockNodes.length > 0 ? src.slotUnlockNodes.length : src.equippedSkillIds.length;
  return Array.from({ length: count }, (_, i) => {
    const id = src.equippedSkillIds[i] ?? "";
    const opens = src.slotUnlockNodes[i] ?? 0;
    return { skillId: id === "" ? null : id, unlockNode: opens > src.realmNode ? opens : null };
  });
}

/** 未解锁的写解锁节点；未解锁又没给节点（服务端还没填）的返回 undefined，不列出，免得被当成可装配。 */
function skillOf(d: SkillDisplay, unlocked: ReadonlySet<string>, cooldowns: ReadonlyMap<string, CooldownState>): SkillView | undefined {
  const isUnlocked = unlocked.has(d.skillId);
  if (!isUnlocked && d.unlockNode <= 0) return undefined;
  const readyAt = cooldowns.get(d.skillId)?.readyAtUnixMs ?? 0;
  const base = { id: d.skillId, nameKey: d.nameKey, unlockNode: isUnlocked ? null : d.unlockNode, readyAtMs: readyAt > 0 ? readyAt : null };
  return withIcon(d.manualId === "" ? base : { ...base, manualId: d.manualId }, d.iconId);
}

/** 生效中的功法排第一张（切换后一眼看到），其余照服务端顺序。 */
function activeFirst<M extends { readonly manualId: string }>(manuals: readonly M[], activeId: string): readonly M[] {
  return [...manuals.filter((m) => m.manualId === activeId), ...manuals.filter((m) => m.manualId !== activeId)];
}

export function artsViewOf(src: ArtsSource, effectName: ArtsCopy["effectName"], passiveFallback: ArtsCopy["passiveFallback"]): ArtsView {
  const unlocked = new Set(src.unlockedSkillIds);
  const skills: SkillView[] = [];
  for (const d of src.skills.values()) {
    if (d.skillId === src.basicAttackSkillId) continue;
    const s = skillOf(d, unlocked, src.cooldowns);
    if (s !== undefined) skills.push(s);
  }
  return {
    ...switchOf(src.manualSwitch),
    realmNode: src.realmNode,
    manuals: activeFirst(src.manuals, src.manualId).map((m) => manualOf(m, src, { effectName, passiveFallback })),
    slots: slotsOf(src),
    skills,
    ruleViolation: null,
  };
}
