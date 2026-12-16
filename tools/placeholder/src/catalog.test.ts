import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { describe, expect, it } from "vitest";
import { type CatalogPaths, type CatalogRow, buildCatalog, catalogCsv } from "./catalog.ts";

// 资源总表（make asset-catalog，docs/architecture/assets.md §8）：小样数据，不用真实配置与美术目录。

const SPRITE = "MON_M101_DEFAULT_SPRITE_V001";
const ART = "MON_M101_DEFAULT_ART_V001";
const PORTRAIT = "MON_M101_DEFAULT_PORTRAIT_V001";
const FLARE = "MON_M102_DEFAULT_SPRITE_V001";
const ICON = "SKL_QMJA1_DEFAULT_ICON_V001";
const LANDMARK = "ENV_W01MOONSHRINE_DEFAULT_LANDMARK_V001";
const HUD = "UI_DEATH_DEFAULT_ICON_V001";

const MONSTERS = `table: monster_templates
rows:
- id: m101
  display_name_key: loc.monster.m101.name
  asset_bundle_id: ${SPRITE}
  art_id: ${ART}
- id: m102
  display_name_key: loc.monster.m102.name
  asset_bundle_id: ${FLARE}
`;

const SKILLS = `table: skills
rows:
- id: qmj_a1
  name_key: loc.skill.qmj_a1.name
  icon_id: ${ICON}
`;

const MAP = `id: w01
markers:
  - {id: lm_qh_guci, marker_type: LANDMARK, x_m: 1, y_m: 2, radius_m: 8, art_id: ${LANDMARK}}
`;

const REGISTRY = `ids:
  - ${HUD}
flare_sprites:
  ${FLARE}: { path: sprites/enemies/minotaur.json, license: ${FLARE}@flare }
`;

const LOCALE = `export const zhCNHud = {
  "loc.monster.m101.name": "青丘狐灵",
  "loc.monster.m102.name": "山魈",
  // 注释行
  "loc.skill.qmj_a1.name": "青冥剑·一式",
} as const;
`;

const entry = (id: string, file: string, placeholder: boolean, license: string, frames?: string): Record<string, unknown> => ({
  id,
  type: "sprite",
  file,
  width: 8,
  height: 8,
  placeholder,
  license,
  ...(frames ? { frames } : {}),
});

const MANIFEST = {
  version: 1,
  build: "0123456789abcdef",
  entries: [
    entry(SPRITE, `sprites/${SPRITE}.1a2b3c4d.webp`, false, SPRITE, `sprites/${SPRITE}.5e6f7a8b.json`),
    entry(PORTRAIT, `portraits/${PORTRAIT}.11223344.webp`, false, PORTRAIT),
    entry(FLARE, "flare/sprites/enemies/minotaur.json", true, `${FLARE}@flare`),
    entry(ICON, `skill_icons/${ICON}.aabbccdd.webp`, true, "SHJ_PLACEHOLDER"),
    entry(LANDMARK, `landmarks/${LANDMARK}.99887766.webp`, true, "SHJ_PLACEHOLDER"),
    entry(HUD, `hud_icons/${HUD}.55667788.webp`, true, "SHJ_PLACEHOLDER"),
  ],
};

const SKIN = { version: 1, skin: "xue", entries: [entry(ICON, `skill_icons/${ICON}.deadbeef.webp`, false, `${ICON}@xue`)] };

function put(root: string, rel: string, content: string): void {
  const path = join(root, rel);
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, content);
}

/** A fresh repo-shaped root: config, maps, registry, text table, art/ and a built pack. */
function fixtureRoot(): CatalogPaths {
  const root = mkdtempSync(join(tmpdir(), "shj-catalog-"));
  put(root, "data/config/monster/monster_templates.yaml", MONSTERS);
  put(root, "data/config/skill/skills.yaml", SKILLS);
  put(root, "data/maps/w01/map.yaml", MAP);
  put(root, "data/assets/registry.yaml", REGISTRY);
  put(root, "web/src/i18n/locales/zh-CN-hud.ts", LOCALE);
  put(root, `art/sprites/${SPRITE}.png`, "not-a-real-png");
  put(root, `art/sprites/${SPRITE}.json`, "{}");
  put(root, `art/_src/${SPRITE}/prompt.md`, "提示词");
  put(root, `art/_src/${ICON}/raw/a.txt`, "x");
  put(root, `art/portraits/${PORTRAIT}.png`, "not-a-real-png");
  put(root, "packs/manifest.json", JSON.stringify(MANIFEST));
  put(root, "packs/skins/xue/manifest.json", JSON.stringify(SKIN));
  return {
    root,
    configDir: join(root, "data", "config"),
    mapsDir: join(root, "data", "maps"),
    extrasFile: join(root, "data", "assets", "registry.yaml"),
    localesDir: join(root, "web", "src", "i18n", "locales"),
    artDir: join(root, "art"),
    packDir: join(root, "packs"),
  };
}

function rowOf(rows: readonly CatalogRow[], id: string): CatalogRow {
  const row = rows.find((r) => r.id === id);
  if (!row) throw new Error(`总表里没有 ${id}`);
  return row;
}

describe("buildCatalog: 状态", () => {
  it("正式原创：清单不是占位，定稿源文件与工作目录都列出", () => {
    const row = rowOf(buildCatalog(fixtureRoot()), SPRITE);
    expect(row.status).toBe("正式原创");
    expect(row.category).toBe("怪物");
    expect(row.runtimeFile).toBe(`sprites/${SPRITE}.1a2b3c4d.webp; sprites/${SPRITE}.5e6f7a8b.json`);
    expect(row.finalSource).toBe(`art/sprites/${SPRITE}.png+json`);
    expect(row.workDir).toBe(`art/_src/${SPRITE}/（有 prompt.md）`);
    expect(row.license).toBe(SPRITE);
    expect(row.skins).toBe("");
  });

  it("Flare 临时：清单指向 flare/ 包，许可行是 <ID>@flare", () => {
    const row = rowOf(buildCatalog(fixtureRoot()), FLARE);
    expect(row.status).toBe("Flare 临时");
    expect(row.runtimeFile).toBe("flare/sprites/enemies/minotaur.json");
    expect(row.license).toBe(`${FLARE}@flare`);
    expect(row.finalSource).toBe("无");
    expect(row.workDir).toBe("无");
  });

  it("生成占位：清单标占位、不是 Flare；皮肤覆盖与没有提示词的工作目录照列", () => {
    const row = rowOf(buildCatalog(fixtureRoot()), ICON);
    expect(row.status).toBe("生成占位");
    expect(row.category).toBe("技能图标");
    expect(row.license).toBe("SHJ_PLACEHOLDER");
    expect(row.skins).toBe("skins/xue");
    expect(row.workDir).toBe(`art/_src/${ICON}/（无 prompt.md）`);
  });

  it("缺图：配置引用了，资源清单里没有", () => {
    const row = rowOf(buildCatalog(fixtureRoot()), ART);
    expect(row.status).toBe("缺图");
    expect(row.runtimeFile).toBe("");
    expect(row.license).toBe("");
    expect(row.finalSource).toBe("无");
  });
});

describe("buildCatalog: 中文名与用在哪", () => {
  it("资源 ID → 配置行 → 文案键 → 中文；同对象的其他图沿用；查不到留空", () => {
    const rows = buildCatalog(fixtureRoot());
    expect(rowOf(rows, SPRITE).name).toBe("青丘狐灵");
    expect(rowOf(rows, ART).name).toBe("青丘狐灵");
    expect(rowOf(rows, PORTRAIT).name).toBe("青丘狐灵");
    expect(rowOf(rows, ICON).name).toBe("青冥剑·一式");
    expect(rowOf(rows, HUD).name).toBe("");
  });

  it("列出配置行、地图点位与资源清单增量，多处用分号隔开", () => {
    const rows = buildCatalog(fixtureRoot());
    expect(rowOf(rows, SPRITE).usedIn).toBe("monster/monster_templates.yaml m101");
    expect(rowOf(rows, FLARE).usedIn).toBe("monster/monster_templates.yaml m102; data/assets/registry.yaml flare_sprites");
    expect(rowOf(rows, LANDMARK).usedIn).toBe("地图 w01 lm_qh_guci");
    expect(rowOf(rows, LANDMARK).category).toBe("地标");
    expect(rowOf(rows, HUD).usedIn).toBe("data/assets/registry.yaml ids");
    expect(rowOf(rows, PORTRAIT).usedIn).toBe("");
  });
});

describe("catalogCsv", () => {
  it("UTF-8 带 BOM、中文表头、每个资源 ID 一行、不含本机绝对路径", () => {
    const paths = fixtureRoot();
    const rows = buildCatalog(paths);
    const csv = catalogCsv(rows);
    expect(csv.startsWith("﻿资源ID,中文名,类别,用在哪,状态,当前运行文件,定稿源文件,工作目录,许可行,皮肤\r\n")).toBe(true);
    expect(rows.map((r) => r.id)).toEqual([...new Set(rows.map((r) => r.id))].sort());
    expect(rows).toHaveLength(6 + 1);
    expect(csv).not.toContain(paths.root);
    expect(csv).toContain(`"monster/monster_templates.yaml m102; data/assets/registry.yaml flare_sprites"`);
  });
});
