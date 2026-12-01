import { describe, expect, it } from "vitest";
import { CLASS_IDS } from "./roster-data";
import { sectArt } from "./sect-art";

describe("门派美术的资源 ID", () => {
  it("四门派各有建角展示图与门派徽记，按 03_content 的 ID 写法", () => {
    expect(CLASS_IDS.map((id) => sectArt(id))).toEqual([
      { portrait: "CHR_QMJ_DEFAULT_PORTRAIT_V001", emblem: "UI_QMJ_DEFAULT_EMBLEM_V001", tone: "qingming" },
      { portrait: "CHR_ZYW_DEFAULT_PORTRAIT_V001", emblem: "UI_ZYW_DEFAULT_EMBLEM_V001", tone: "zhenyue" },
      { portrait: "CHR_BCD_DEFAULT_PORTRAIT_V001", emblem: "UI_BCD_DEFAULT_EMBLEM_V001", tone: "baicao" },
      { portrait: "CHR_WLY_DEFAULT_PORTRAIT_V001", emblem: "UI_WLY_DEFAULT_EMBLEM_V001", tone: "wanling" },
    ]);
  });

  it("服务端给了不认识的门派：没有图（界面退回纯色底），不抛错", () => {
    expect(sectArt("xyz")).toBeNull();
  });
});
