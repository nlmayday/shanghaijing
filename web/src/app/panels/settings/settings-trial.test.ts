import { describe, expect, it } from "vitest";
import { settingDef } from "./settings-model";

// 总指挥裁决（2026-12-02）：队友特效不透明度在有敌我数据前不生效，标“试用”；选中后自动普攻先接上、标“试用”。
describe("试用项", () => {
  it("队友特效不透明度、选中后自动普攻、镜头远近标“试用”", () => {
    for (const id of ["ally_fx_opacity", "auto_attack", "camera_preset"]) expect(settingDef(id).trial, id).toBe(true);
  });
});
