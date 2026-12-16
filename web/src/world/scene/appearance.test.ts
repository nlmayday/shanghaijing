import { describe, expect, it } from "vitest";
import { createAssetLoader, type AssetIssue } from "../../assets/loader";
import { rid } from "../../assets/manifest";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import { classSpriteId, layersFor, monsterSpriteId, PLAYER_LAYERS } from "./appearance";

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
