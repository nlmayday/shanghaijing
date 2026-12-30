import { readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { parse as parseYaml } from "yaml";
import { describe, expect, it } from "vitest";
import { parseLicenses } from "./licenses.ts";
import { collectMapResourceIds, collectRegistry, loadExtras } from "./registry.ts";

// P2-D13: the resource manifest increment of phase P2. Everything the stage's
// configuration refers to has an entry (a placeholder while no final art), the
// three new classes' character sprites map to Flare, and the licences are
// registered.

const repoRoot = resolve(import.meta.dirname, "..", "..", "..");
const configDir = join(repoRoot, "data", "config");
const mapsDir = join(repoRoot, "data", "maps");
const extrasFile = join(repoRoot, "data", "assets", "registry.yaml");
const scopeFile = join(repoRoot, "data", "schema", "_common", "stage_scope.yaml");

const manifestIds = (): Set<string> => {
  const extras = loadExtras(extrasFile);
  return new Set([...collectRegistry({ configDir, mapsDir }), ...extras.ids]);
};

const scope = parseYaml(readFileSync(scopeFile, "utf8")) as { resources: string[]; classes: string[] };

describe("P2-D13 resource manifest increment", () => {
  it("every resource of the stage resource list is in the manifest registry", () => {
    const ids = manifestIds();
    const missing = scope.resources.filter((id) => !ids.has(id));
    expect(missing).toEqual([]);
  });

  it("the stage list names the other classes' 24 skill icons, status and item icons", () => {
    const res = new Set(scope.resources);
    const skillIcons = [...res].filter((id) => /^SKL_(ZYW|BCD|WLY)[A-Z0-9]+_DEFAULT_ICON_V001$/.test(id));
    expect(skillIcons).toHaveLength(24);
    for (const id of ["EQP_EQLQWPNQM_DEFAULT_ICON_V001", "EQP_EQZJWRIST_DEFAULT_ICON_V001", "EQP_MATREFLQ_DEFAULT_ICON_V001", "EQP_SHOPHP01_DEFAULT_ICON_V001", "CHR_NPC_QH01_BUST_V001", "MON_M105_DEFAULT_SPRITE_V001"]) {
      expect(res.has(id), id).toBe(true);
    }
  });

  it("map-source resources are all in the registry too", () => {
    const ids = manifestIds();
    expect([...collectMapResourceIds(mapsDir)].filter((id) => !ids.has(id))).toEqual([]);
  });

  it("the three new classes' character sprites map to Flare with a licence row each", () => {
    const extras = loadExtras(extrasFile);
    const licenses = parseLicenses(readFileSync(join(repoRoot, "ASSET_LICENSES.csv"), "utf8"));
    for (const cls of ["ZYW", "BCD", "WLY"]) {
      const id = `CHR_${cls}_DEFAULT_SPRITE_V001`;
      const alias = extras.aliases.find((a) => a.id === id);
      expect(alias, `${id} flare mapping`).toBeDefined();
      expect(alias?.path).toMatch(/^sprites\/avatar\/(male|female)\/[a-z_]+\.json$/);
      const row = licenses.get(alias?.license ?? "");
      expect(row, `licence row ${alias?.license}`).toBeDefined();
      expect(JSON.stringify(row)).toContain("CC-BY-SA 3.0");
    }
  });
});
