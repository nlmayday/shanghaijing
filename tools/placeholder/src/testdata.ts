import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { encodePng } from "./png.ts";

/**
 * Test data for the sprite atlas pipeline (P2-D16). Frame tables live in
 * fixtures/atlas (JSON only); the atlas images are generated at test time into
 * a temporary directory, so no picture is ever committed (tools/checks/image_allowlist.txt).
 */

export const FIXTURES = join(import.meta.dirname, "..", "fixtures", "atlas");
export const ATLAS_ID = "MON_M101_DEFAULT_SPRITE_V001";
/** Columns of the fixture atlas: idle 0-1, walk 2-4, attack 5. */
export const FIXTURE_COLUMNS = 6;
export const FIXTURE_CELL = { width: 8, height: 6 } as const;

/** A frame table from fixtures/atlas (`skin` reads fixtures/atlas/skins/<skin>/). */
export function fixtureTable(skin?: string): Record<string, unknown> {
  const dir = skin ? join(FIXTURES, "skins", skin) : FIXTURES;
  return JSON.parse(readFileSync(join(dir, `${ATLAS_ID}.json`), "utf8")) as Record<string, unknown>;
}

/**
 * A cols×rows grid of cells: each cell an opaque colour block whose colour
 * depends on its column, row and `shade`, with a transparent one-pixel border.
 */
export function atlasPng(cols: number, rows: number, cell: { width: number; height: number } = FIXTURE_CELL, shade = 0): Buffer {
  const width = cols * cell.width;
  const height = rows * cell.height;
  const rgba = new Uint8Array(width * height * 4);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const cx = x % cell.width;
      const cy = y % cell.height;
      const edge = cx === 0 || cy === 0 || cx === cell.width - 1 || cy === cell.height - 1;
      const i = (y * width + x) * 4;
      rgba.set([(Math.floor(x / cell.width) * 40 + shade) & 255, (Math.floor(y / cell.height) * 30) & 255, 120, edge ? 0 : 255], i);
    }
  }
  return encodePng(width, height, rgba);
}

/** The fixture atlas image: 6 columns, 8 direction rows. */
export function fixtureAtlasPng(shade = 0): Buffer {
  return atlasPng(FIXTURE_COLUMNS, 8, FIXTURE_CELL, shade);
}

/** Writes <dir>/<id>.png and, unless `table` is null, <dir>/<id>.json. */
export function writeAtlas(dir: string, id: string, png: Buffer, table: Record<string, unknown> | null): void {
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, `${id}.png`), png);
  if (table !== null) writeFileSync(join(dir, `${id}.json`), `${JSON.stringify(table, null, 2)}\n`);
}

/** ASSET_LICENSES.csv rows the atlas tests need (the skin row is `<ID>@<皮肤名>`). */
export const ATLAS_LICENSES_CSV = [
  "resource_id,generation_tool_model,manual_modification,date,originality_statement",
  `${ATLAS_ID},"tool",No,2026-12-16,"Original"`,
  `${ATLAS_ID}@xue,"tool",No,2026-12-16,"Original"`,
  'SKL_QMJA1_DEFAULT_ICON_V001,"tool",No,2026-12-16,"Original"',
  'ENV_QINGQIU_OUTER_ATLAS_V001,"tool",No,2026-12-16,"Original"',
  'SKL_QMJA1_DEFAULT_ICON_V001@xue,"tool",No,2026-12-16,"Original"',
  'SHJ_PLACEHOLDER,"tools/placeholder",No,2026-11-28,"Original generated placeholder"',
  'FLARE_EMPYREAN_CAMPAIGN,"Flare",Converted,2026-11-28,"CC-BY-SA-3.0"',
].join("\n");

/** A fresh temporary root with art/ and the licence file. */
export function tempRoot(prefix: string): { root: string; art: string; licensesFile: string; out: string } {
  const root = mkdtempSync(join(tmpdir(), prefix));
  const art = join(root, "art");
  mkdirSync(art, { recursive: true });
  const licensesFile = join(root, "ASSET_LICENSES.csv");
  writeFileSync(licensesFile, ATLAS_LICENSES_CSV);
  return { root, art, licensesFile, out: join(root, "packs") };
}
