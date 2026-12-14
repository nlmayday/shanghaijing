import { describe, expect, it } from "vitest";
import { th } from "../../../i18n/hud";
import { chatText } from "./chat-copy";

describe("聊天框资产消息文案（总指挥 2026-12-14：写具体内容）", () => {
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
});
