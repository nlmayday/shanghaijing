// NPC 半身立绘的资源 ID：按 NPC ID 推（npc_qh_01 → CHR_NPC_QH01_BUST_V001），不认得的 ID 不出图。
import { describe, expect, it } from "vitest";
import { npcBustId } from "./npc-art";

describe("NPC 半身立绘资源 ID", () => {
  it("npc_<地区>_<序号> 换成 CHR_NPC_<地区大写><序号>_BUST_V001", () => {
    expect(npcBustId("npc_qh_01")).toBe("CHR_NPC_QH01_BUST_V001");
    expect(npcBustId("npc_wl_02")).toBe("CHR_NPC_WL02_BUST_V001");
    expect(npcBustId("npc_sh_12")).toBe("CHR_NPC_SH12_BUST_V001");
  });

  it("格式不对的 ID 返回 null（窗口不留立绘位）", () => {
    for (const id of ["", "npc_qh", "npc_qh_1x", "foo_qh_01", "npc_QH_01", "npc_qh_01_stand"]) expect(npcBustId(id)).toBeNull();
  });
});
