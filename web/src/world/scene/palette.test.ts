import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { parseBaseTokens, resolve } from "../../../scripts/tokens-lib.ts";
import { parseCssColor, PALETTE_KEYS, readDamagePalette, readPalette } from "./palette";

describe("世界调色板", () => {
  it("每个颜色都能从 tokens.css 解析出来", () => {
    const css = readFileSync(fileURLToPath(new URL("../../styles/tokens.css", import.meta.url)), "utf8");
    const tokens = parseBaseTokens(css);
    const palette = readPalette((name) => resolve(tokens, name));
    expect(Object.keys(palette).sort()).toEqual([...PALETTE_KEYS].sort());
  });

  it("伤害数字的颜色取自 tokens 的 --dmg-*，五种样式各有一色", () => {
    const css = readFileSync(fileURLToPath(new URL("../../styles/tokens.css", import.meta.url)), "utf8");
    const tokens = parseBaseTokens(css);
    const colors = readDamagePalette((name) => resolve(tokens, name));
    expect(Object.keys(colors).sort()).toEqual(["crit", "dot", "hit", "shield", "taken"]);
    expect(colors.crit).toBe(0xffcf4a);
    expect(colors.shield).toBe(0x9ccaf0);
  });

  it("只接受 #rrggbb", () => {
    expect(parseCssColor(" #24302a ")).toBe(0x24302a);
    expect(() => parseCssColor("red")).toThrow();
  });
});
