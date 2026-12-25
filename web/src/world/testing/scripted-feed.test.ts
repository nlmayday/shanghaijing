import { describe, expect, it } from "vitest";
import { MonsterRank } from "../../gen/shj/v1/world_pb";
import { GroundWarningReason } from "../../gen/shj/v1/world_combat_pb";
import { parseBakedMap } from "../predict/bake-map";
import { readSampleJson } from "../predict/testing";
import { createScriptedFeed } from "./scripted-feed";

const bake = parseBakedMap(readSampleJson("expected.bake.json"));

// 总指挥 2026-12-26：技能试验页加异种词缀铭牌与地面预警的样例（P2-C23、C24 样式验收用）。
describe("试验页样例：异种词缀与地面预警", () => {
  it("affixes 打开时，前两只怪是稀有与精英并带词缀名文案键；不开时没有词缀", () => {
    const feed = createScriptedFeed(bake, { affixes: true });
    try {
      const monsters = [...feed.store.get().entities.values()].sort((a, b) => Number(a.id - b.id));
      expect(monsters[0]).toMatchObject({ rank: MonsterRank.RARE, affixNameKey: "loc.monster.affix.echo.name" });
      expect(monsters[1]).toMatchObject({ rank: MonsterRank.ELITE, affixNameKey: "loc.monster.affix.rift.name" });
    } finally {
      feed.dispose();
    }
    const plain = createScriptedFeed(bake);
    try {
      expect([...plain.store.get().entities.values()].every((e) => e.affixNameKey === "")).toBe(true);
    } finally {
      plain.dispose();
    }
  });

  it("groundWarnings：发一条回响、一条裂地的地面预警，按服务端时刻从现在到落地", () => {
    const feed = createScriptedFeed(bake, { affixes: true });
    try {
      feed.groundWarnings(3000);
      const ws = [...feed.store.get().groundWarnings.values()];
      expect(ws.map((w) => w.reason).sort()).toEqual([GroundWarningReason.AFFIX_ECHO, GroundWarningReason.AFFIX_RIFT]);
      for (const w of ws) expect(Number(w.landsAtUnixMs - w.startsAtUnixMs)).toBe(3000);
    } finally {
      feed.dispose();
    }
  });
});
