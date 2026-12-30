// GM 测试页（P2-D09）的表单拼装：页面只收输入、拼成 protojson 请求体，不算任何玩法数值。
import { describe, expect, it } from "vitest";
import {
  buildGrant,
  buildQuest,
  buildRealmNode,
  buildRename,
  buildSample,
  commandFailure,
  FormError,
  groupCells,
  parseAffixes,
  parseCurrencies,
  parseStacks,
  type GrantInput,
} from "./forms";

const EMPTY_EQUIP = { templateId: "", qualityId: "", itemLevel: "", aptitude: "", affixes: "", slot: "", bound: false };
const EMPTY: GrantInput = { characterId: "131695340519690240", stacks: "", equipment: EMPTY_EQUIP, currencies: "", cultivation: "" };

function fieldOf(fn: () => unknown): string {
  try {
    fn();
  } catch (e) {
    if (e instanceof FormError) return e.field;
    throw e;
  }
  return "";
}

describe("堆叠行", () => {
  it("每行：模板 数量 [格位] [bound]，数量按字符串发", () => {
    expect(parseStacks("potion_hp_1 5\n\n  mat_iron 20 3 bound  ")).toEqual([
      { templateId: "potion_hp_1", amount: "5", bound: false },
      { templateId: "mat_iron", amount: "20", slot: 3, bound: true },
    ]);
  });
  it("数量不是正整数时报字段错", () => {
    expect(fieldOf(() => parseStacks("potion_hp_1 0"))).toBe("stacks");
    expect(fieldOf(() => parseStacks("potion_hp_1 -2"))).toBe("stacks");
    expect(fieldOf(() => parseStacks("potion_hp_1"))).toBe("stacks");
    expect(fieldOf(() => parseStacks("potion_hp_1 2 x"))).toBe("stacks");
  });
});

describe("货币行与词条", () => {
  it("货币每行：币种 数量", () => {
    expect(parseCurrencies("SPIRIT_STONE 500")).toEqual([{ currencyId: "SPIRIT_STONE", amount: "500" }]);
    expect(fieldOf(() => parseCurrencies("SPIRIT_STONE 1.5"))).toBe("currencies");
  });
  it("词条：逗号分隔的 词条:档位", () => {
    expect(parseAffixes("atk_flat:2, crit_rate:1")).toEqual([
      { affixId: "atk_flat", tier: 2 },
      { affixId: "crit_rate", tier: 1 },
    ]);
    expect(parseAffixes(" ")).toEqual([]);
    expect(fieldOf(() => parseAffixes("atk_flat"))).toBe("affixes");
  });
});

describe("发放请求", () => {
  it("只填修为与货币：没有 stacks、equipment 键", () => {
    expect(buildGrant({ ...EMPTY, currencies: "SPIRIT_STONE 100", cultivation: "3000" }, "r1")).toEqual({
      characterId: "131695340519690240",
      requestId: "r1",
      currencies: [{ currencyId: "SPIRIT_STONE", amount: "100" }],
      cultivation: "3000",
    });
  });
  it("装备：资质按倍率换成百万分比，可选项不填不发", () => {
    const body = buildGrant(
      { ...EMPTY, equipment: { ...EMPTY_EQUIP, templateId: "eq_sword_1", qualityId: "LING", aptitude: "1.2", affixes: "atk_flat:2", slot: "4", bound: true } },
      "r2",
    );
    expect(body.equipment).toEqual([
      { templateId: "eq_sword_1", qualityId: "LING", aptitudeMicro: "1200000", affixes: [{ affixId: "atk_flat", tier: 2 }], slot: 4, bound: true },
    ]);
  });
  it("装备只填模板不填品阶报字段错", () => {
    expect(fieldOf(() => buildGrant({ ...EMPTY, equipment: { ...EMPTY_EQUIP, templateId: "eq_sword_1" } }, "r"))).toBe("qualityId");
  });
  it("资质写错报字段错", () => {
    expect(fieldOf(() => buildGrant({ ...EMPTY, equipment: { ...EMPTY_EQUIP, templateId: "a", qualityId: "b", aptitude: "x" } }, "r"))).toBe("aptitude");
  });
  it("什么都没填、或没填角色 ID：报错", () => {
    expect(fieldOf(() => buildGrant(EMPTY, "r"))).toBe("grantEmpty");
    expect(fieldOf(() => buildGrant({ ...EMPTY, characterId: " ", cultivation: "1" }, "r"))).toBe("characterId");
  });
});

describe("其余请求", () => {
  it("设节点", () => {
    expect(buildRealmNode(" 7 ", "3", "r")).toEqual({ characterId: "7", requestId: "r", node: 3 });
    expect(fieldOf(() => buildRealmNode("7", "", "r"))).toBe("node");
  });
  it("任务跳转", () => {
    expect(buildQuest("7", " q_main_01 ", "ACTIVE", "r")).toEqual({ characterId: "7", requestId: "r", questId: "q_main_01", state: "ACTIVE" });
    expect(fieldOf(() => buildQuest("7", "", "ACTIVE", "r"))).toBe("questId");
  });
  it("掉落抽样：种子按字符串，节点可选", () => {
    expect(buildSample({ monsterId: "m101", seedFrom: "1", count: "1000", node: "" })).toEqual({ monsterId: "m101", seedFrom: "1", count: 1000 });
    expect(buildSample({ monsterId: "m101", seedFrom: "9", count: "10", node: "4" })).toEqual({ monsterId: "m101", seedFrom: "9", count: 10, node: 4 });
    expect(fieldOf(() => buildSample({ monsterId: "m101", seedFrom: "", count: "10", node: "" }))).toBe("seedFrom");
    expect(fieldOf(() => buildSample({ monsterId: "", seedFrom: "1", count: "10", node: "" }))).toBe("monsterId");
  });
});

describe("抽样结果分组", () => {
  it("按维度分组，按次数降序，占比是 次数/死亡数 的百分比文本", () => {
    const groups = groupCells({
      deaths: 200,
      cells: [
        { dimension: "GRADE", key: "LING", count: "20" },
        { dimension: "ROLL", key: "equip", count: "200" },
        { dimension: "GRADE", key: "BAO", count: "170" },
      ],
    });
    expect(groups).toEqual([
      { dimension: "GRADE", rows: [{ key: "BAO", count: 170, share: "85.00%" }, { key: "LING", count: 20, share: "10.00%" }] },
      { dimension: "ROLL", rows: [{ key: "equip", count: 200, share: "100.00%" }] },
    ]);
  });
  it("没有死亡数时占比为空", () => {
    expect(groupCells({ cells: [{ dimension: "ROLL", key: "a", count: "1" }] })[0]?.rows[0]?.share).toBe("");
  });
});

describe("资产命令结果", () => {
  it("HTTP 200 但结果不是 SUCCESS：取出原因码", () => {
    expect(commandFailure({ result: { result: "ASSET_RESULT_REJECTED", errorCode: "ERROR_CODE_BAG_FULL" } })).toEqual({
      code: "ERROR_CODE_BAG_FULL",
      detail: "ASSET_RESULT_REJECTED",
    });
    expect(commandFailure({ result: { result: "ASSET_RESULT_SUCCESS" } })).toBeUndefined();
    expect(commandFailure({ monsterId: "m" })).toBeUndefined();
  });
});

describe("改名", () => {
  it("演练不带哈希；执行带演练返回的哈希（snake_case）", () => {
    expect(buildRename(undefined)).toEqual({ execute: false });
    expect(buildRename("abc")).toEqual({ execute: true, plan_hash: "abc" });
  });
});
