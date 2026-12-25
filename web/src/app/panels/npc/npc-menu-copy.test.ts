// NPC 菜单里的不可用原因（总指挥 2026-12-08）：行尾一个短标签，完整原因进悬停提示；
// 打开菜单不涉及资产，所有提示都不写“物品和灵石没有变化”。
import { describe, expect, it } from "vitest";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { t } from "../../../i18n";
import { blockCopy, NPC_SOON, npcErrorText } from "./npc-menu-copy";

const CODES = [
  ErrorCode.WORLD_NPC_OUT_OF_RANGE,
  ErrorCode.WORLD_IN_COMBAT,
  ErrorCode.WORLD_ENTITY_DEAD,
  ErrorCode.WORLD_CHANNELING,
  ErrorCode.ASSET_PENDING,
  ErrorCode.WORLD_BUSY,
  ErrorCode.WORLD_TARGET_NOT_FOUND,
  ErrorCode.UNSPECIFIED,
];

describe("NPC 菜单的不可用原因", () => {
  it("每个错误码都有短标签（不超过 4 个字）和完整原因，都不提资产", () => {
    for (const code of CODES) {
      const c = blockCopy(code);
      expect(c.tag.length, String(code)).toBeGreaterThan(0);
      expect([...c.tag].length, c.tag).toBeLessThanOrEqual(4);
      expect(c.text, String(code)).not.toMatch(/物品|灵石/u);
    }
  });

  it("战斗中、太远各是什么", () => {
    expect(blockCopy(ErrorCode.WORLD_IN_COMBAT).tag).toBe("战斗中");
    expect(blockCopy(ErrorCode.WORLD_NPC_OUT_OF_RANGE).text).toBe("离 NPC 太远，走近后再试。");
  });

  it("打开失败的错误文案就是完整原因；未开放的服务用全游戏统一的“未开放”小标与说明（WINDOW_SPEC 第 17 节）", () => {
    expect(npcErrorText(ErrorCode.WORLD_NPC_OUT_OF_RANGE)).toBe("离 NPC 太远，走近后再试。");
    expect(NPC_SOON()).toEqual({ tag: t("loc.ui.common.unopened.tag"), text: t("loc.ui.common.unopened.text") });
    expect(npcErrorText(ErrorCode.UNSPECIFIED)).toBe("没有收到回应，请重试。");
    expect(NPC_SOON().text).not.toMatch(/物品|灵石/u);
  });
});
