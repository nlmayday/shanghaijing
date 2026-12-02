import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

// 技能格：冷却秒数在格子正中，快捷键名在左上角，两者位置不重叠（jsdom 不做布局，锁住样式规则）。
const css = readFileSync(fileURLToPath(new URL("./hud-pc.css", import.meta.url)), "utf8");

function body(selector: string): string {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&");
  const m = new RegExp(`(?:^|\\n)${escaped}\\s*\\{([^}]*)\\}`, "u").exec(css);
  return m?.[1] ?? "";
}

describe("技能格冷却数字与键名布局", () => {
  it("冷却数字铺满格子并居中，字号取 tokens 的大号", () => {
    const b = body(".hud-skill .hud-skill__cd");
    expect(b).toMatch(/inset:\s*0/u);
    expect(b).toMatch(/align-items:\s*center/u);
    expect(b).toMatch(/justify-content:\s*center/u);
    expect(b).toMatch(/font-size:\s*var\(--fs-display\)/u);
  });

  it("键名固定在左上角，不再贴下沿居中", () => {
    const b = body(".hud-skill .hud-skill__key");
    expect(b).toMatch(/top:\s*0/u);
    expect(b).toMatch(/bottom:\s*auto/u);
    expect(b).toMatch(/left:\s*calc\(/u);
    expect(b).toMatch(/right:\s*auto/u);
  });
});
