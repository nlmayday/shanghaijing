import { describe, expect, it } from "vitest";
import "../i18n/hud"; // 世界里 HUD 分包先于奖励消息加载，HUD 文案表此时已登记进主表。
import { grantName } from "./world-assets";

// 2026-12-26 走查：MQ101 交付的奖励行显示成“获得 loc.ui.hud.exp.label ×25、loc.eco.currency.spirit_stone ×10”。
// 服务端给的 name_key 可能是货币（currencies.yaml 的 display_name_key）或 HUD 文案（修为），都要能显示成中文。
describe("奖励行的名字", () => {
  it("货币名：五种货币的 display_name_key 都有中文", () => {
    expect(grantName("", "loc.eco.currency.spirit_stone")).toBe("灵石");
    expect(grantName("", "loc.eco.currency.xuan_jade")).toBe("玄玉");
    expect(grantName("", "loc.eco.currency.guild_contribution")).toBe("宗门贡献");
    expect(grantName("", "loc.eco.currency.ranger_reputation")).toBe("游侠声望");
    expect(grantName("", "loc.eco.currency.soul_essence")).toBe("灵粹");
  });

  it("修为：HUD 文案表里的键也能查到", () => {
    expect(grantName("", "loc.ui.hud.exp.label")).toBe("修为");
  });

  it("哪张表都没有的键原样显示", () => {
    expect(grantName("", "cfg.unknown")).toBe("cfg.unknown");
  });
});
