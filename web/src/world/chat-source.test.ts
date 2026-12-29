import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { AssetCommandResultSchema, AssetResult, AssetViewSyncSchema, WalletDirection, WalletEntryReason, WalletEntryViewSchema } from "../gen/shj/v1/asset_pb";
import { SourceClass } from "../gen/shj/v1/asset_types_pb";
import { EnvelopeSchema, type Envelope } from "../gen/shj/v1/common_pb";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import { DamageDealtSchema, EffectAppliedSchema, EffectRemovedSchema, EffectRemoveReason, EntityDiedSchema, LifeState } from "../gen/shj/v1/world_combat_pb";
import { ManualDisplaySchema, SelfSkillsChangedSchema, SelfStateSchema, WorldEventSchema } from "../gen/shj/v1/world_pb";
import { CultivationChangedSchema, QuestTrackerUpdateSchema, QuestTrackSchema, RealmNodeChangedSchema } from "../gen/shj/v1/world_progress_pb";
import type { DownlinkMessage } from "../net";
import { describeError } from "../net";
import { lookupCopy } from "../i18n";
import { createWorldStore } from "../state/world";
import { appearance, SELF_ID, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "../state/world/testing/fixtures";
import "../i18n/hud"; // 世界里 HUD 分包先于聊天消息加载，HUD 文案表（如“修为”）此时已登记进主表。
import { createChatFeed } from "./chat-source";
import { AssetOperation, ItemLocation } from "../gen/shj/v1/asset_types_pb";

const FULL_INTERVAL_MS = 300_000;

function setup(max = 10) {
  const store = createWorldStore(TEST_PARAMS);
  store.applyEnvelope(snapshotEnvelope(100, [appearance(7n)], { self: create(SelfStateSchema, { entityId: SELF_ID, lifeState: LifeState.ALIVE, manualId: "zyw_jin" }) }), 0);
  const listeners = new Set<(m: DownlinkMessage) => void>();
  let nowMs = 1_000;
  const feed = createChatFeed({
    subscribeDownlink: (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    readState: () => store.get(),
    max,
    fullIntervalMs: FULL_INTERVAL_MS,
    now: () => nowMs,
  });
  const push = (envelope: Envelope, kind: DownlinkMessage["kind"] = "push"): void => listeners.forEach((l) => l({ kind, requestId: "", envelope: envelope as DownlinkMessage["envelope"] }));
  const advance = (ms: number): void => {
    nowMs += ms;
  };
  return { feed, push, listeners, advance, store };
}

const cultivated = (delta: bigint, capped: boolean, realmNode = 4) =>
  events({ event: { case: "cultivationChanged", value: create(CultivationChangedSchema, { delta, capped, state: { realmNode, cultivation: 3500n, cultivationRequired: 3500n, cultivationFull: capped } }) } });

const sync = (v: Parameters<typeof create<typeof AssetViewSyncSchema>>[1]) => create(EnvelopeSchema, { payload: { case: "assetViewSync", value: create(AssetViewSyncSchema, v) } });

const ledger = (entryId: bigint, direction: WalletDirection, amount: bigint, reason: WalletEntryReason, extra: { counterpartyRef?: string; sourceNameKey?: string } = {}) =>
  create(WalletEntryViewSchema, { entryId, currencyId: "spirit_stone", direction, amount, reason, ...extra });

const events = (...list: Parameters<typeof create<typeof WorldEventSchema>>[1][]) => updateEnvelope(101, { events: list.map((e) => create(WorldEventSchema, e)) });

describe("聊天框本地消息（DEC-2026-167）：只取服务端事件，不造数据", () => {
  it("自己造成与受到的伤害、击杀与被击败进战斗类", () => {
    const { feed, push } = setup();
    push(
      events(
        { event: { case: "damageDealt", value: create(DamageDealtSchema, { sourceEntityId: SELF_ID, targetEntityId: 7n, hpDamage: 12n }) } },
        { event: { case: "damageDealt", value: create(DamageDealtSchema, { sourceEntityId: 7n, targetEntityId: SELF_ID, hpDamage: 5n }) } },
        { event: { case: "damageDealt", value: create(DamageDealtSchema, { sourceEntityId: 8n, targetEntityId: 7n, hpDamage: 9n }) } },
        { event: { case: "entityDied", value: create(EntityDiedSchema, { entityId: 7n, killerEntityId: SELF_ID }) } },
        { event: { case: "entityDied", value: create(EntityDiedSchema, { entityId: SELF_ID, killerEntityId: 7n }) } },
      ),
    );
    const actor = { kind: "monster", name: "e7", templateId: "mon_test" };
    expect(feed.get().map((m) => [m.channel, m.body])).toEqual([
      ["combat", { kind: "damage_out", target: actor, amount: 12 }],
      ["combat", { kind: "damage_in", source: actor, amount: 5 }],
      ["combat", { kind: "kill", target: actor }],
      ["combat", { kind: "defeated", source: actor }],
    ]);
  });

  it("来源为 0（ISS-366：出手者、击杀者在你视野外）：受伤与被击败照常记，来源写空（显示“某人”）", () => {
    const { feed, push } = setup();
    push(
      events(
        { event: { case: "damageDealt", value: create(DamageDealtSchema, { sourceEntityId: 0n, targetEntityId: SELF_ID, hpDamage: 5n }) } },
        { event: { case: "entityDied", value: create(EntityDiedSchema, { entityId: SELF_ID, killerEntityId: 0n }) } },
      ),
    );
    expect(feed.get().map((m) => [m.channel, m.body])).toEqual([
      ["combat", { kind: "damage_in", source: null, amount: 5 }],
      ["combat", { kind: "defeated", source: null }],
    ]);
  });

  it("境界节点提升进系统类，写提升到的节点号（玩家看得出修为清零是因为突破了）", () => {
    const { feed, push } = setup();
    push(events({ event: { case: "realmNodeChanged", value: create(RealmNodeChangedSchema, { fromNode: 1, toNode: 2 }) } }));
    expect(feed.get().map((m) => [m.channel, m.body])).toEqual([["system", { kind: "realm_up", node: 2 }]]);
  });

  // P2-C12 被净化提示：自己身上的状态被驱散或解除（EffectRemoved 的 DISPELLED）写一条战斗类消息，名字取状态文案表；
  // 到期、替换、打空等别的原因不写；别人身上的不写。世界状态可能先于聊天把效果去掉，名字从之前见过的效果里找。
  it("自己身上的状态被驱散写“已被驱散”；到期不写；别人的不写；世界状态先去掉效果也认得名字", () => {
    const { feed, push, store } = setup();
    const applied = events(
      { event: { case: "effectApplied", value: create(EffectAppliedSchema, { effect: { instanceId: 11n, targetEntityId: SELF_ID, statusId: "stun" } }) } },
      { event: { case: "effectApplied", value: create(EffectAppliedSchema, { effect: { instanceId: 12n, targetEntityId: SELF_ID, statusId: "fear" } }) } },
      { event: { case: "effectApplied", value: create(EffectAppliedSchema, { effect: { instanceId: 13n, targetEntityId: 7n, statusId: "stun" } }) } },
    );
    store.applyEnvelope(applied, 10);
    push(applied);
    const removed = events(
      { event: { case: "effectRemoved", value: create(EffectRemovedSchema, { instanceId: 11n, targetEntityId: SELF_ID, reason: EffectRemoveReason.DISPELLED }) } },
      { event: { case: "effectRemoved", value: create(EffectRemovedSchema, { instanceId: 12n, targetEntityId: SELF_ID, reason: EffectRemoveReason.EXPIRED }) } },
      { event: { case: "effectRemoved", value: create(EffectRemovedSchema, { instanceId: 13n, targetEntityId: 7n, reason: EffectRemoveReason.DISPELLED }) } },
    );
    store.applyEnvelope(removed, 20);
    push(removed);
    expect(feed.get().map((m) => [m.channel, m.body])).toEqual([["combat", { kind: "dispelled", name: lookupCopy("loc.status.stun.name") }]]);
  });

  it("节点下降或不变不写境界提升", () => {
    const { feed, push } = setup();
    push(events({ event: { case: "realmNodeChanged", value: create(RealmNodeChangedSchema, { fromNode: 2, toNode: 2 }) } }));
    expect(feed.get()).toEqual([]);
  });

  // 任务奖励的修为：玩家自己交任务时结果的奖励行已写“获得 修为 ×N”，随后的 CultivationChanged（QUEST，root_event_id 与该结果相同）不再写“修为增加”；
  // 自动交付没有结果，root_event_id 对不上任何结果，照写（后端 2026-12-26）。
  it("任务来源的修为：对得上最近结果的 root_event_id 才不写；对不上（自动交付）照写；封顶提示照常", () => {
    const { feed, push } = setup();
    push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS, operation: AssetOperation.QUEST_SUBMIT, rootEventId: "ev-submit" }) } }));
    const before = feed.get().length;
    push(events({ event: { case: "cultivationChanged", value: create(CultivationChangedSchema, { delta: 25n, sourceClass: SourceClass.QUEST, rootEventId: "ev-submit" }) } }));
    expect(feed.get()).toHaveLength(before);
    push(events({ event: { case: "cultivationChanged", value: create(CultivationChangedSchema, { delta: 40n, sourceClass: SourceClass.QUEST, rootEventId: "ev-auto" }) } }));
    expect(feed.get().at(-1)?.body).toEqual({ kind: "cultivation", amount: 40 });
    push(events({ event: { case: "cultivationChanged", value: create(CultivationChangedSchema, { delta: 0n, sourceClass: SourceClass.QUEST, rootEventId: "ev-submit", capped: true, state: { realmNode: 1, cultivationFull: true } }) } }));
    expect(feed.get().at(-1)?.body).toEqual({ kind: "cultivation_full" });
  });

  // RewardGrant.capped（后端 2026-12-26）：整笔被上限截掉时 amount 0、capped true，这一行不显示成“×0”，
  // 另写一行告诉玩家原因（总指挥 2026-12-26）；结果只有被截掉的行时不再写“操作已完成”。
  it("整笔被截掉的奖励行不显示、改写“已达上限”说明；部分截掉的照实际数显示", () => {
    const { feed, push } = setup();
    const grants = [{ nameKey: "loc.ui.hud.exp.label", amount: 0n, capped: true }, { nameKey: "cfg.item.herb", amount: 2n }];
    push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS, operation: AssetOperation.QUEST_SUBMIT, grants }) } }));
    push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS, operation: AssetOperation.QUEST_SUBMIT, grants: [{ nameKey: "loc.ui.hud.exp.label", amount: 0n, capped: true }] }) } }));
    push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS, operation: AssetOperation.QUEST_SUBMIT, grants: [{ nameKey: "cfg.item.herb", amount: 3n, capped: true }] }) } }));
    expect(feed.get().map((m) => m.body)).toEqual([
      { kind: "obtained", items: [{ name: "cfg.item.herb", amount: 2 }] },
      { kind: "grant_capped", names: ["修为"] },
      { kind: "grant_capped", names: ["修为"] },
      { kind: "obtained", items: [{ name: "cfg.item.herb", amount: 3 }] },
    ]);
  });

  // 巡检 2026-12-29（总指挥裁定）：接取任务写“已接取任务「…」”，替代笼统的“操作已完成”。
  // 接取结果不带任务 ID，任务名取随后（或之前）到的追踪更新里新出现的任务；进度更新不再写。
  it("任务追踪里新出现的任务写“已接取”，接取命令的结果本身不写；同一任务的进度更新不重复", () => {
    const { feed, push } = setup();
    const track = (questId: string) => events({ event: { case: "questTrackerUpdate", value: create(QuestTrackerUpdateSchema, { upserts: [create(QuestTrackSchema, { questId, titleKey: `loc.quest.${questId}.title` })] }) } });
    push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS, operation: AssetOperation.QUEST_ACCEPT }) } }));
    push(track("mq_t1"));
    push(track("mq_t1"));
    expect(feed.get().map((m) => [m.channel, m.body])).toEqual([["system", { kind: "quest_accepted", name: "mq_t1" }]]);
  });

  it("修为变化、资产结果、钱包变动进系统类", () => {
    const { feed, push } = setup();
    push(events({ event: { case: "cultivationChanged", value: create(CultivationChangedSchema, { delta: 30n }) } }));
    push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS }) } }));
    push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.REJECTED, errorCode: ErrorCode.INTERNAL }) } }));
    push(create(EnvelopeSchema, { payload: { case: "assetViewSync", value: create(AssetViewSyncSchema, { walletEntries: [ledger(1n, WalletDirection.GAIN, 5n, WalletEntryReason.KILL, { counterpartyRef: "mon_test" })] }) } }));
    expect(feed.get().map((m) => [m.channel, m.body])).toEqual([
      ["system", { kind: "cultivation", amount: 30 }],
      ["system", { kind: "asset_ok" }],
      ["system", { kind: "asset_failed", reasonKey: describeError(ErrorCode.INTERNAL).copyKey }],
      ["system", { kind: "wallet", currencyId: "spirit_stone", delta: 5, reason: "kill", monster: { kind: "monster", name: "", templateId: "mon_test" } }],
    ]);
  });

  // P2-C12b（后端 fde00320）：货币行一律读账本行 wallet_entries，一行一条；余额变化不再自己相减。
  it("钱包：余额推送本身不写消息，只按账本行写；方向决定正负，原因与来源跟着走", () => {
    const { feed, push } = setup();
    push(sync({ wallets: [{ currencyId: "spirit_stone", balance: 100n }] }));
    push(sync({ wallets: [{ currencyId: "spirit_stone", balance: 105n }] }));
    expect(feed.get()).toEqual([]);
    push(sync({ walletEntries: [
      ledger(10n, WalletDirection.GAIN, 8n, WalletEntryReason.QUEST_REWARD, { sourceNameKey: "loc.no_such.quest" }),
      ledger(11n, WalletDirection.LOSS, 3n, WalletEntryReason.TELEPORT_FEE),
      ledger(12n, WalletDirection.GAIN, 2n, WalletEntryReason.UNSPECIFIED),
    ] }));
    expect(feed.get().map((m) => m.body)).toEqual([
      { kind: "wallet", currencyId: "spirit_stone", delta: 8, reason: "quest_reward" },
      { kind: "wallet", currencyId: "spirit_stone", delta: -3, reason: "teleport_fee" },
      { kind: "wallet", currencyId: "spirit_stone", delta: 2 },
    ]);
  });

  it("钱包：任务名取 source_name_key 的文案；查得到才带名字", () => {
    const { feed, push } = setup();
    push(sync({ walletEntries: [ledger(1n, WalletDirection.GAIN, 8n, WalletEntryReason.QUEST_REWARD, { sourceNameKey: "loc.ui.hud.chat.currency.spirit_stone" })] }));
    expect(feed.get().map((m) => m.body)).toEqual([{ kind: "wallet", currencyId: "spirit_stone", delta: 8, reason: "quest_reward", questName: lookupCopy("loc.ui.hud.chat.currency.spirit_stone") }]);
  });

  it("钱包：同一 entry_id 只写一次（命令结果、重发、结果查询、推送都可能带同一行）", () => {
    const { feed, push } = setup();
    const row = ledger(7n, WalletDirection.LOSS, 10n, WalletEntryReason.SHOP_BUY);
    push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS, operation: AssetOperation.SHOP_BUY, grants: [{ refId: "hp_1", nameKey: "cfg.item.hp", amount: 1n }], views: create(AssetViewSyncSchema, { walletEntries: [row] }) }) } }));
    push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS, operation: AssetOperation.SHOP_BUY, grants: [{ refId: "hp_1", nameKey: "cfg.item.hp", amount: 1n }], views: create(AssetViewSyncSchema, { walletEntries: [row] }) }) } }), "response");
    push(sync({ walletEntries: [row] }));
    expect(feed.get().map((m) => m.body)).toEqual([
      { kind: "bought", items: [{ name: "cfg.item.hp", amount: 1 }] },
      { kind: "wallet", currencyId: "spirit_stone", delta: -10, reason: "shop_buy" },
      { kind: "bought", items: [{ name: "cfg.item.hp", amount: 1 }] },
    ]);
  });

  it("到手清单里的货币行不再显示（由账本行写）；只剩货币时不写笼统句", () => {
    const { feed, push } = setup();
    push(sync({ wallets: [{ currencyId: "spirit_stone", balance: 100n }] }));
    const ok = (operation: AssetOperation, grants: { refId: string; nameKey: string; amount: bigint }[], rows: ReturnType<typeof ledger>[]) =>
      push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS, operation, grants, views: create(AssetViewSyncSchema, { walletEntries: rows }) }) } }));
    ok(AssetOperation.QUEST_SUBMIT, [{ refId: "spirit_stone", nameKey: "loc.currency.lingshi", amount: 20n }, { refId: "", nameKey: "cfg.item.herb", amount: 2n }], [ledger(1n, WalletDirection.GAIN, 20n, WalletEntryReason.QUEST_REWARD)]);
    ok(AssetOperation.SHOP_SELL, [{ refId: "spirit_stone", nameKey: "loc.currency.lingshi", amount: 5n }], [ledger(2n, WalletDirection.GAIN, 5n, WalletEntryReason.SHOP_SELL)]);
    ok(AssetOperation.SHOP_BUY_UNDO, [{ refId: "spirit_stone", nameKey: "loc.currency.lingshi", amount: 10n }], [ledger(3n, WalletDirection.GAIN, 10n, WalletEntryReason.SHOP_BUY_UNDO)]);
    expect(feed.get().map((m) => m.body)).toEqual([
      { kind: "obtained", items: [{ name: "cfg.item.herb", amount: 2 }] },
      { kind: "wallet", currencyId: "spirit_stone", delta: 20, reason: "quest_reward" },
      { kind: "wallet", currencyId: "spirit_stone", delta: 5, reason: "shop_sell" },
      { kind: "buy_undone", refund: [] },
      { kind: "wallet", currencyId: "spirit_stone", delta: 10, reason: "shop_buy_undo" },
    ]);
  });

  // 总指挥 2026-12-14：“物品与货币变更已入账”太笼统，按操作写具体内容；名字与数量取结果里的到手清单（grants）。
  it("购买成功写买到了什么；撤销购买写退还了什么；其他带到手清单的写获得了什么；没有清单才用通用句", () => {
    const { feed, push } = setup();
    const ok = (operation: AssetOperation, grants: { nameKey: string; amount: bigint }[]) =>
      push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS, operation, grants }) } }));
    ok(AssetOperation.SHOP_BUY, [{ nameKey: "cfg.item.hp", amount: 1n }]);
    ok(AssetOperation.SHOP_BUY_UNDO, [{ nameKey: "cfg.item.hp", amount: 1n }]);
    ok(AssetOperation.PICKUP, [{ nameKey: "cfg.item.herb", amount: 2n }]);
    ok(AssetOperation.QUEST_ABANDON, []);
    expect(feed.get().map((m) => m.body)).toEqual([
      { kind: "bought", items: [{ name: "cfg.item.hp", amount: 1 }] },
      { kind: "buy_undone", refund: [{ name: "cfg.item.hp", amount: 1 }] },
      { kind: "obtained", items: [{ name: "cfg.item.herb", amount: 2 }] },
      { kind: "asset_ok" },
    ]);
  });

  // 总指挥 2026-12-26：常用的资产命令不落到笼统的“操作已完成”，各写专门文案；界面上自己看得见结果的（挪格、拆分合并、
  // 设置、快捷栏、任务追踪）不写。
  it("常用命令写专门文案；挪格、拆分合并、设置、快捷栏、任务追踪不写", () => {
    const { feed, push } = setup();
    const ok = (operation: AssetOperation) => push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS, operation }) } }));
    for (const op of [AssetOperation.ITEM_MOVE, AssetOperation.STACK_SPLIT, AssetOperation.STACK_MERGE, AssetOperation.SETTINGS_WRITE, AssetOperation.HOTBAR_WRITE, AssetOperation.QUEST_PIN_SET]) ok(op);
    expect(feed.get()).toEqual([]);
    const done = [
      [AssetOperation.SKILL_LOADOUT_SET, "loadout_saved"],
      [AssetOperation.CONTAINER_SORT, "sorted"],
      [AssetOperation.PENDING_CLAIM_TAKE, "claim_empty"],
      [AssetOperation.ITEM_LOCK, "locked"],
      [AssetOperation.ITEM_UNLOCK, "unlocked"],
      [AssetOperation.WAREHOUSE_DEPOSIT, "deposited"],
      [AssetOperation.WAREHOUSE_WITHDRAW, "withdrawn"],
      [AssetOperation.ITEM_DISCARD, "discarded"],
      [AssetOperation.SHOP_SELL, "sold"],
    ] as const;
    for (const [op] of done) ok(op);
    expect(feed.get().map((m) => m.body)).toEqual(done.map(([, what]) => ({ kind: "done", what })));
  });

  // 总指挥 2026-12-15：结果行的物品名先按模板 ID（ref_id）查文案，查不到才用 name_key 兜底。
  it("到手清单的名字：先按 ref_id 查物品文案，查不到用 name_key", () => {
    const { feed, push } = setup();
    push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, {
      result: AssetResult.SUCCESS, operation: AssetOperation.PICKUP,
      grants: [{ refId: "mat_ref_lq", nameKey: "", amount: 1n }, { refId: "no_such_tpl", nameKey: "cfg.item.herb", amount: 2n }],
    }) } }));
    expect(feed.get().map((m) => m.body)).toEqual([{ kind: "obtained", items: [{ name: "青石砂", amount: 1 }, { name: "cfg.item.herb", amount: 2 }] }]);
  });

  it("穿上写“已穿上 X”（取结果里落到穿戴位的实例）；卸下写“已卸下 X”（落回背包的实例）；换装时旧件回背包不影响", () => {
    const { feed, push } = setup();
    const inst = (id: string, location: ItemLocation) => ({ instanceId: id, templateId: `eq_${id}`, nameKey: "", location });
    const ok = (operation: AssetOperation, items: ReturnType<typeof inst>[]) =>
      push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS, operation, views: create(AssetViewSyncSchema, { items }) }) } }));
    ok(AssetOperation.ITEM_EQUIP, [inst("old", ItemLocation.BAG), inst("new", ItemLocation.EQUIPPED)]);
    ok(AssetOperation.ITEM_UNEQUIP, [inst("new", ItemLocation.BAG)]);
    ok(AssetOperation.ITEM_EQUIP, []);
    expect(feed.get().map((m) => m.body)).toEqual([
      { kind: "equipped", name: "loc.item.eq_new.name" },
      { kind: "unequipped", name: "loc.item.eq_new.name" },
      { kind: "asset_ok" },
    ]);
  });

  it("只保留最近 max 条；序号递增；有新消息时通知订阅者；dispose 后不再收", () => {
    const { feed, push, listeners } = setup(2);
    let n = 0;
    feed.subscribe(() => (n += 1));
    for (let i = 1; i <= 3; i += 1) push(events({ event: { case: "cultivationChanged", value: create(CultivationChangedSchema, { delta: BigInt(i) }) } }));
    expect(feed.get().map((m) => m.body)).toEqual([
      { kind: "cultivation", amount: 2 },
      { kind: "cultivation", amount: 3 },
    ]);
    expect(feed.get()[1]!.seq).toBeGreaterThan(feed.get()[0]!.seq);
    expect(n).toBe(3);
    feed.dispose();
    expect(listeners.size).toBe(0);
  });

  it("没有相关事件的下行不产生消息也不通知", () => {
    const { feed, push } = setup();
    let n = 0;
    feed.subscribe(() => (n += 1));
    push(updateEnvelope(101, {}));
    expect(feed.get()).toEqual([]);
    expect(n).toBe(0);
  });
});

// 总指挥 2026-12-15（P2-B09c 之后）：delta 是实际到账；被封顶截掉（capped）时不再只写“修为增加”，
// 提示“修为已满，需突破”。封顶后每杀一只怪都会来一条 capped 事件，同一节点内最多每 5 分钟提示一次，换节点重置。
describe("修为封顶提示（capped）与节流", () => {
  const bodies = (feed: ReturnType<typeof setup>["feed"]) => feed.get().map((m) => [m.channel, m.body]);
  const FULL = ["system", { kind: "cultivation_full" }];

  it("部分被截：写实际到账的增加，并提示已满", () => {
    const { feed, push } = setup();
    push(cultivated(4n, true));
    expect(bodies(feed)).toEqual([["system", { kind: "cultivation", amount: 4 }], FULL]);
  });

  it("整笔被截（delta 0）：不写“修为增加 0”，第一次一定提示已满", () => {
    const { feed, push } = setup();
    push(cultivated(0n, true));
    expect(bodies(feed)).toEqual([FULL]);
  });

  it("没被截且 delta 为 0：什么都不写", () => {
    const { feed, push } = setup();
    push(cultivated(0n, false));
    expect(feed.get()).toEqual([]);
  });

  it("同一节点 5 分钟内不再提示，满 5 分钟再提示一次", () => {
    const { feed, push, advance } = setup();
    push(cultivated(0n, true));
    advance(60_000);
    push(cultivated(0n, true));
    advance(FULL_INTERVAL_MS - 60_000 - 1);
    push(cultivated(0n, true));
    expect(bodies(feed)).toEqual([FULL]);
    advance(1);
    push(cultivated(0n, true));
    expect(bodies(feed)).toEqual([FULL, FULL]);
    advance(1_000);
    push(cultivated(0n, true));
    expect(bodies(feed)).toEqual([FULL, FULL]);
  });

  it("换了节点（突破后）节流重置：新节点刚封顶的那次照样提示", () => {
    const { feed, push, advance } = setup();
    push(cultivated(0n, true, 4));
    advance(1_000);
    push(cultivated(0n, true, 8));
    expect(bodies(feed)).toEqual([FULL, FULL]);
    advance(1_000);
    push(cultivated(0n, true, 8));
    expect(bodies(feed)).toEqual([FULL, FULL]);
  });
});

// 总指挥 2026-12-26：切换功法成功后聊天写“已切换为{功法}”，不写笼统的“操作已完成”。功法以世界下发的 manual_id 变化为准。
describe("切换功法", () => {
  const manuals = [create(ManualDisplaySchema, { manualId: "zyw_jin", nameKey: "loc.manual.zyw_jin.name" }), create(ManualDisplaySchema, { manualId: "zyw_xue", nameKey: "loc.manual.zyw_xue.name" })];
  const skillsChanged = (manualId: string) => events({ event: { case: "selfSkillsChanged", value: create(SelfSkillsChangedSchema, { manualId, manuals }) } });

  it("manual_id 变了：系统类写已切换为新功法（名字取文案）；没变（装配变化）不写", () => {
    const { feed, push } = setup();
    push(skillsChanged("zyw_jin"));
    expect(feed.get()).toEqual([]);
    push(skillsChanged("zyw_xue"));
    expect(feed.get().map((m) => [m.channel, m.body])).toEqual([["system", { kind: "manual_switched", name: "血煞诀" }]]);
  });

  // 后端 2026-12-26（8a1cf006）：切换成功的结果按原槽位顺序列出新功法下不合规、被卸下的技能（loadout_removed_skill_ids）。
  it("切换成功卸下了技能：系统类写已卸下哪些（名字取文案，按原槽位顺序）；没卸下的不写", async () => {
    await import("../i18n/world-copy-late");
    const { feed, push } = setup();
    const switched = (removed: readonly string[]) => create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS, operation: AssetOperation.MANUAL_SWITCH, loadoutRemovedSkillIds: [...removed] }) } });
    push(switched([]));
    expect(feed.get()).toEqual([]);
    push(switched(["qmj_a2", "qmj_a1", "no_such_skill"]));
    expect(feed.get().map((m) => [m.channel, m.body])).toEqual([["system", { kind: "loadout_removed", names: ["御剑突进", "破军斩", "no_such_skill"] }]]);
  });

  it("切换命令的成功结果不再写“操作已完成”", () => {
    const { feed, push } = setup();
    push(create(EnvelopeSchema, { payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { result: AssetResult.SUCCESS, operation: AssetOperation.MANUAL_SWITCH }) } }));
    expect(feed.get()).toEqual([]);
  });
});

