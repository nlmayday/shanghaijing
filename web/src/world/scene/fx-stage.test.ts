import { Container } from "pixi.js";
import { describe, expect, it } from "vitest";
import { PALETTE_KEYS, type Palette } from "./palette";
import { createPixiFxStage } from "./fx-stage";

const palette = Object.fromEntries(PALETTE_KEYS.map((k, i) => [k, 0x111111 * ((i % 14) + 1)])) as Palette;
const flash = { origin: { xMm: 1000, yMm: 1000 }, radiusMm: 800, hostile: true, colorToken: null };

describe("闪光强度（设置 flash，UI-SET-003）", () => {
  it("强度 0 时不再生成闪光；调回非零后照常", () => {
    const stage = createPixiFxStage(new Container(), palette);
    stage.frame(0);
    stage.setFlashScale(0);
    stage.flash(flash);
    expect(stage.activeCount()).toBe(0);
    stage.setFlashScale(0.5);
    stage.flash(flash);
    expect(stage.activeCount()).toBe(1);
    stage.destroy();
  });
});
