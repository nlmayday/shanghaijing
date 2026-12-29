import { ESLint } from "eslint";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { checkCss } from "./check-styles.ts";

const webRoot = fileURLToPath(new URL("..", import.meta.url));
const fixture = (name: string): string => fileURLToPath(new URL(`../lint-fixtures/${name}`, import.meta.url));

async function ruleIdsFor(name: string): Promise<string[]> {
  const eslint = new ESLint({ cwd: webRoot, ignore: false });
  const [result] = await eslint.lintFiles([fixture(name)]);
  return (result?.messages ?? []).map((m) => m.ruleId ?? "fatal");
}

// 第一次 lintFiles 要载入整套 ESLint 配置，完整检查高负载时会超过默认 5 秒（后端 2026-12-29）。
const ESLINT_MS = 20_000;

describe("客户端检查规则拒绝夹具", { timeout: ESLINT_MS }, () => {
  it("使用 any", async () => {
    expect(await ruleIdsFor("explicit-any.ts")).toContain("@typescript-eslint/no-explicit-any");
  });

  it("组件里写中文字面量", async () => {
    const ids = await ruleIdsFor("cjk-literal.tsx");
    expect(ids.filter((id) => id === "shj/no-cjk-literal").length).toBeGreaterThanOrEqual(2);
  });

  it("组件内联样式里写裸色值或裸像素值", async () => {
    const ids = await ruleIdsFor("raw-style-inline.tsx");
    expect(ids.filter((id) => id === "shj/no-raw-style-value").length).toBeGreaterThanOrEqual(3);
  });

  it("代码里写资源文件路径", async () => {
    const ids = await ruleIdsFor("asset-path.ts");
    expect(ids.filter((id) => id === "shj/no-asset-path").length).toBeGreaterThanOrEqual(2);
  });

  it("干净的组件没有告警", async () => {
    expect(await ruleIdsFor("clean.tsx")).toEqual([]);
  });

  it("样式表里写裸色值", () => {
    const problems = checkCss("raw-color.css", readFileSync(fixture("raw-color.css"), "utf8"));
    expect(problems.map((p) => p.kind)).toEqual(["color", "color", "color"]);
  });

  it("样式表里写裸像素值", () => {
    const problems = checkCss("raw-px.css", readFileSync(fixture("raw-px.css"), "utf8"));
    expect(problems.map((p) => p.kind)).toEqual(["length", "length"]);
    expect(problems[0]?.line).toBe(2);
  });

  it("只用变量和 0 的样式表通过", () => {
    const css = ".a { color: var(--c-text); padding: 0; margin: calc(var(--sp-2) * -1); }\n";
    expect(checkCss("ok.css", css)).toEqual([]);
  });
});
