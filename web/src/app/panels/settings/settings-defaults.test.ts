import { describe, expect, it } from "vitest";
import renderConfig from "../../../world/render-config.json";
import defaults from "./settings-defaults.json";
import { defaultFrom, SETTING_DEFS, settingDef } from "./settings-model";

// 总指挥裁决（P2-C11）：默认值全部放配置文件（客户端表现配置，标占位、待设计确认），组件里不写死。
describe("设置默认值配置", () => {
  it("每一项的默认值都来自 settings-defaults.json，配置里不多不少", () => {
    expect(defaults.placeholder).toBe(true);
    expect(Object.keys(defaults.values).sort()).toEqual(SETTING_DEFS.map((d) => d.id).sort());
    for (const def of SETTING_DEFS) expect(def.defaultValue, def.id).toEqual(defaults.values[def.id as keyof typeof defaults.values]);
  });

  it("配置里的值类型不对时报错，不静默放行", () => {
    expect(() => defaultFrom({ quality: 3 }, "quality", "string")).toThrow(/quality/u);
    expect(() => defaultFrom({}, "auto_attack", "boolean")).toThrow(/auto_attack/u);
  });

  it("镜头页的镜头档位：选项取渲染配置的预设，默认是渲染配置的默认档，标“试用”", () => {
    const def = settingDef("camera_preset");
    expect(def.category).toBe("camera");
    expect(def.scope).toBe("device");
    expect(def.trial).toBe(true);
    expect(def.kind === "choice" ? def.options : []).toEqual(Object.keys(renderConfig.cameraPresets));
    expect(def.defaultValue).toBe(renderConfig.cameraPreset);
  });
});
