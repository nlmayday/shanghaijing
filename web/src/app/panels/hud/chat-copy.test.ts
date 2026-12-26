import { describe, expect, it } from "vitest";
import { th } from "../../../i18n/hud";
import { chatText } from "./chat-copy";

describe("聊天框资产消息文案（总指挥 2026-12-14：写具体内容）", () => {
  it("境界提升：写“境界提升：炼气中期”，节点名取文案表", () => {
    expect(chatText({ kind: "realm_up", node: 2 })).toBe(th("loc.ui.hud.chat.msg.realm_up", { realm: "炼气中期" }));
  });

  it("购买：购买 一阶归血散 ×1；多件用顿号隔开", () => {
    expect(chatText({ kind: "bought", items: [{ name: "一阶归血散", amount: 1 }] })).toBe(th("loc.ui.hud.chat.msg.bought", { items: "一阶归血散 ×1" }));
    expect(chatText({ kind: "bought", items: [{ name: "甲", amount: 2 }, { name: "乙", amount: 1 }] })).toBe(th("loc.ui.hud.chat.msg.bought", { items: "甲 ×2、乙 ×1" }));
  });

  it("撤销购买：已撤销购买，退还灵石 10；没有退还清单时只写已撤销购买", () => {
    expect(chatText({ kind: "buy_undone", refund: [{ name: "灵石", amount: 10 }] })).toBe(th("loc.ui.hud.chat.msg.buy_undone", { items: "灵石 10" }));
    expect(chatText({ kind: "buy_undone", refund: [] })).toBe(th("loc.ui.hud.chat.msg.buy_undone_plain"));
  });

  it("穿戴：已穿上 月痕青锋；卸下：已卸下 月痕青锋", () => {
    expect(chatText({ kind: "equipped", name: "月痕青锋" })).toBe(th("loc.ui.hud.chat.msg.equipped", { name: "月痕青锋" }));
    expect(chatText({ kind: "unequipped", name: "月痕青锋" })).toBe(th("loc.ui.hud.chat.msg.unequipped", { name: "月痕青锋" }));
  });

  it("获得：获得 灵草 ×2", () => {
    expect(chatText({ kind: "obtained", items: [{ name: "灵草", amount: 2 }] })).toBe(th("loc.ui.hud.chat.msg.obtained", { items: "灵草 ×2" }));
  });

  // 总指挥 2026-12-15：钱包只写变了的币种与变化量，币种用中文名（02_requirements/11 的货币 ID 对照）。
  // 总指挥 2026-12-26：奖励被上限整笔截掉时说明原因，名字已由来源解出；多项用顿号隔开。
  it("被截：修为已达上限，本次未获得", () => {
    expect(chatText({ kind: "grant_capped", names: ["修为"] })).toBe("修为已达上限，本次未获得");
    expect(chatText({ kind: "grant_capped", names: ["修为", "灵粹"] })).toBe("修为、灵粹已达上限，本次未获得");
  });

  it("钱包：获得 灵石 +5；减少写 灵石 -10；五种货币都有中文名", () => {
    expect(chatText({ kind: "wallet", currencyId: "spirit_stone", delta: 5 })).toBe("获得 灵石 +5");
    expect(chatText({ kind: "wallet", currencyId: "spirit_stone", delta: -10 })).toBe("消耗 灵石 -10");
    for (const [id, name] of [["xuan_jade", "玄玉"], ["guild_contribution", "宗门贡献"], ["ranger_reputation", "游侠声望"], ["soul_essence", "灵粹"]]) {
      expect(chatText({ kind: "wallet", currencyId: id ?? "", delta: 1 })).toBe(`获得 ${name ?? ""} +1`);
    }
  });

  // P2-C12b：账本行带原因，写“为什么”；击杀带怪物名，任务奖励带任务名（没有任务名写通用的“任务奖励”）。
  it("钱包账本行：原因在前，击杀写怪物名，任务写任务名", () => {
    expect(chatText({ kind: "wallet", currencyId: "spirit_stone", delta: 3, reason: "kill", monster: { kind: "monster", name: "", templateId: "m101" } })).toBe(
      th("loc.ui.hud.chat.msg.wallet_gain_for", { reason: th("loc.ui.hud.chat.wallet_reason.kill", { name: "青丘狐灵" }), currency: "灵石", amount: 3 }),
    );
    expect(chatText({ kind: "wallet", currencyId: "spirit_stone", delta: 20, reason: "quest_reward", questName: "初入青丘" })).toBe(
      th("loc.ui.hud.chat.msg.wallet_gain_for", { reason: th("loc.ui.hud.chat.wallet_reason.quest_reward", { name: "初入青丘" }), currency: "灵石", amount: 20 }),
    );
    expect(chatText({ kind: "wallet", currencyId: "spirit_stone", delta: 20, reason: "quest_reward" })).toBe(
      th("loc.ui.hud.chat.msg.wallet_gain_for", { reason: th("loc.ui.hud.chat.wallet_reason.quest_reward_plain"), currency: "灵石", amount: 20 }),
    );
    expect(chatText({ kind: "wallet", currencyId: "spirit_stone", delta: -5, reason: "teleport_fee" })).toBe(
      th("loc.ui.hud.chat.msg.wallet_spend_for", { reason: th("loc.ui.hud.chat.wallet_reason.teleport_fee"), currency: "灵石", amount: 5 }),
    );
  });

  it("钱包账本行：每种原因都有文案（不露文案键）", () => {
    const reasons = ["kill", "quest_reward", "tutorial_reward", "shop_buy", "shop_buy_undo", "shop_sell", "shop_buyback", "teleport_fee", "manual_switch_fee", "gm_grant", "reversal", "compensation"] as const;
    for (const reason of reasons) {
      const text = chatText({ kind: "wallet", currencyId: "spirit_stone", delta: 1, reason });
      expect(text, reason).not.toMatch(/loc\./u);
      expect(text, reason).toContain("灵石 +1");
    }
  });
});
