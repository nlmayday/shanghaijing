import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { parseBaseTokens, resolve } from "../../../scripts/tokens-lib.ts";
import { parseCssColor, PALETTE_KEYS, readDamagePalette, readLootPalette, readPalette } from "./palette";

describe("世界调色板", () => {
  it("每个颜色都能从 tokens.css 解析出来", () => {
    const css = readFileSync(fileURLToPath(new URL("../../styles/tokens.css", import.meta.url)), "utf8");
    const tokens = parseBaseTokens(css);
    const palette = readPalette((name) => resolve(tokens, name));
    expect(Object.keys(palette).sort()).toEqual([...PALETTE_KEYS].sort());
  });

  it("伤害数字的颜色取自 tokens 的 --dmg-*，七种样式各有一色（含治疗、免控）", () => {
    const css = readFileSync(fileURLToPath(new URL("../../styles/tokens.css", import.meta.url)), "utf8");
    const tokens = parseBaseTokens(css);
    const colors = readDamagePalette((name) => resolve(tokens, name));
    expect(Object.keys(colors).sort()).toEqual(["crit", "dot", "heal", "hit", "resist", "shield", "taken"]);
    expect(colors.heal).toBe(0x6fe08f);
    expect(colors.crit).toBe(0xffcf4a);
    expect(colors.shield).toBe(0x9ccaf0);
  });

  it("掉落的品阶色取 tokens 的品质色 --q-*，归属标记取 --rel-*，强提示取 --c-danger（P2-C13）", () => {
    const css = readFileSync(fileURLToPath(new URL("../../styles/tokens.css", import.meta.url)), "utf8");
    const tokens = parseBaseTokens(css);
    const loot = readLootPalette((name) => resolve(tokens, name));
    expect(Object.keys(loot.quality).sort()).toEqual(["bao", "fan", "ling", "shen", "xian"]);
    expect(loot.quality.bao).toBe(parseCssColor(resolve(tokens, "--q-bao")));
    expect(loot.quality.shen).toBe(parseCssColor(resolve(tokens, "--q-shen")));
    expect(loot.ownerSelf).toBe(parseCssColor(resolve(tokens, "--rel-self")));
    expect(loot.ownerOther).toBe(parseCssColor(resolve(tokens, "--rel-neutral")));
    expect(loot.urgent).toBe(parseCssColor(resolve(tokens, "--c-danger")));
  });

  it("只接受 #rrggbb", () => {
    expect(parseCssColor(" #24302a ")).toBe(0x24302a);
    expect(() => parseCssColor("red")).toThrow();
  });
});
