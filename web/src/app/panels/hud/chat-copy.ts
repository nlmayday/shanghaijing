// 聊天框消息的文案：按消息种类套 HUD 文案表；对象名与目标框同一规则；资产失败原因取主文案表的错误文案。
import { hasCopy, lookupCopy } from "../../../i18n";
import { hasHudCopy, lookupHudCopy, th } from "../../../i18n/hud";
import type { ChatActor, ChatBody } from "./chat-types";
import { targetDisplayName } from "./hud-model";

const actorName = (actor: ChatActor | null): string => (actor === null ? th("loc.ui.hud.chat.someone") : targetDisplayName(actor));

function currencyName(id: string): string {
  const key = `loc.ui.hud.chat.currency.${id}`;
  return hasHudCopy(key) ? lookupHudCopy(key) : id;
}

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
    case "asset_ok":
      return th("loc.ui.hud.chat.msg.asset_ok");
    case "asset_failed":
      return th("loc.ui.hud.chat.msg.asset_failed", { reason: reasonText(body.reasonKey) });
    case "wallet":
      return th("loc.ui.hud.chat.msg.wallet", { currency: currencyName(body.currencyId), balance: body.balance });
  }
}
