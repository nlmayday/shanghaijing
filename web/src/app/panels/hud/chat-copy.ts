// 聊天框消息的文案：按消息种类套 HUD 文案表；对象名与目标框同一规则；资产失败原因取主文案表的错误文案。
import { hasCopy, lookupCopy } from "../../../i18n";
import { hasHudCopy, lookupHudCopy, th } from "../../../i18n/hud";
import { realmNodeLabel } from "../../../i18n/realm";
import type { ChatActor, ChatBody, ChatDone, ChatGrant } from "./chat-types";
import { targetDisplayName } from "./hud-model";

/** 专门文案的键（th 要字面量键）。 */
const DONE_KEY = {
  loadout_saved: "loc.ui.hud.chat.msg.done.loadout_saved",
  sorted: "loc.ui.hud.chat.msg.done.sorted",
  claim_empty: "loc.ui.hud.chat.msg.done.claim_empty",
  locked: "loc.ui.hud.chat.msg.done.locked",
  unlocked: "loc.ui.hud.chat.msg.done.unlocked",
  deposited: "loc.ui.hud.chat.msg.done.deposited",
  withdrawn: "loc.ui.hud.chat.msg.done.withdrawn",
  discarded: "loc.ui.hud.chat.msg.done.discarded",
  sold: "loc.ui.hud.chat.msg.done.sold",
} as const satisfies Record<ChatDone, string>;

const actorName = (actor: ChatActor | null): string => (actor === null ? th("loc.ui.hud.chat.someone") : targetDisplayName(actor));

function currencyName(id: string): string {
  const key = `loc.ui.hud.chat.currency.${id}`;
  return hasHudCopy(key) ? lookupHudCopy(key) : id;
}

/** 物品写“名 ×数量”，退还的货币写“名 数额”。 */
const itemsText = (items: readonly ChatGrant[]): string => items.map((g) => th("loc.ui.hud.chat.grant_item", { name: g.name, amount: g.amount })).join(th("loc.ui.hud.chat.grant_sep"));
const moneyText = (items: readonly ChatGrant[]): string => items.map((g) => th("loc.ui.hud.chat.grant_money", { name: g.name, amount: g.amount })).join(th("loc.ui.hud.chat.grant_sep"));

const reasonText = (key: string): string => (hasCopy(key) ? lookupCopy(key) : lookupCopy("loc.err.unknown"));

export function chatText(body: ChatBody): string {
  switch (body.kind) {
    case "damage_out":
      return th("loc.ui.hud.chat.msg.damage_out", { target: actorName(body.target), amount: body.amount });
    case "damage_in":
      return th("loc.ui.hud.chat.msg.damage_in", { source: actorName(body.source), amount: body.amount });
    case "kill":
      return th("loc.ui.hud.chat.msg.kill", { target: actorName(body.target) });
    case "defeated":
      return th("loc.ui.hud.chat.msg.defeated", { source: actorName(body.source) });
    case "cultivation":
      return th("loc.ui.hud.chat.msg.cultivation", { amount: body.amount });
    case "realm_up":
      return th("loc.ui.hud.chat.msg.realm_up", { realm: realmNodeLabel(body.node) });
    case "cultivation_full":
      return th("loc.ui.hud.chat.msg.cultivation_full");
    case "quest_accepted":
      return th("loc.ui.hud.chat.msg.quest_accepted", { name: body.name });
    case "asset_ok":
      return th("loc.ui.hud.chat.msg.asset_ok");
    case "bought":
      return th("loc.ui.hud.chat.msg.bought", { items: itemsText(body.items) });
    case "buy_undone":
      return body.refund.length === 0 ? th("loc.ui.hud.chat.msg.buy_undone_plain") : th("loc.ui.hud.chat.msg.buy_undone", { items: moneyText(body.refund) });
    case "done":
      return th(DONE_KEY[body.what]);
    case "manual_switched":
      return th("loc.ui.hud.chat.msg.manual_switched", { name: body.name });
    case "dispelled":
      return th("loc.ui.hud.chat.msg.dispelled", { name: body.name });
    case "loadout_removed":
      return th("loc.ui.hud.chat.msg.loadout_removed", { names: body.names.join(th("loc.ui.hud.chat.grant_sep")) });
    case "equipped":
      return th("loc.ui.hud.chat.msg.equipped", { name: body.name });
    case "unequipped":
      return th("loc.ui.hud.chat.msg.unequipped", { name: body.name });
    case "obtained":
      return th("loc.ui.hud.chat.msg.obtained", { items: itemsText(body.items) });
    case "grant_capped":
      return th("loc.ui.hud.chat.msg.grant_capped", { names: body.names.join(th("loc.ui.hud.chat.grant_sep")) });
    case "asset_failed":
      return th("loc.ui.hud.chat.msg.asset_failed", { reason: reasonText(body.reasonKey) });
    case "wallet":
      return walletText(body);
  }
}

type WalletBody = Extract<ChatBody, { kind: "wallet" }>;

/** 账本行的原因短语：击杀带怪物名，任务奖励带任务名（没有任务名用通用短语）；没有原因返回 null。 */
function walletReasonText(body: WalletBody): string | null {
  if (body.reason === undefined) return null;
  if (body.reason === "kill") return th("loc.ui.hud.chat.wallet_reason.kill", { name: actorName(body.monster ?? null) });
  if (body.reason === "quest_reward") return body.questName === undefined ? th("loc.ui.hud.chat.wallet_reason.quest_reward_plain") : th("loc.ui.hud.chat.wallet_reason.quest_reward", { name: body.questName });
  return th(`loc.ui.hud.chat.wallet_reason.${body.reason}`);
}

/** 钱包一行：有原因写“原因，获得 灵石 +N”，没有只写“获得 灵石 +N”（消耗同理）。 */
function walletText(body: WalletBody): string {
  const currency = currencyName(body.currencyId);
  const amount = Math.abs(body.delta);
  const reason = walletReasonText(body);
  const gain = body.delta >= 0;
  if (reason === null) return th(gain ? "loc.ui.hud.chat.msg.wallet_gain" : "loc.ui.hud.chat.msg.wallet_spend", { currency, amount });
  return th(gain ? "loc.ui.hud.chat.msg.wallet_gain_for" : "loc.ui.hud.chat.msg.wallet_spend_for", { reason, currency, amount });
}
