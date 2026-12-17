// w01 九名 NPC 的临时外观（总指挥 2026-12-17）：按 npc_id 查表，资源走清单 ID，染色取 world palette。
import { describe, expect, it } from "vitest";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import { layersFor, npcLookOf, PLAYER_LAYERS } from "./appearance";
import { PALETTE_KEYS } from "./palette";

const W01 = ["npc_qh_01", "npc_qh_02", "npc_qh_03", "npc_qh_04", "npc_qh_05", "npc_qh_06", "npc_qh_07", "npc_wl_02", "npc_qm_02"];
const FEMALE = new Set(["npc_qh_04", "npc_qh_07", "npc_wl_02"]);
const look = (id: string) => {
  const l = npcLookOf(id);
  if (l === null) throw new Error(`no look for ${id}`);
  return l;
};

describe("w01 NPC 临时外观", () => {
  it("九名各有一套，两两不同；染色与层一一对应，染色键都在 palette 里", () => {
    const sigs = W01.map((id) => JSON.stringify(look(id)));
    expect(new Set(sigs).size).toBe(W01.length);
    for (const id of W01) {
      const l = look(id);
      expect(l.tints).toHaveLength(l.layers.length);
      for (const t of l.tints) if (t !== null) expect(PALETTE_KEYS).toContain(t);
    }
  });

  it("阿绫、祁小锤、鹿青崖用女性底，其余男性；不混用", () => {
    for (const id of W01) {
      const prefix = FEMALE.has(id) ? "CHR_FLAREFEMALE_" : "CHR_FLAREMALE_";
      expect(look(id).layers.every((l) => l.startsWith(prefix))).toBe(true);
    }
  });

  it("不拿剑；祁小锤拿锻锤", () => {
    for (const id of W01) expect(look(id).layers.some((l) => /SWORD|ZWEIHANDER|DAGGER/u.test(l))).toBe(false);
    expect(look("npc_qh_07").layers).toContain("CHR_FLAREFEMALE_SMITHHAMMER_SPRITE_V001");
  });

  it("layersFor：有表的 NPC 按表，没有的 NPC 仍用默认分层", () => {
    expect(layersFor({ kind: EntityKind.NPC, templateId: "", npcId: "npc_qh_02" })).toEqual(look("npc_qh_02").layers);
    expect(layersFor({ kind: EntityKind.NPC, templateId: "", npcId: "npc_none_99" })).toEqual(PLAYER_LAYERS);
    expect(npcLookOf("npc_none_99")).toBeNull();
  });
});

// 山海城十二名服务 NPC（总指挥 2026-12-17，town01）：照 w01 做法，按半身立绘主色、性别、职业各配一套。
const TOWN = Array.from({ length: 12 }, (_, i) => `npc_sh_${String(i + 1).padStart(2, "0")}`);
const TOWN_FEMALE = new Set(["npc_sh_04", "npc_sh_06", "npc_sh_12"]);

describe("town01 NPC 临时外观", () => {
  it("十二名各有一套，与 w01 九名合起来两两不同；染色键都在 palette 里", () => {
    const sigs = [...W01, ...TOWN].map((id) => JSON.stringify(look(id)));
    expect(new Set(sigs).size).toBe(W01.length + TOWN.length);
    for (const id of TOWN) {
      const l = look(id);
      expect(l.tints).toHaveLength(l.layers.length);
      for (const t of l.tints) if (t !== null) expect(PALETTE_KEYS).toContain(t);
    }
  });

  it("议事执事、登记吏、司仪用女性底，其余男性；不拿剑；炼器师拿锻锤", () => {
    for (const id of TOWN) {
      const prefix = TOWN_FEMALE.has(id) ? "CHR_FLAREFEMALE_" : "CHR_FLAREMALE_";
      expect(look(id).layers.every((l) => l.startsWith(prefix))).toBe(true);
      expect(look(id).layers.some((l) => /SWORD|ZWEIHANDER|DAGGER|AXE/u.test(l))).toBe(false);
    }
    expect(look("npc_sh_10").layers).toContain("CHR_FLAREMALE_SMITHHAMMER_SPRITE_V001");
  });
});

// 黑水泽泽畔寨六名 NPC（总指挥 2026-12-17，w02）：照 w01 做法按半身立绘配。苏蘅女性；墨铆拿锻锤；乌伯撑篙、乌照江持长兵用长杖代替。
const W02 = ["npc_bs_01", "npc_bs_02", "npc_bs_04", "npc_bs_05", "npc_zy_02", "npc_xs_01"];
const W02_FEMALE = new Set(["npc_bs_01"]);

describe("w02 NPC 临时外观", () => {
  it("六名各有一套，与 w01、town01 合起来两两不同；染色键都在 palette 里", () => {
    const sigs = [...W01, ...TOWN, ...W02].map((id) => JSON.stringify(look(id)));
    expect(new Set(sigs).size).toBe(W01.length + TOWN.length + W02.length);
    for (const id of W02) {
      const l = look(id);
      expect(l.tints).toHaveLength(l.layers.length);
      for (const t of l.tints) if (t !== null) expect(PALETTE_KEYS).toContain(t);
    }
  });

  it("苏蘅用女性底，其余男性；不拿剑斧；墨铆拿锻锤，乌伯、乌照江拿长杖", () => {
    for (const id of W02) {
      const prefix = W02_FEMALE.has(id) ? "CHR_FLAREFEMALE_" : "CHR_FLAREMALE_";
      expect(look(id).layers.every((l) => l.startsWith(prefix))).toBe(true);
      expect(look(id).layers.some((l) => /SWORD|ZWEIHANDER|DAGGER|AXE/u.test(l))).toBe(false);
    }
    expect(look("npc_bs_05").layers).toContain("CHR_FLAREMALE_SMITHHAMMER_SPRITE_V001");
    expect(look("npc_bs_02").layers).toContain("CHR_FLAREMALE_GREATSTAFF_SPRITE_V001");
    expect(look("npc_xs_01").layers).toContain("CHR_FLAREMALE_GREATSTAFF_SPRITE_V001");
  });
});
