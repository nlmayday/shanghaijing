import { describe, expect, it, vi } from "vitest";
import { createTranslator, type CopyIssue } from "./translate";

const table = {
  "loc.ui.test.plain": "进入世界",
  "loc.ui.test.greet": "欢迎，{name}",
  "loc.ui.test.price": "价格 {amount} 灵石，剩余 {count} 件",
} as const;

function setup(mode: "dev" | "prod") {
  const issues: CopyIssue[] = [];
  const tr = createTranslator(table, { mode, report: (i) => issues.push(i), locale: "zh-CN" });
  return { tr, issues };
}

describe("按键取文案", () => {
  it("无变量的键直接返回文案", () => {
    expect(setup("prod").tr.t("loc.ui.test.plain")).toBe("进入世界");
  });

  it("变量插值", () => {
    expect(setup("prod").tr.t("loc.ui.test.greet", { name: "青衣" })).toBe("欢迎，青衣");
  });

  it("数字变量按本地化千分位格式化", () => {
    expect(setup("prod").tr.t("loc.ui.test.price", { amount: 108000, count: 3 })).toBe("价格 108,000 灵石，剩余 3 件");
  });

  it("变量缺失：开发构建报错", () => {
    const { tr } = setup("dev");
    // @ts-expect-error 缺变量在类型层就不通过
    expect(() => tr.t("loc.ui.test.greet", {})).toThrow(/name/u);
  });

  it("变量缺失：正式构建显示键名并上报", () => {
    const { tr, issues } = setup("prod");
    // @ts-expect-error 缺变量在类型层就不通过
    expect(tr.t("loc.ui.test.greet")).toBe("loc.ui.test.greet");
    expect(issues).toEqual([{ kind: "missing-var", key: "loc.ui.test.greet", detail: "name" }]);
  });

  it("多余的变量不影响结果", () => {
    // @ts-expect-error 多余变量在类型层被拒绝
    expect(setup("prod").tr.t("loc.ui.test.plain", { x: 1 })).toBe("进入世界");
  });
});

describe("键不存在时的回退", () => {
  it("动态键（来自服务端或配置）不存在时返回键名并上报，不抛异常；开发构建也不抛", () => {
    for (const mode of ["dev", "prod"] as const) {
      const { tr, issues } = setup(mode);
      expect(tr.lookup("loc.skill.unknown.name")).toBe("loc.skill.unknown.name");
      expect(issues).toEqual([{ kind: "missing-key", key: "loc.skill.unknown.name", detail: "" }]);
    }
  });

  it("动态键存在时与 t 一样插值", () => {
    expect(setup("prod").tr.lookup("loc.ui.test.greet", { name: "白泽" })).toBe("欢迎，白泽");
  });

  it("同一个缺失只上报一次", () => {
    const { tr, issues } = setup("prod");
    tr.lookup("loc.x.y.z");
    tr.lookup("loc.x.y.z");
    expect(issues).toHaveLength(1);
  });

  it("has 判断键是否存在", () => {
    const { tr } = setup("prod");
    expect(tr.has("loc.ui.test.plain")).toBe(true);
    expect(tr.has("loc.ui.nope.x")).toBe(false);
  });
});

describe("默认实例", () => {
  it("t 读正式文案表", async () => {
    vi.resetModules();
    const mod = await import("./index");
    expect(mod.t("loc.ui.app.title").length).toBeGreaterThan(0);
  });
});
