import { mkdtemp, rm, stat, utimes } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import sharp from "sharp";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import type { SheetPlan } from "./regroup.ts";
import { planHash, renderSheets } from "./sheets.ts";

let dir: string;

beforeEach(async () => {
  dir = await mkdtemp(join(tmpdir(), "sheets-"));
});

afterEach(async () => {
  await rm(dir, { recursive: true, force: true });
});

/** A 20x10 source: the left half red, the right half blue. */
async function source(path: string): Promise<void> {
  const red = { r: 255, g: 0, b: 0, alpha: 1 };
  const blue = await sharp({ create: { width: 10, height: 10, channels: 4, background: { r: 0, g: 0, b: 255, alpha: 1 } } }).png().toBuffer();
  await sharp({ create: { width: 20, height: 10, channels: 4, background: red } })
    .composite([{ input: blue, left: 10, top: 0 }])
    .png()
    .toFile(path);
}

async function pixel(path: string, x: number, y: number): Promise<number[]> {
  const { data, info } = await sharp(path).ensureAlpha().raw().toBuffer({ resolveWithObject: true });
  const at = (y * info.width + x) * 4;
  return [data[at] ?? -1, data[at + 1] ?? -1, data[at + 2] ?? -1, data[at + 3] ?? -1];
}

const plan: SheetPlan = {
  name: "x_move.webp",
  width: 22,
  height: 4,
  // The blue part first, then the red part beside it.
  pieces: [
    { source: 0, sx: 12, sy: 2, width: 4, height: 4, dx: 0, dy: 0 },
    { source: 0, sx: 2, sy: 2, width: 4, height: 4, dx: 18, dy: 0 },
  ],
};

describe("renderSheets", () => {
  it("copies each piece from its source to its place, the rest transparent", async () => {
    const src = join(dir, "src.png");
    await source(src);
    const target = join(dir, "out", "x_move.webp");
    expect(await renderSheets([src], [{ plan, target }], 100)).toBe(true);
    const meta = await sharp(target).metadata();
    expect([meta.width, meta.height]).toEqual([22, 4]);
    const [r1, , b1] = await pixel(target, 1, 1);
    expect(b1).toBeGreaterThan(200);
    expect(r1).toBeLessThan(60);
    const [r2, , b2] = await pixel(target, 19, 1);
    expect(r2).toBeGreaterThan(200);
    expect(b2).toBeLessThan(60);
    expect((await pixel(target, 10, 1))[3]).toBeLessThan(20);
  });

  it("does nothing when every sheet is newer than its sources, unless forced", async () => {
    const src = join(dir, "src.png");
    await source(src);
    const target = join(dir, "x_move.webp");
    const plans = new Map<string, string>();
    await renderSheets([src], [{ plan, target }], 80, false, plans);
    const later = new Date(Date.now() + 60_000);
    await utimes(target, later, later);
    expect(await renderSheets([src], [{ plan, target }], 80, false, plans)).toBe(false);
    expect(await renderSheets([src], [{ plan, target }], 80, true, plans)).toBe(true);
    expect((await stat(target)).size).toBeGreaterThan(0);
  });

  it("cuts a sheet again when its plan changed, even though the source image did not", async () => {
    const src = join(dir, "src.png");
    await source(src);
    const target = join(dir, "x_move.webp");
    const plans = new Map<string, string>();
    expect(await renderSheets([src], [{ plan, target }], 80, false, plans)).toBe(true);
    expect(plans.get(target)).toBe(planHash(plan, [src]));
    const later = new Date(Date.now() + 60_000);
    await utimes(target, later, later);
    // Same plan, newer sheet: nothing to do.
    expect(await renderSheets([src], [{ plan, target }], 80, false, plans)).toBe(false);
    // A frame moved (an edited definition, a new gap or packing order): the
    // old sheet no longer matches the frame table and is cut again.
    const moved: SheetPlan = { ...plan, pieces: plan.pieces.map((p, i) => (i === 0 ? { ...p, dx: 1 } : p)) };
    expect(await renderSheets([src], [{ plan: moved, target }], 80, false, plans)).toBe(true);
    expect(plans.get(target)).toBe(planHash(moved, [src]));
    // A sheet without any record of what it was cut to is cut again too.
    expect(await renderSheets([src], [{ plan: moved, target }], 80, false, new Map())).toBe(true);
  });

  it("hashes a plan by its layout and the names of its sources, not where the checkout lives", () => {
    expect(planHash(plan, ["/a/goblin.png"])).toBe(planHash(plan, ["/b/goblin.png"]));
    expect(planHash(plan, ["/a/goblin.png"])).not.toBe(planHash(plan, ["/a/zombie.png"]));
    expect(planHash({ ...plan, width: 23 }, ["/a/goblin.png"])).not.toBe(planHash(plan, ["/a/goblin.png"]));
  });

  it("reports a missing source by name", async () => {
    await expect(renderSheets([join(dir, "gone.png")], [{ plan, target: join(dir, "t.webp") }], 80)).rejects.toThrow(/gone\.png/);
  });

  it("refuses a piece that reaches outside its source", async () => {
    const src = join(dir, "src.png");
    await source(src);
    const bad: SheetPlan = { ...plan, pieces: [{ source: 0, sx: 18, sy: 0, width: 4, height: 4, dx: 0, dy: 0 }] };
    await expect(renderSheets([src], [{ plan: bad, target: join(dir, "b.webp") }], 80)).rejects.toThrow(/outside/);
  });
});
