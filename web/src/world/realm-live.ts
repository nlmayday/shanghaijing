// 境界窗口要的自己状态（节点、修为、战斗与安全区、最近一次节点提升，以及功法页要的功法、技能栏、技能、冷却、切换状态），
// 按字段引用缓存：世界状态每 tick 换新 self 对象，相关字段没变就返回同一个对象，useSyncExternalStore 不会引起重绘。
import type { RealmLive } from "../app/panels/realm/ConnectedRealmWindow";
import type { ArtsSource } from "../app/panels/realm/arts-assets";
import type { AttrRow } from "../app/panels/character/character-model";
import { attrRowsOf } from "./character-stats";

/** 读取用的自身状态子集（世界状态层 SelfStatus 满足它）。 */
export type RealmLiveSelf = Omit<RealmLive, "arts" | "nodeUpAttrsBefore"> & ArtsSource;

const EMPTY: RealmLive = { realmNode: 0, cultivation: null, inCombat: false, inSafeZone: true, lastNodeUp: null, nodeUpAttrsBefore: null, arts: null };

const ARTS_KEYS = ["manualId", "realmNode", "manuals", "slotUnlockNodes", "equippedSkillIds", "basicAttackSkillId", "unlockedSkillIds", "skills", "cooldowns", "manualSwitch"] as const satisfies readonly (keyof ArtsSource)[];

const sameArts = (a: ArtsSource | null, b: ArtsSource): boolean => a !== null && ARTS_KEYS.every((k) => a[k] === b[k]);

const same = (a: RealmLive, b: RealmLive): boolean =>
  a.realmNode === b.realmNode && a.cultivation === b.cultivation && a.inCombat === b.inCombat && a.inSafeZone === b.inSafeZone && a.lastNodeUp === b.lastNodeUp && a.arts === b.arts;

function artsOf(self: RealmLiveSelf): ArtsSource {
  return {
    manualId: self.manualId,
    realmNode: self.realmNode,
    manuals: self.manuals,
    slotUnlockNodes: self.slotUnlockNodes,
    equippedSkillIds: self.equippedSkillIds,
    basicAttackSkillId: self.basicAttackSkillId,
    unlockedSkillIds: self.unlockedSkillIds,
    skills: self.skills,
    cooldowns: self.cooldowns,
    manualSwitch: self.manualSwitch,
  };
}

export function realmLiveReader(readSelf: () => RealmLiveSelf | null): () => RealmLive {
  let last = EMPTY;
  return () => {
    const self = readSelf();
    if (self === null) return EMPTY;
    const arts = sameArts(last.arts, self) ? last.arts : artsOf(self);
    const up = self.lastNodeUp;
    const nodeUpAttrsBefore: readonly AttrRow[] | null = up === null ? null : up === last.lastNodeUp && last.nodeUpAttrsBefore != null ? last.nodeUpAttrsBefore : attrRowsOf(up.statsBefore);
    const next: RealmLive = { realmNode: self.realmNode, cultivation: self.cultivation, inCombat: self.inCombat, inSafeZone: self.inSafeZone, lastNodeUp: up, nodeUpAttrsBefore, arts };
    if (!same(last, next)) last = next;
    return last;
  };
}
