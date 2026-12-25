import { describe, expect, it } from "vitest";
import combat from "../../../world/input/combat-config.json";
import hudConfig from "../hud/hud-config.json";
import { keyLabel, SHORTCUT_ROWS, shortcutRows } from "./hotkeys";
import assetWindows from "../../../world/asset-windows.json";

// 总指挥要求（P2-C11）：操作页的快捷键只读列表，键位读现有配置，与 HUD 上显示的一致；改键 P2 不做。
describe("快捷键只读列表", () => {
  it("键名显示：字母、数字、空格、Esc、方向键", () => {
    expect(keyLabel("KeyH")).toBe("H");
    expect(keyLabel("Digit3")).toBe("3");
    expect(keyLabel("Space")).toBe("Space");
    expect(keyLabel("Escape")).toBe("Esc");
    expect(keyLabel("ArrowUp")).toBe("↑");
  });

  it("列出移动、普攻、技能 1–8、回城、地图、背包、角色、取消目标", () => {
    expect(SHORTCUT_ROWS.map((r) => r.id)).toEqual(["move", "attack", ...Array.from({ length: 8 }, (_, i) => `skill_${i + 1}`), "recall", "map", "bag", "character", "realm", "quest", "cycle_target", "interact", "cancel_target"]);
  });

  it("回城 H、地图 M 已接上，不标“即将开放”；背包、角色跟游戏页窗口开关走（关着才标）", () => {
    const soonOf = (id: string): boolean => SHORTCUT_ROWS.find((r) => r.id === id)?.comingSoon === true;
    expect(soonOf("recall")).toBe(false);
    expect(soonOf("map")).toBe(false);
    expect(soonOf("bag")).toBe(!assetWindows.bag);
    expect(soonOf("character")).toBe(!assetWindows.character);
    expect(soonOf("realm")).toBe(!assetWindows.realm);
    expect(soonOf("quest")).toBe(!assetWindows.quest);
    expect(shortcutRows({ ...assetWindows, bag: false }).find((r) => r.id === "bag")?.comingSoon).toBe(true);
  });

  it("键位读战斗输入配置", () => {
    const keys = (id: string): readonly string[] => SHORTCUT_ROWS.find((r) => r.id === id)?.keys ?? [];
    expect(keys("attack")).toEqual(combat.attackKeys);
    expect(keys("skill_1")).toEqual([combat.skillKeys[0]]);
    expect(keys("recall")).toEqual(combat.recallKeys);
    expect(keys("cancel_target")).toEqual(combat.cancelKeys);
    expect(keys("cycle_target")).toEqual(combat.cycleKeys);
  });

  it("和 HUD 技能栏、回城按钮上显示的键名一致", () => {
    const labels = (id: string): readonly string[] => (SHORTCUT_ROWS.find((r) => r.id === id)?.keys ?? []).map(keyLabel);
    expect(labels("attack")).toContain(hudConfig.keyLabels.basic);
    for (let i = 1; i <= 8; i += 1) expect(labels(`skill_${i}`), `s${i}`).toContain(hudConfig.keyLabels[`s${i}` as keyof typeof hudConfig.keyLabels]);
    expect(labels("recall")).toContain(hudConfig.keyLabels.recall);
    expect(labels("map")).toContain(hudConfig.keyLabels.map);
  });
});
