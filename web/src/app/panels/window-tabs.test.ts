import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

// 窗口通用规范（WINDOW_SPEC.md 第 3、15 节，总指挥 2026-12-25）：系统窗口里的页签一律用窗口页签（靠左、按文字宽度），不撑满整行。
// 聊天框不是窗口，它的频道页签另有规格，不在此列。
const dir = fileURLToPath(new URL("./", import.meta.url));
const files = readdirSync(dir, { recursive: true, encoding: "utf8" }).filter((f) => f.endsWith("Window.tsx"));

describe("系统窗口的页签", () => {
  it("每个 *Window.tsx 里的 <Tabs> 都带 variant=\"window\"", () => {
    expect(files.length).toBeGreaterThanOrEqual(6);
    const offenders = files.filter((f) => {
      const src = readFileSync(`${dir}${f}`, "utf8");
      return [...src.matchAll(/<Tabs\b[^>]*>/gu)].some((m) => !m[0].includes('variant="window"'));
    });
    expect(offenders).toEqual([]);
  });
});
