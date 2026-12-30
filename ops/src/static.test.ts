// 静态检查（P0-D16 测试先行第 3 条）：ops/src 里没有玩法数值常量，不导入 data/config；
// 中文只在文案表；样式只用 tokens 变量（不写裸色值、裸像素）。
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const SRC = fileURLToPath(new URL(".", import.meta.url));

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) return name === "gen" ? [] : walk(p);
    return [p];
  });
}

const files = walk(SRC);
const sources = files.filter((f) => /\.(ts|tsx)$/.test(f) && !/\.test\.(ts|tsx)$/.test(f));
const styles = files.filter((f) => f.endsWith(".css"));

/** 允许的数字：小整数与单位换算的十进位、每小时秒数、GM 测试页用到的 HTTP 状态码（200、409）；其余数字都要来自接口响应。 */
const ALLOWED = new Set(["0", "1", "2", "3", "4", "5", "6", "10", "12", "100", "200", "409", "500", "1000", "3600", "10000", "1000000"]);

function stripComments(src: string): string {
  return src.replace(/\/\*[\s\S]*?\*\//g, "").replace(/(^|[^:"'`])\/\/.*$/gm, "$1");
}

function stripStrings(src: string): string {
  return src.replace(/"(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*'|`(?:[^`\\]|\\.)*`/g, '""');
}

describe("ops/src 静态检查", () => {
  it("有源文件可查", () => {
    expect(sources.length).toBeGreaterThan(5);
  });

  it("不导入 data/config", () => {
    for (const f of [...sources, ...styles]) {
      const code = stripComments(readFileSync(f, "utf8"));
      expect(code, relative(SRC, f)).not.toMatch(/(?:from|import)\s*\(?\s*["'`][^"'`]*data\/config|@import[^;]*data\/config/);
    }
  });

  it("没有玩法数值常量", () => {
    for (const f of sources) {
      const code = stripStrings(stripComments(readFileSync(f, "utf8")));
      const nums = code.match(/(?<![\w.$])\d+(?:\.\d+)?n?(?![\w.])/g) ?? [];
      const bad = nums.map((n) => n.replace(/n$/, "")).filter((n) => !ALLOWED.has(n));
      expect(bad, relative(SRC, f)).toEqual([]);
    }
  });

  it("中文只出现在文案表", () => {
    for (const f of sources) {
      if (f.includes(join("i18n", ""))) continue;
      const code = stripComments(readFileSync(f, "utf8"));
      expect(code.match(/[一-鿿]+/g) ?? [], relative(SRC, f)).toEqual([]);
    }
  });

  // 开发机是内网 http（非安全上下文）：这些 API 在那里不存在，直接调用会抛错白屏（P2-D09 GM 测试页 2026-12-31）。
  // 剪贴板只经 api/clipboard.ts；随机 ID 用 crypto.getRandomValues。
  it("不直接调用只在安全上下文可用的 API", () => {
    const banned = /crypto\.randomUUID|crypto\.subtle|navigator\.serviceWorker|navigator\.credentials|navigator\.share\b/;
    for (const f of sources) {
      const code = stripComments(readFileSync(f, "utf8"));
      expect(code.match(banned)?.[0] ?? "", relative(SRC, f)).toBe("");
      if (!f.endsWith(join("api", "clipboard.ts"))) expect(/navigator\.clipboard/.test(code), relative(SRC, f)).toBe(false);
    }
  });

  it("样式只用 tokens 变量", () => {
    for (const f of styles) {
      const css = readFileSync(f, "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
      expect(css.match(/#[0-9a-fA-F]{3,8}\b/g) ?? [], relative(SRC, f)).toEqual([]);
      expect(css.match(/(?<![\w-])\d+(?:\.\d+)?(px|rem|em|ms)\b/g) ?? [], relative(SRC, f)).toEqual([]);
      expect(css.match(/rgba?\(|hsla?\(/g) ?? [], relative(SRC, f)).toEqual([]);
    }
  });
});
