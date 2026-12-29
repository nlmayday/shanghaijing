// 聊天框的本地消息源（DEC-2026-167）：P2 还没有聊天协议，只把服务端下行里与自己有关的结果整理成消息：
// 自己造成或受到的伤害、击杀与被击败（战斗类），修为入账、资产命令结果、钱包账本行（系统类，P2-C12b）。
// 数字全是服务端给的原值，这里不算任何数值；文案由 HUD 按种类套用。
import { AssetResult, WalletDirection, WalletEntryReason, type AssetCommandResult, type AssetViewSync, type WalletEntryView } from "../gen/shj/v1/asset_pb";
import { AssetOperation, ItemLocation } from "../gen/shj/v1/asset_types_pb";
import { instanceNameKey } from "../app/panels/bag/bag-items";
import type { RewardGrant } from "../gen/shj/v1/common_types_pb";
import { grantName, itemName } from "./world-assets";
import { SourceClass } from "../gen/shj/v1/asset_types_pb";
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { EffectRemoveReason, type DamageDealt, type EntityDied } from "../gen/shj/v1/world_combat_pb";
import type { SelfSkillsChanged, WorldEvent } from "../gen/shj/v1/world_pb";
import { hasCopy, lookupCopy } from "../i18n";
import type { CultivationChanged, QuestTrackerUpdate } from "../gen/shj/v1/world_progress_pb";
import type { ChatActor, ChatBody, ChatChannel, ChatDone, ChatWalletReason, HudChatFeed, HudChatMessage } from "../app/panels/hud/chat-types";
import { describeError, type DownlinkMessage } from "../net";
import type { WorldState } from "../state/world";

export interface ChatFeedDeps {
  readonly subscribeDownlink: (listener: (message: DownlinkMessage) => void) => () => void;
  readonly readState: () => WorldState;
  /** 保留的条数上限（hud-config.json 的 chatMaxMessages）。 */
  readonly max: number;
  /** “修为已满”提示在同一节点内的最短间隔（hud-config.json 的 chatCultivationFullIntervalMs）。 */
  readonly fullIntervalMs: number;
  /** 客户端单调时钟（毫秒），只用于上面的显示节流。 */
  readonly now: () => number;
}

export interface ChatFeed extends HudChatFeed {
  dispose(): void;
}

const ACTOR_KINDS: Readonly<Partial<Record<EntityKind, ChatActor["kind"]>>> = {
  [EntityKind.MONSTER]: "monster",
  [EntityKind.PLAYER]: "player",
  [EntityKind.DUMMY]: "dummy",
};

function actorOf(state: WorldState, id: bigint): ChatActor | null {
  const e = state.entities.get(id);
  const kind = e === undefined ? undefined : ACTOR_KINDS[e.kind];
  return e === undefined || kind === undefined ? null : { kind, name: e.name, templateId: e.templateId };
}

type Entry = readonly [ChatChannel, ChatBody];

function damageOf(state: WorldState, self: bigint, d: DamageDealt): Entry | null {
  const amount = Number(d.hpDamage);
  if (d.sourceEntityId === self && d.targetEntityId !== self) return ["combat", { kind: "damage_out", target: actorOf(state, d.targetEntityId), amount }];
  if (d.targetEntityId === self) return ["combat", { kind: "damage_in", source: d.sourceEntityId === self ? null : actorOf(state, d.sourceEntityId), amount }];
  return null;
}

function deathOf(state: WorldState, self: bigint, d: EntityDied): Entry | null {
  if (d.entityId === self) return ["combat", { kind: "defeated", source: d.killerEntityId === 0n ? null : actorOf(state, d.killerEntityId) }];
  if (d.killerEntityId === self) return ["combat", { kind: "kill", target: actorOf(state, d.entityId) }];
  return null;
}

function worldEntry(state: WorldState, ev: WorldEvent): Entry | null {
  const self = state.self?.entityId;
  if (self === undefined) return null;
  const body = ev.event;
  if (body.case === "damageDealt") return damageOf(state, self, body.value);
  if (body.case === "entityDied") return deathOf(state, self, body.value);
  if (body.case === "realmNodeChanged" && body.value.toNode > body.value.fromNode) return ["system", { kind: "realm_up", node: body.value.toNode }];
  return null;
}

/** “修为已满”提示的节流状态：上次提示时所在节点与客户端时刻；换节点即作废。 */
interface FullNotice {
  readonly node: number;
  readonly atMs: number;
}

/** 同一节点内刚封顶的那次一定提示，之后间隔满 intervalMs 才再提示。 */
function fullNoticeDue(last: FullNotice | null, node: number, nowMs: number, intervalMs: number): boolean {
  return last === null || last.node !== node || nowMs - last.atMs >= intervalMs;
}

/**
 * 修为入账（P2-B09c）：delta 是实际到账，大于 0 才写“修为增加”；被封顶截掉（capped）时按节流提示“修为已满，需突破”。
 * 返回要写的消息与新的节流状态。
 */
function cultivationEntries(
  c: CultivationChanged,
  last: FullNotice | null,
  nowMs: number,
  intervalMs: number,
  seenResult: (rootEventId: string) => boolean,
): { readonly entries: readonly Entry[]; readonly last: FullNotice | null } {
  const amount = Number(c.delta);
  // 玩家自己交任务：结果的奖励行已写“获得 修为 ×N”，同一 root_event_id 的修为变化不重复；自动交付没有结果，照写（后端 2026-12-26）。
  const covered = c.sourceClass === SourceClass.QUEST && c.rootEventId !== "" && seenResult(c.rootEventId);
  const entries: Entry[] = amount > 0 && !covered ? [["system", { kind: "cultivation", amount }]] : [];
  const node = c.state?.realmNode ?? 0;
  if (!c.capped || !fullNoticeDue(last, node, nowMs, intervalMs)) return { entries, last };
  return { entries: [...entries, ["system", { kind: "cultivation_full" }]], last: { node, atMs: nowMs } };
}

/** 整笔被上限截掉的行（amount 0、capped）不显示成“×0”（RewardGrant.capped，后端 2026-12-26）。 */
const shownGrants = (grants: readonly RewardGrant[]): readonly RewardGrant[] => grants.filter((g) => !(g.capped && g.amount === 0n));
const cappedNames = (grants: readonly RewardGrant[]): readonly string[] => grants.filter((g) => g.capped && g.amount === 0n).map((g) => grantName(g.refId, g.nameKey));
const grantsOf = (grants: readonly RewardGrant[]) => shownGrants(grants).map((g) => ({ name: grantName(g.refId, g.nameKey), amount: Number(g.amount) }));

/** 穿脱：结果视图里落到目标位置的那件（换装时旧件回背包，不取它）。 */
function movedName(r: AssetCommandResult, to: ItemLocation): string | null {
  const i = r.views?.items.find((v) => v.location === to);
  return i === undefined ? null : itemName(instanceNameKey(i));
}

function equipBody(r: AssetCommandResult): ChatBody | null {
  if (r.operation === AssetOperation.ITEM_EQUIP) {
    const name = movedName(r, ItemLocation.EQUIPPED);
    return name === null ? null : { kind: "equipped", name };
  }
  if (r.operation === AssetOperation.ITEM_UNEQUIP) {
    const name = movedName(r, ItemLocation.BAG);
    return name === null ? null : { kind: "unequipped", name };
  }
  return null;
}

/** 界面上自己看得见结果的命令：成功不写消息（总指挥 2026-12-26）。 */
const SILENT_OPS: ReadonlySet<AssetOperation> = new Set([
  AssetOperation.ITEM_MOVE,
  AssetOperation.STACK_SPLIT,
  AssetOperation.STACK_MERGE,
  AssetOperation.SETTINGS_WRITE,
  AssetOperation.HOTBAR_WRITE,
  AssetOperation.QUEST_PIN_SET,
  // 接取结果不带任务 ID；“已接取任务「…」”由追踪更新里新出现的任务写（巡检 2026-12-29）。
  AssetOperation.QUEST_ACCEPT,
]);

/** 常用命令没有到手清单时的专门文案（总指挥 2026-12-26，替代笼统的“操作已完成”）。 */
const DONE_OF: ReadonlyMap<AssetOperation, ChatDone> = new Map([
  [AssetOperation.SKILL_LOADOUT_SET, "loadout_saved"],
  [AssetOperation.CONTAINER_SORT, "sorted"],
  [AssetOperation.PENDING_CLAIM_TAKE, "claim_empty"],
  [AssetOperation.ITEM_LOCK, "locked"],
  [AssetOperation.ITEM_UNLOCK, "unlocked"],
  [AssetOperation.WAREHOUSE_DEPOSIT, "deposited"],
  [AssetOperation.WAREHOUSE_WITHDRAW, "withdrawn"],
  [AssetOperation.ITEM_DISCARD, "discarded"],
  [AssetOperation.SHOP_SELL, "sold"],
]);

/** 成功结果按操作写具体内容；名字与数量只取服务端的结果（到手清单、变动视图），不自拟。货币行已从 r.grants 里去掉（见 assetEntries）。 */
function successBody(r: AssetCommandResult, droppedMoney: boolean): ChatBody | null {
  // 切换功法：结果不带功法，由随后的 SelfSkillsChanged（manual_id 变化）写“已切换为{功法}”；
  // 结果里只写新功法下被卸下的技能（loadout_removed_skill_ids，后端 8a1cf006），没卸下就不写。
  if (r.operation === AssetOperation.MANUAL_SWITCH) return r.loadoutRemovedSkillIds.length === 0 ? null : { kind: "loadout_removed", names: r.loadoutRemovedSkillIds.map(skillName) };
  if (SILENT_OPS.has(r.operation)) return null;
  const equip = equipBody(r);
  if (equip !== null) return equip;
  if (r.operation === AssetOperation.SHOP_BUY && r.grants.length > 0) return { kind: "bought", items: grantsOf(r.grants) };
  if (r.operation === AssetOperation.SHOP_BUY_UNDO) return { kind: "buy_undone", refund: grantsOf(r.grants) };
  if (shownGrants(r.grants).length > 0) return { kind: "obtained", items: grantsOf(r.grants) };
  // 只有被上限整笔截掉的行：下面的“已达上限”说明已经交代了结果，不再写“操作已完成”；只有货币行时账本行已经交代。
  if (cappedNames(r.grants).length > 0 || droppedMoney) return null;
  const what = DONE_OF.get(r.operation);
  return what === undefined ? { kind: "asset_ok" } : { kind: "done", what };
}

/**
 * 成功结果：内容一行，有整笔被截掉的奖励再加一行说明原因（总指挥 2026-12-26）。
 * 到手清单里的货币行不显示：货币一律由账本行写（P2-C12b 客户端合同），否则重复。
 */
function assetEntries(result: AssetCommandResult, isCurrency: (id: string) => boolean): readonly Entry[] {
  if (result.result === AssetResult.UNSPECIFIED) return [];
  if (result.result !== AssetResult.SUCCESS) return [["system", { kind: "asset_failed", reasonKey: describeError(result.errorCode).copyKey }]];
  const grants = result.grants.filter((g) => !isCurrency(g.refId));
  const r = { ...result, grants };
  const body = successBody(r, grants.length === 0 && result.grants.length > 0);
  const capped = cappedNames(r.grants);
  return [...(body === null ? [] : [["system", body] as Entry]), ...(capped.length === 0 ? [] : [["system", { kind: "grant_capped", names: capped }] as Entry])];
}

const REASONS: ReadonlyMap<WalletEntryReason, ChatWalletReason> = new Map([
  [WalletEntryReason.KILL, "kill"],
  [WalletEntryReason.QUEST_REWARD, "quest_reward"],
  [WalletEntryReason.TUTORIAL_REWARD, "tutorial_reward"],
  [WalletEntryReason.SHOP_BUY, "shop_buy"],
  [WalletEntryReason.SHOP_BUY_UNDO, "shop_buy_undo"],
  [WalletEntryReason.SHOP_SELL, "shop_sell"],
  [WalletEntryReason.SHOP_BUYBACK, "shop_buyback"],
  [WalletEntryReason.TELEPORT_FEE, "teleport_fee"],
  [WalletEntryReason.MANUAL_SWITCH_FEE, "manual_switch_fee"],
  [WalletEntryReason.GM_GRANT, "gm_grant"],
  [WalletEntryReason.REVERSAL, "reversal"],
  [WalletEntryReason.COMPENSATION, "compensation"],
]);

/** 一行账本一条消息：方向定正负，原因与来源（击杀的怪物、任务名）跟着走；数额是服务端原值。 */
function ledgerBody(e: WalletEntryView): ChatBody {
  const amount = Number(e.amount);
  const reason = REASONS.get(e.reason);
  const questName = e.sourceNameKey !== "" && hasCopy(e.sourceNameKey) ? lookupCopy(e.sourceNameKey) : undefined;
  return {
    kind: "wallet",
    currencyId: e.currencyId,
    delta: e.direction === WalletDirection.LOSS ? -amount : amount,
    ...(reason === undefined ? {} : { reason }),
    ...(e.reason === WalletEntryReason.KILL && e.counterpartyRef !== "" ? { monster: { kind: "monster", name: "", templateId: e.counterpartyRef } } : {}),
    ...(e.reason === WalletEntryReason.QUEST_REWARD && questName !== undefined ? { questName } : {}),
  };
}

interface Stateful {
  /** 视图同步（推送、整体回复或命令结果里带的）：记下币种，账本行按 entry_id 去重后各写一条。 */
  readonly wallet: (v: AssetViewSync | undefined) => readonly Entry[];
  readonly isCurrency: (id: string) => boolean;
  readonly cultivation: (c: CultivationChanged) => readonly Entry[];
  /** 记下收到的命令结果的 root_event_id（任务修为去重用）。 */
  readonly result: (rootEventId: string) => void;
  /** 技能与功法变化：功法变了返回“已切换为”一条。 */
  readonly skills: (e: SelfSkillsChanged) => readonly Entry[];
  /** 自己身上的效果挂上与移除：被驱散时返回一条（P2-C12 被净化提示）。 */
  readonly effect: (selfId: bigint, ev: WorldEvent) => readonly Entry[];
  /** 任务追踪更新：新出现的任务返回“已接取”一条（巡检 2026-12-29）。 */
  readonly quests: (u: QuestTrackerUpdate) => readonly Entry[];
}

/** 任务名：任务文案表；没有文案时退回任务 ID。 */
function questName(id: string, titleKey: string): string {
  return titleKey !== "" && hasCopy(titleKey) ? lookupCopy(titleKey) : id;
}

/** 状态名：状态文案表；没有文案时退回状态 ID。 */
function statusName(id: string): string {
  const key = `loc.status.${id}.name`;
  return hasCopy(key) ? lookupCopy(key) : id;
}

/** 技能名：技能文案表（世界后加载表，进世界即登记）；没有文案时退回技能 ID。 */
function skillName(id: string): string {
  const key = `loc.skill.${id}.name`;
  return hasCopy(key) ? lookupCopy(key) : id;
}

/** 功法名：取事件里功法列表的文案键，没有文案时退回功法 ID。 */
function manualName(e: SelfSkillsChanged): string {
  const key = e.manuals.find((m) => m.manualId === e.manualId)?.nameKey ?? "";
  return key !== "" && hasCopy(key) ? lookupCopy(key) : e.manualId;
}

function tickEntries(state: WorldState, events: readonly WorldEvent[], s: Stateful): readonly Entry[] {
  if (state.self === null) return [];
  return events.flatMap((ev): readonly Entry[] => {
    if (ev.event.case === "cultivationChanged") return s.cultivation(ev.event.value);
    if (ev.event.case === "selfSkillsChanged") return s.skills(ev.event.value);
    if (ev.event.case === "effectApplied" || ev.event.case === "effectRemoved") return s.effect(state.self?.entityId ?? 0n, ev);
    if (ev.event.case === "questTrackerUpdate") return s.quests(ev.event.value);
    const e = worldEntry(state, ev);
    return e === null ? [] : [e];
  });
}

function entriesOf(message: DownlinkMessage, state: WorldState, s: Stateful): readonly Entry[] {
  const payload = message.envelope.payload;
  switch (payload.case) {
    case "worldTickUpdate":
      return tickEntries(state, payload.value.events, s);
    case "assetCommandResult": {
      s.result(payload.value.rootEventId);
      const ledger = s.wallet(payload.value.views);
      return [...assetEntries(payload.value, s.isCurrency), ...ledger];
    }
    case "assetViewSync":
      // 货币行只来自账本行（P2-C12b）；整体同步不带账本行，只记下币种。
      return s.wallet(payload.value);
    default:
      return [];
  }
}

/** 记住最近多少条命令结果的 root_event_id：修为变化紧跟在结果之后到，留几十条足够（只影响聊天框去重）。 */
const RECENT_RESULTS = 32;
/** 去重记住最近多少条账本行：重发与结果查询只会重放最近的命令，几百条足够。 */
const RECENT_LEDGER = 256;

export function createChatFeed(deps: ChatFeedDeps): ChatFeed {
  let messages: readonly HudChatMessage[] = [];
  let seq = 0;
  const listeners = new Set<() => void>();
  const currencies = new Set<string>();
  let seenEntries: readonly bigint[] = [];
  const wallet = (v: AssetViewSync | undefined): readonly Entry[] => {
    if (v === undefined) return [];
    for (const w of v.wallets) currencies.add(w.currencyId);
    return v.walletEntries.flatMap((e): Entry[] => {
      currencies.add(e.currencyId);
      if (seenEntries.includes(e.entryId)) return [];
      seenEntries = [...seenEntries, e.entryId].slice(-RECENT_LEDGER);
      return [["system", ledgerBody(e)]];
    });
  };
  const isCurrency = (id: string): boolean => id !== "" && currencies.has(id);
  let fullNotice: FullNotice | null = null;
  let recentResults: readonly string[] = [];
  const result = (rootEventId: string): void => {
    if (rootEventId !== "") recentResults = [...recentResults, rootEventId].slice(-RECENT_RESULTS);
  };
  const cultivation = (c: CultivationChanged): readonly Entry[] => {
    const r = cultivationEntries(c, fullNotice, deps.now(), deps.fullIntervalMs, (id) => recentResults.includes(id));
    fullNotice = r.last;
    return r.entries;
  };
  // 当前功法：建流时取世界状态里的，之后跟着 SelfSkillsChanged 走；变了才写一条（装配变化同一事件，不写）。
  let manual: string | null = null;
  const skills = (e: SelfSkillsChanged): readonly Entry[] => {
    const prev = manual;
    manual = e.manualId;
    return prev === null || prev === "" || e.manualId === "" || prev === e.manualId ? [] : [["system", { kind: "manual_switched", name: manualName(e) }]];
  };
  // 自己身上效果的状态 ID（实例 → 状态）：世界状态可能先于聊天把被移除的效果去掉，名字从这里找。
  const selfEffects = new Map<bigint, string>();
  const effect = (selfId: bigint, ev: WorldEvent): readonly Entry[] => {
    if (ev.event.case === "effectApplied") {
      const fx = ev.event.value.effect;
      if (fx !== undefined && fx.targetEntityId === selfId) selfEffects.set(fx.instanceId, fx.statusId);
      return [];
    }
    if (ev.event.case !== "effectRemoved" || ev.event.value.targetEntityId !== selfId) return [];
    const statusId = selfEffects.get(ev.event.value.instanceId);
    selfEffects.delete(ev.event.value.instanceId);
    return ev.event.value.reason === EffectRemoveReason.DISPELLED && statusId !== undefined ? [["combat", { kind: "dispelled", name: statusName(statusId) }]] : [];
  };
  // 已知任务：进世界的快照里的算已有；之后追踪更新里新出现的写“已接取”，领奖或放弃后移除的忘掉。
  let knownQuests: ReadonlySet<string> | null = null;
  const quests = (u: QuestTrackerUpdate): readonly Entry[] => {
    const known = knownQuests ?? new Set<string>();
    const fresh = u.upserts.filter((q) => !known.has(q.questId));
    const removed = new Set(u.removedQuestIds);
    knownQuests = new Set([...[...known].filter((id) => !removed.has(id)), ...u.upserts.map((q) => q.questId)]);
    return fresh.map((q): Entry => ["system", { kind: "quest_accepted", name: questName(q.questId, q.titleKey) }]);
  };
  const off = deps.subscribeDownlink((message) => {
    const state = deps.readState();
    if (message.envelope.payload.case === "worldSnapshot" || (knownQuests === null && state.self !== null)) knownQuests = new Set((state.self?.quests ?? []).map((q) => q.questId));
    if (manual === null && state.self !== null) manual = state.self.manualId;
    for (const fx of state.self?.effects ?? []) selfEffects.set(fx.instanceId, fx.statusId);
    const entries = entriesOf(message, state, { wallet, isCurrency, cultivation, result, skills, effect, quests });
    if (entries.length === 0) return;
    const added = entries.map(([channel, body]): HudChatMessage => {
      seq += 1;
      return { seq, channel, body };
    });
    messages = [...messages, ...added].slice(-deps.max);
    listeners.forEach((l) => l());
  });
  return {
    get: () => messages,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    dispose: () => {
      off();
      listeners.clear();
    },
  };
}
