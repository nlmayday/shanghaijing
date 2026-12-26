import { describe, expect, it } from "vitest";
import { telegraphStyle } from "../../../world/scene/telegraph-style";
import { autoPickOf, defaultValues, displayOf, resetPlan, SETTING_CATEGORIES, SETTING_DEFS, settingDef, valueOf, type SettingDef, type SettingValue } from "./settings-model";

/** 一项设置所有“走到头”的取值：开关两种、选项每一个、滑条最小与最大。 */
function extremes(def: SettingDef): readonly SettingValue[] {
  if (def.kind === "toggle") return [true, false];
  if (def.kind === "choice") return def.options;
  return [def.min, def.max];
}

describe("设置项清单（UI-SET-001；02_requirements/15 §12.1）", () => {
  it("本阶段四个分类：画面、音频、操作、镜头；社交与通知在后续阶段，不出现", () => {
    expect(SETTING_CATEGORIES).toEqual(["graphics", "audio", "controls", "camera", "access"]);
    for (const def of SETTING_DEFS) expect(SETTING_CATEGORIES, def.id).toContain(def.category);
  });

  it("每一项都标明账号同步或仅本设备；操作方案按账号，画面、音量按设备（§12 末段）", () => {
    for (const def of SETTING_DEFS) expect(["account", "device"], def.id).toContain(def.scope);
    for (const def of SETTING_DEFS.filter((d) => d.category === "graphics" || d.category === "audio")) expect(def.scope, def.id).toBe("device");
    for (const def of SETTING_DEFS.filter((d) => d.category === "controls")) expect(def.scope, def.id).toBe("account");
  });

  it("操作分类含点地移动、选中后自动普攻（默认开启，总指挥 2026-12-26）、重新开启敌对确认与重度红名确认", () => {
    const ids = SETTING_DEFS.filter((d) => d.category === "controls").map((d) => d.id);
    expect(ids).toEqual(expect.arrayContaining(["click_move", "auto_attack", "confirm_hostile", "confirm_heavy_red"]));
    expect(defaultValues()["auto_attack"]).toBe(true);
  });

  it("摇杆固定或浮动是手机项（P9），PC 优先阶段不出现", () => {
    expect(SETTING_DEFS.some((d) => /joystick/u.test(d.id))).toBe(false);
  });

  it("id 不重复；默认值落在取值范围内", () => {
    expect(new Set(SETTING_DEFS.map((d) => d.id)).size).toBe(SETTING_DEFS.length);
    for (const def of SETTING_DEFS) expect(valueOf(def, def.defaultValue), def.id).toBe(def.defaultValue);
  });

  it("取值校验：类型不对、选项之外、越界的值退回默认值", () => {
    expect(valueOf(settingDef("auto_attack"), "yes")).toBe(true);
    expect(valueOf(settingDef("quality"), "ultra")).toBe("high");
    expect(valueOf(settingDef("vol_master"), 999)).toBe(settingDef("vol_master").defaultValue);
    expect(valueOf(settingDef("vol_master"), 40)).toBe(40);
  });
});

describe("危险预警与敌我关系标识不能被任何选项关掉（04_ux/01 §9；15 §12；BASE-B09）", () => {
  it("没有任何设置项控制预警、敌我关系、风险等级", () => {
    for (const def of SETTING_DEFS) expect(def.id, def.id).not.toMatch(/telegraph|warning|relation|hostile_mark|risk/u);
  });

  it("把每一项单独拨到任一端，预警与敌我标识仍然显示，低画质下预警仍有填充、描边与敌方斜纹", () => {
    for (const def of SETTING_DEFS) {
      for (const v of extremes(def)) {
        const display = displayOf({ ...defaultValues(), [def.id]: v });
        expect(display.telegraphs, `${def.id}=${String(v)}`).toBe("always");
        expect(display.relationMarks, `${def.id}=${String(v)}`).toBe("always");
        const style = telegraphStyle(display.quality, true, 0);
        expect(style.visible, `${def.id}=${String(v)}`).toBe(true);
        expect(style.fillAlpha).toBeGreaterThan(0);
        expect(style.lineWidthPx).toBeGreaterThan(0);
        expect(style.hatch).toBe(true);
      }
    }
  });

  it("所有项同时拨到最省的一端（低画质、伤害数字关、队友特效全透明、闪光 0）预警仍然显示", () => {
    const lowest = Object.fromEntries(SETTING_DEFS.map((d) => [d.id, d.kind === "toggle" ? false : d.kind === "choice" ? d.options[d.options.length - 1] ?? d.defaultValue : d.min]));
    const display = displayOf(lowest);
    expect(display.quality).toBe("low");
    expect(display.telegraphs).toBe("always");
    expect(display.relationMarks).toBe("always");
    expect(telegraphStyle(display.quality, true, 1).visible).toBe(true);
  });

  it("画质只有现有渲染的两档（high、low），与预警画法共用", () => {
    const q = settingDef("quality");
    expect(q.kind === "choice" ? q.options : []).toEqual(["high", "low"]);
    expect(displayOf(defaultValues()).quality).toBe("high");
  });
});

describe("恢复默认的范围", () => {
  it("按分类列出将被重置的项，分账号同步与仅本设备两组", () => {
    const plan = resetPlan("controls");
    expect(plan.account.map((d) => d.id)).toEqual(SETTING_DEFS.filter((d) => d.category === "controls").map((d) => d.id));
    expect(plan.device).toEqual([]);
    const audio = resetPlan("audio");
    expect(audio.device.length).toBe(SETTING_DEFS.filter((d) => d.category === "audio").length);
    expect(audio.account).toEqual([]);
  });
});

describe("自动拾取规则（P2-C13；02_requirements/15 §6.4、§12.1）", () => {
  it("在操作分类，按账号同步：总开关、装备、兽魂、材料三个品类与最低品阶", () => {
    const ids = ["auto_pickup_enabled", "auto_pickup_equipment", "auto_pickup_soul", "auto_pickup_material", "auto_pickup_min_quality"];
    for (const id of ids) {
      expect(settingDef(id).category, id).toBe("controls");
      expect(settingDef(id).scope, id).toBe("account");
    }
    const min = settingDef("auto_pickup_min_quality");
    expect(min.kind === "choice" ? min.options : []).toEqual(["fan", "ling", "bao", "xian", "shen"]);
  });

  it("把设置值换成规则：勾选的品类、最低品阶；非法值退回默认", () => {
    const values = { ...defaultValues(), auto_pickup_enabled: true, auto_pickup_soul: false, auto_pickup_min_quality: "xian" };
    expect(autoPickOf(values)).toEqual({ enabled: true, categories: ["equipment", "material"], minQuality: "xian" });
    expect(autoPickOf({ ...values, auto_pickup_enabled: false }).enabled).toBe(false);
    expect(autoPickOf({ ...values, auto_pickup_min_quality: "ultra" }).minQuality).toBe(settingDef("auto_pickup_min_quality").defaultValue);
  });
});

describe("可访问性（UI-SET-003；04_ux/02 §10）", () => {
  it("可访问性页：字号三档、高对比、三套色觉方案，闪光、镜头抖动也在这一页；都是仅本设备", () => {
    const ids = SETTING_DEFS.filter((d) => d.category === "access").map((d) => d.id);
    expect(ids).toEqual(["font_scale", "contrast", "color_vision", "flash", "camera_shake"]);
    // 动态模糊：渲染还没有这个效果，先不放出来（总指挥 2026-12-25）。
    expect(SETTING_DEFS.some((d) => d.id === "motion_blur")).toBe(false);
    for (const id of ids) expect(settingDef(id).scope, id).toBe("device");
    const opts = (id: string) => { const d = settingDef(id); return d.kind === "choice" ? d.options : []; };
    expect(opts("font_scale")).toEqual(["100", "115", "130"]);
    expect(opts("contrast")).toEqual(["standard", "high"]);
    expect(opts("color_vision")).toEqual(["off", "protan", "deutan", "tritan"]);
    expect(SETTING_DEFS.filter((d) => d.category === "camera").map((d) => d.id)).toEqual(["camera_preset"]);
  });

  it("预警与敌我标识仍固定为 always，不受可访问性任何一项影响", () => {
    const d = displayOf({ ...defaultValues(), flash: 0, camera_shake: false, contrast: "high", color_vision: "tritan" });
    expect(d.telegraphs).toBe("always");
    expect(d.relationMarks).toBe("always");
  });
});

