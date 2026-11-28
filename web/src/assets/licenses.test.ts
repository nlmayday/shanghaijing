import { describe, expect, it } from "vitest";
import { parseLicenses } from "./licenses";

const row = {
  resource_id: "FLARE_EMPYREAN_CAMPAIGN",
  generation_tool_model: "External: Flare",
  manual_modification: "Converted",
  date: "2026-11-28",
  originality_statement: "Not original. CC-BY-SA 3.0",
};

describe("版权信息数据", () => {
  it("解析 ASSET_LICENSES.csv 的构建产物", () => {
    expect(parseLicenses([row])).toEqual([
      { resourceId: row.resource_id, source: row.generation_tool_model, modification: row.manual_modification, date: row.date, statement: row.originality_statement },
    ]);
  });

  it("外部素材排在前面，其余按资源 ID", () => {
    const own = { ...row, resource_id: "AAA_X_Y_ICON_V001", generation_tool_model: "OpenAI" };
    expect(parseLicenses([own, row]).map((r) => r.resourceId)).toEqual(["FLARE_EMPYREAN_CAMPAIGN", "AAA_X_Y_ICON_V001"]);
  });

  it("格式不对时拒绝", () => {
    expect(() => parseLicenses({})).toThrow();
    expect(() => parseLicenses([{ resource_id: "x" }])).toThrow(/generation_tool_model/u);
  });
});
