// 聊天框（DEC-2026-167 PC 布局左下）的展示数据。P2 还没有聊天协议：消息只在本地由服务端事件生成
// （世界侧 world/chat-source.ts），HUD 按种类套文案。全是普通数据，HUD 不引用状态层与协议。
import type { HudTargetKind } from "./hud-types";

/** 消息分类：系统（修为、资产、钱包）与战斗（伤害、击杀）。综合页显示全部，系统页只显示系统类。 */
export type ChatChannel = "system" | "combat";

/** 消息里提到的对象；名字按目标框同一规则取文案（怪物按模板）。 */
export interface ChatActor {
  readonly kind: HudTargetKind;
  readonly name: string;
  readonly templateId: string;
}

/** 结果到手清单里的一项（名字已按文案表解出，数量是服务端原值）。 */
export interface ChatGrant {
  readonly name: string;
  readonly amount: number;
}

export type ChatDone = "loadout_saved" | "sorted" | "claim_empty" | "locked" | "unlocked" | "deposited" | "withdrawn" | "discarded" | "sold";

export type ChatBody =
  | { readonly kind: "damage_out"; readonly target: ChatActor | null; readonly amount: number }
  | { readonly kind: "damage_in"; readonly source: ChatActor | null; readonly amount: number }
  | { readonly kind: "kill"; readonly target: ChatActor | null }
  | { readonly kind: "defeated"; readonly source: ChatActor | null }
  | { readonly kind: "cultivation"; readonly amount: number }
  /** 境界节点提升（服务端 realmNodeChanged），node 为提升到的节点号。 */
  | { readonly kind: "realm_up"; readonly node: number }
  /** 修为已满、需突破：入账被封顶截掉时提示（P2-B09c；同一节点内按 hud-config 的间隔节流）。 */
  | { readonly kind: "cultivation_full" }
  | { readonly kind: "asset_ok" }
  /** 接取了任务（巡检 2026-12-29）：任务名取追踪更新的文案键。 */
  | { readonly kind: "quest_accepted"; readonly name: string }
  | { readonly kind: "bought"; readonly items: readonly ChatGrant[] }
  | { readonly kind: "buy_undone"; readonly refund: readonly ChatGrant[] }
  | { readonly kind: "obtained"; readonly items: readonly ChatGrant[] }
  /** 奖励被上限整笔截掉（RewardGrant.capped 且 amount 0）：说明原因，不写“×0”（总指挥 2026-12-26）。names 已按文案表解出。 */
  | { readonly kind: "grant_capped"; readonly names: readonly string[] }
  | { readonly kind: "equipped"; readonly name: string }
  | { readonly kind: "manual_switched"; readonly name: string }
  /** 常用资产命令成功、没有到手清单时的专门文案（总指挥 2026-12-26，替代笼统的“操作已完成”）。 */
  | { readonly kind: "done"; readonly what: ChatDone }
  /** 切换功法后新功法下不合规、被卸下的技能（AssetCommandResult.loadout_removed_skill_ids，按原槽位顺序）；names 已按文案表解出。 */
  | { readonly kind: "loadout_removed"; readonly names: readonly string[] }
  /** 自己身上的状态被驱散或解除（P2-C12 被净化提示）；name 是状态名。 */
  | { readonly kind: "dispelled"; readonly name: string }
  | { readonly kind: "unequipped"; readonly name: string }
  /** reasonKey：主文案表里的错误文案键（net/errors 的 describeError）。 */
  | { readonly kind: "asset_failed"; readonly reasonKey: string }
  /**
   * 钱包变动：一行账本一条（AssetViewSync.wallet_entries，P2-C12b）；delta 正为获得、负为消耗。
   * reason 是账本原因（没有时只写获得或消耗）；击杀带怪物（模板 ID），任务奖励带解出的任务名（查不到文案时没有）。
   */
  | { readonly kind: "wallet"; readonly currencyId: string; readonly delta: number; readonly reason?: ChatWalletReason; readonly monster?: ChatActor; readonly questName?: string };

/** 钱包账本行的原因（WalletEntryReason，P2-C12b）。 */
export type ChatWalletReason =
  | "kill"
  | "quest_reward"
  | "tutorial_reward"
  | "shop_buy"
  | "shop_buy_undo"
  | "shop_sell"
  | "shop_buyback"
  | "teleport_fee"
  | "manual_switch_fee"
  | "gm_grant"
  | "reversal"
  | "compensation";

export interface HudChatMessage {
  /** 递增序号（列表的 key）。 */
  readonly seq: number;
  readonly channel: ChatChannel;
  readonly body: ChatBody;
}

/** 世界侧给 HUD 的消息源：get 取当前列表（新的在后），subscribe 收变化。 */
export interface HudChatFeed {
  get(): readonly HudChatMessage[];
  subscribe(listener: () => void): () => void;
}
