// 开发机是内网 http（非安全上下文）：只在 https 或 localhost 才有的 API 在那里不存在，直接调用会抛错。
// 2026-12-31 ops 的 GM 测试页因 crypto.randomUUID 白屏，总指挥要求 web/ 也加静态检查。
// 随机 ID 用 net/request-id.ts（getRandomValues）；randomUUID 只允许在同一行先判断 typeof 再调用（state/account/device-id.ts）。
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const SRC = fileURLToPath(new URL("..", import.meta.url));

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) return name === "gen" ? [] : walk(p);
    return /\.(ts|tsx)$/.test(name) && !/\.test\.(ts|tsx)$/.test(name) ? [p] : [];
  });
}

function stripComments(src: string): string {
  return src.replace(/\/\*[\s\S]*?\*\//g, "").replace(/(^|[^:"'`])\/\/.*$/gm, "$1");
}

const BANNED = /crypto\.subtle|navigator\.clipboard|navigator\.serviceWorker|navigator\.credentials|navigator\.share\b/;

describe("web/src 不直接调用只在安全上下文可用的 API", () => {
  const files = walk(SRC);

  it("有源文件可查", () => {
    expect(files.length).toBeGreaterThan(50);
  });

  it("没有 crypto.subtle、navigator.clipboard、Service Worker 等", () => {
    for (const f of files) {
      expect(stripComments(readFileSync(f, "utf8")).match(BANNED)?.[0] ?? "", relative(SRC, f)).toBe("");
    }
  });

  it("crypto.randomUUID() 只在同一行判断过 typeof 时调用", () => {
    for (const f of files) {
      const bad = stripComments(readFileSync(f, "utf8"))
        .split("\n")
        .filter((l) => /crypto\.randomUUID\(\)/.test(l) && !/typeof crypto\.randomUUID/.test(l));
      expect(bad, relative(SRC, f)).toEqual([]);
    }
  });
});
