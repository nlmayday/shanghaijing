import { describe, expect, it } from "vitest";
import { createAssetLoader, type AssetIssue } from "../../assets/loader";
import { rid } from "../../assets/manifest";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import { classSpriteId, layersFor, monsterSpriteId, npcLookOf, npcSpriteId, PLAYER_LAYERS } from "./appearance";

describe("实体到资源 ID", () => {
  it("怪物按模板 ID 规则取精灵 ID", () => {
    expect(monsterSpriteId("m101")).toBe("MON_M101_DEFAULT_SPRITE_V001");
    expect(monsterSpriteId("mon_test")).toBe("MON_MONTEST_DEFAULT_SPRITE_V001");
  });

  it("玩家叠分层精灵，怪物与木桩用单层", () => {
    expect(layersFor({ kind: EntityKind.PLAYER, templateId: "" })).toEqual(PLAYER_LAYERS);
    expect(layersFor({ kind: EntityKind.MONSTER, templateId: "m102" })).toEqual([monsterSpriteId("m102")]);
    expect(layersFor({ kind: EntityKind.DUMMY, templateId: "" })).toEqual([rid("MON_TESTDUMMY_DEFAULT_SPRITE_V001")]);
  });

  it("清单里找不到的资源 ID：不抛异常、只上报一次，调用方拿到缺失结果可画占位", async () => {
    const issues: AssetIssue[] = [];
    const loader = createAssetLoader<string>({
      baseUrl: "packs/",
      loadManifest: () => Promise.resolve({ version: 1 as const, build: null, entries: new Map() }),
      fetchResource: () => Promise.resolve("x"),
      expectedBuild: null,
      report: (i) => issues.push(i),
    });
    const id = monsterSpriteId("m999");
    expect(loader.peek(id).status).toBe("loading");
    await loader.get(id);
    expect(loader.peek(id).status).toBe("missing");
    expect(loader.peek(id).status).toBe("missing");
    await loader.get(id);
    expect(issues).toEqual([{ kind: "missing-id", id: "MON_M999_DEFAULT_SPRITE_V001" }]);
  });
});

describe("NPC 外观（P2-C14）", () => {
  it("NPC 先用角色分层占位（Flare 人形），不用木桩", () => {
    expect(layersFor({ kind: EntityKind.NPC, templateId: "" })).toEqual(PLAYER_LAYERS);
  });
});

// NPC 正式精灵（后端 94546701）：资源 ID 按 npc_id 推，同怪物按模板 ID 推；清单里没有的保持原来的分层占位。
describe("NPC 正式精灵", () => {
  it("资源 ID：去掉 npc_ 前缀与下划线、大写，CHR_NPC<…>_DEFAULT_SPRITE_V001；写法不合规时没有", () => {
    expect(npcSpriteId("npc_sh_01")).toBe("CHR_NPCSH01_DEFAULT_SPRITE_V001");
    expect(npcSpriteId("npc_qm_02")).toBe("CHR_NPCQM02_DEFAULT_SPRITE_V001");
    expect(npcSpriteId("")).toBeNull();
    expect(npcSpriteId("sh_01")).toBeNull();
    expect(npcSpriteId("npc_a b")).toBeNull();
  });

  it("清单里有（或还在加载）时用它单层", () => {
    expect(layersFor({ kind: EntityKind.NPC, templateId: "", npcId: "npc_sh_01" }, () => "ready")).toEqual([rid("CHR_NPCSH01_DEFAULT_SPRITE_V001")]);
    expect(layersFor({ kind: EntityKind.NPC, templateId: "", npcId: "npc_sh_01" }, () => "loading")).toEqual([rid("CHR_NPCSH01_DEFAULT_SPRITE_V001")]);
  });

  it("清单里没有或加载失败时保持原来的表现（临时外观表，再不行 Flare 分层）", () => {
    expect(npcLookOf("npc_qh_03")).not.toBeNull();
    expect(layersFor({ kind: EntityKind.NPC, templateId: "", npcId: "npc_qh_03" }, () => "missing")).toEqual(npcLookOf("npc_qh_03")?.layers);
    expect(layersFor({ kind: EntityKind.NPC, templateId: "", npcId: "npc_zz_99" }, () => "failed")).toEqual(PLAYER_LAYERS);
  });
});

describe("玩家按门派用正式序列帧（主角定稿接入，总指挥 2026-12-16）", () => {
  const ready = () => "ready" as const;
  const missing = () => "missing" as const;

  it("门派精灵 ID：CHR_<门派大写>_DEFAULT_SPRITE_V001；门派为空或写法不合规时没有", () => {
    expect(classSpriteId("qmj")).toBe("CHR_QMJ_DEFAULT_SPRITE_V001");
    expect(classSpriteId("")).toBeNull();
    expect(classSpriteId("q m")).toBeNull();
  });

  it("清单里有门派精灵（或还在加载）时玩家用它单层", () => {
    expect(layersFor({ kind: EntityKind.PLAYER, templateId: "", classId: "qmj" }, ready)).toEqual([rid("CHR_QMJ_DEFAULT_SPRITE_V001")]);
    expect(layersFor({ kind: EntityKind.PLAYER, templateId: "", classId: "qmj" }, () => "loading")).toEqual([rid("CHR_QMJ_DEFAULT_SPRITE_V001")]);
  });

  it("门派还没有精灵（清单缺失或加载失败）时退回 Flare 分层", () => {
    expect(layersFor({ kind: EntityKind.PLAYER, templateId: "", classId: "zyw" }, missing)).toEqual(PLAYER_LAYERS);
    expect(layersFor({ kind: EntityKind.PLAYER, templateId: "", classId: "zyw" }, () => "failed")).toEqual(PLAYER_LAYERS);
  });

  it("NPC 不受影响，仍是 Flare 分层", () => {
    expect(layersFor({ kind: EntityKind.NPC, templateId: "", classId: "qmj" }, ready)).toEqual(PLAYER_LAYERS);
  });
});

// ISS-330：教学狐灵 m101_tut 与普通狐灵同一套外观（服务端登记的是 Flare 占位图），客户端按别名取 m101 的图集。
describe("怪物外观别名", () => {
  it("教学狐灵用普通狐灵的精灵", () => {
    expect(String(monsterSpriteId("m101_tut"))).toBe("MON_M101_DEFAULT_SPRITE_V001");
    expect(String(monsterSpriteId("m102"))).toBe("MON_M102_DEFAULT_SPRITE_V001");
  });
});
