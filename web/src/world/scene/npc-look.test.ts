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
    expect(layersFor({ kind: EntityKind.NPC, templateId: "", npcId: "npc_sh_01" })).toEqual(PLAYER_LAYERS);
    expect(npcLookOf("npc_sh_01")).toBeNull();
  });
});
