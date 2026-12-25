// @vitest-environment jsdom
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { settingDef } from "./panels/settings/settings-model";
import { applyDevicePrefs, PREF_OPTIONS, readDevicePrefs } from "./device-prefs";
import { DEVICE_SETTINGS_KEY } from "./panels/settings/settings-store";

// 设备设置作用到页面根节点（UI-SET-003）：字号、对比度、色觉方案、界面动效写成根节点的 data 属性，样式表按属性换变量。
// 首屏也要生效，所以这个模块不带设置清单（体积），选项表与清单一致由这里的测试保证。
const root = () => document.createElement("div");

describe("设备设置 → 页面根节点", () => {
  it("字号 115、130 写 data-font-scale；100 不写（样式表缺省就是 100%）", () => {
    const el = root();
    applyDevicePrefs({ font_scale: "130" }, el);
    expect(el.dataset["fontScale"]).toBe("130");
    applyDevicePrefs({ font_scale: "100" }, el);
    expect(el.dataset["fontScale"]).toBeUndefined();
  });

  it("高对比写 data-contrast=high；色觉方案写 data-cvd；关闭或标准时去掉属性", () => {
    const el = root();
    applyDevicePrefs({ contrast: "high", color_vision: "deutan" }, el);
    expect(el.dataset["contrast"]).toBe("high");
    expect(el.dataset["cvd"]).toBe("deutan");
    applyDevicePrefs({ contrast: "standard", color_vision: "off" }, el);
    expect(el.dataset["contrast"]).toBeUndefined();
    expect(el.dataset["cvd"]).toBeUndefined();
  });

  it("界面动效关闭时写 data-motion=reduced，打开时去掉", () => {
    const el = root();
    applyDevicePrefs({ ui_motion: false }, el);
    expect(el.dataset["motion"]).toBe("reduced");
    applyDevicePrefs({ ui_motion: true }, el);
    expect(el.dataset["motion"]).toBeUndefined();
  });

  it("取值不合法或缺项按缺省处理（不写属性），不报错", () => {
    const el = root();
    applyDevicePrefs({ font_scale: "999", contrast: 3, color_vision: null }, el);
    expect({ ...el.dataset }).toEqual({});
  });

  it("从本地存储读设备设置；存储不可用或内容损坏时为空", () => {
    const store = (raw: string | null) => ({ getItem: (k: string) => (k === DEVICE_SETTINGS_KEY ? raw : null) });
    expect(readDevicePrefs(store('{"font_scale":"115"}'))).toEqual({ font_scale: "115" });
    expect(readDevicePrefs(store("{bad"))).toEqual({});
    expect(readDevicePrefs(store(null))).toEqual({});
    expect(readDevicePrefs(null)).toEqual({});
  });

  it("选项表与设置清单一致", () => {
    for (const [id, options] of Object.entries(PREF_OPTIONS)) {
      const def = settingDef(id);
      expect(def.kind === "choice" ? def.options : [], id).toEqual(options);
    }
  });
});

describe("tokens.css 的覆盖能作用到 [data-viewport] 里（HUD、窗口层都带 data-viewport，主块会在那里重设全部变量）", () => {
  it("每条 :root[data-…] 覆盖都同时写了 :root[data-…] [data-viewport]", () => {
    const css = readFileSync("src/styles/tokens.css", "utf8");
    const roots = [...css.matchAll(/^(:root\[data-(?:font-scale|contrast|cvd|motion)="[a-z0-9]+"\])(?=[,\s{])/gmu)].map((m) => m[1] ?? "");
    expect(roots.length).toBeGreaterThan(0);
    for (const sel of new Set(roots)) expect(css, sel).toContain(`${sel} [data-viewport]`);
  });
});

