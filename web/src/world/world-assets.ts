// 游戏页的资产会话（P2-B04 资产通道接线）：真实连接进世界后建一个资产会话，进图即取整份视图。
// 资产窗口（背包、角色、仓库、商店）都读这一个会话；NPC 商店的视图另有商店视图源（ShopStore）；窗口开关关着时会话照样维持视图，界面不显示。
import { createAttrDetailStore, type AttrDetailStore } from "../state/asset/attr-detail";
import { lookupCopy, hasCopy } from "../i18n";
import { hasItemCopy, itemCopy } from "../i18n/items";
import type { NetClient } from "../net";
import { browserClock } from "../net/browser";
import { createRequestIdGenerator } from "../net/request-id";
import type { BagCatalog } from "../app/panels/bag/bag-items";
import { groupCooldown, type ItemCooldown } from "../app/panels/bag/bag-cooldown";
import type { CharacterIdentity, EquipCatalog } from "../app/panels/character/character-assets";
import { createAssetSession, type AssetSession } from "../state/asset";
import { createShopStore, type ShopStore } from "../state/asset/shop";
import { createTeleportStore, type TeleportStore } from "../state/asset/teleport";
import { createItemCompare, type ItemCompare } from "../state/asset/compare";
import type { SelfStatus } from "../state/world/types";
import { identityReader } from "./character-stats";
import { realmLiveReader } from "./realm-live";
import { questLiveReader, type QuestLive } from "./quest-live";
import { browserNewItemStorage, createNewItemMark, type NewItemMark } from "../app/panels/bag/new-items";
import type { RealmLive } from "../app/panels/realm/ConnectedRealmWindow";

export interface WorldAssets {
  readonly session: AssetSession;
  /** NPC 商店的视图与出售预览（P2-C14 从 NPC 打开商店时用）。 */
  readonly shop: ShopStore;
  /** 属性明细（UI-CHAR-002）：角色窗口打开时订阅，关闭时退订。 */
  readonly attrDetail: AttrDetailStore;
  /** 传送 NPC 的目的地视图（P2-C10）。 */
  readonly teleport: TeleportStore;
  /** 服务端物品对比（P2-C04）：背包悬停装备时请求。 */
  readonly compare: ItemCompare;
  readonly catalog: BagCatalog & EquipCatalog;
  /** 角色窗口的身份行（名字、门派、境界取自世界快照；属性面板视图未接，先给空）。 */
  readonly identity: () => CharacterIdentity;
  /** 自己状态变化（含 AttributesSync）时通知；与 identity 配合给 useSyncExternalStore。 */
  readonly subscribeIdentity: (listener: () => void) => () => void;
  /** 境界窗口要的自己状态（同样随 subscribeIdentity 通知，按字段缓存）。 */
  readonly realmLive: () => RealmLive;
  /** 任务窗口与 HUD 追踪要的任务视图（同样随 subscribeIdentity 通知，按任务数组引用缓存）。 */
  readonly questLive: () => QuestLive;
  /** 物品冷却组此刻的剩余冷却（药品共享冷却，冷却列表键 "group:" + 组名）；不在冷却中为 undefined。 */
  readonly cooldownOf: (group: string) => ItemCooldown | undefined;
  /** 背包“新获得”的本机记录（按角色，P2-S07i）。 */
  readonly newMark?: NewItemMark;
  dispose(): void;
}

/** 配置文案键 → 显示名；文案表里没有的键原样显示（服务端视图暂未带 name_key 时为空串）。 */
/** 物品名：物品文案表优先，其次主文案表，都没有时回退成原键。 */
/** 结果行（到手、退还、回购）的名字：先按模板 ID 查物品文案，查不到才用服务端给的 name_key（总指挥 2026-12-15）。 */
export function grantName(refId: string, nameKey: string): string {
  const byTemplate = refId === "" ? "" : itemCopy(`loc.item.${refId}.name`);
  return byTemplate !== "" ? byTemplate : itemName(nameKey);
}

/** 物品文案表、主文案表依次查；HUD 文案（奖励里的“修为”）随 HUD 分包登记进主表。都没有时原样显示。 */
export function itemName(nameKey: string): string {
  if (hasItemCopy(nameKey)) return itemCopy(nameKey);
  if (nameKey === "") return nameKey;
  return hasCopy(nameKey) ? lookupCopy(nameKey) : nameKey;
}

export function createWorldAssets(net: NetClient, clientBuild: string, readSelf: () => SelfStatus | null, readServerMs: () => number | null, subscribeSelf: (listener: () => void) => () => void, characterId = ""): WorldAssets {
  const session = createAssetSession({ net, clock: browserClock, requestIds: createRequestIdGenerator(), clientBuild });
  session.start();
  const shop = createShopStore(net);
  const teleport = createTeleportStore(net);
  const compare = createItemCompare(net);
  const attrDetail = createAttrDetailStore(net);
  return {
    newMark: createNewItemMark(browserNewItemStorage(), characterId),
    session,
    shop,
    attrDetail,
    teleport,
    compare,
    catalog: { name: itemName },
    identity: identityReader(readSelf),
    subscribeIdentity: subscribeSelf,
    realmLive: realmLiveReader(readSelf),
    questLive: questLiveReader(readSelf),
    cooldownOf: (group) => {
      const self = readSelf();
      return self === null ? undefined : groupCooldown(self.cooldowns, group, readServerMs());
    },
    dispose() {
      shop.dispose();
      compare.dispose();
      attrDetail.dispose();
      teleport.dispose();
      session.dispose();
    },
  };
}
