// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { DEFAULT_BINDINGS } from "../../keymap/keymap";
import config from "./hud-config.json";
import { DEFAULT_HUD_KEYS, HudKeysContext, hudKeysOf } from "./hud-keys";
import { KeyLabel } from "./KeyLabel";

afterEach(cleanup);

// HUD 上显示的键位跟着改键走（UI-SET-002）：技能栏角标、技能提示、回城与地图按钮、系统按钮角标。
describe("HUD 键位文字", () => {
  it("缺省键位得到的文字与 hud-config.json 一致（样张与测试不受影响）", () => {
    expect(hudKeysOf(DEFAULT_BINDINGS)).toEqual(DEFAULT_HUD_KEYS);
    expect(DEFAULT_HUD_KEYS.slots).toEqual(config.keyLabels);
    expect(DEFAULT_HUD_KEYS.system).toEqual(config.systemKeys);
  });

  it("改键后：普攻、技能位、回城、地图、角色、背包、境界、任务的文字跟着变；没开放的系统按钮照旧", () => {
    const k = hudKeysOf({ ...DEFAULT_BINDINGS, attack: ["KeyF"], skill_2: ["KeyZ"], recall: ["KeyG"], map: ["F2"], bag: ["KeyI"], realm: ["KeyV"] });
    expect(k.slots).toMatchObject({ basic: "F", s2: "Z", recall: "G", map: "F2" });
    expect(k.system).toMatchObject({ "sys-bag": "I", "sys-skills": "V", "sys-character": "C", "sys-friends": config.systemKeys["sys-friends"] });
  });

  it("技能栏角标读上下文", () => {
    const keys = hudKeysOf({ ...DEFAULT_BINDINGS, skill_1: ["KeyZ"] });
    const { container } = render(
      <HudKeysContext.Provider value={keys}>
        <KeyLabel slot="s1" />
      </HudKeysContext.Provider>,
    );
    expect(container.textContent).toBe("Z");
  });
});
