// 传送路线未开放（随黑水泽、山海城白盒合入）：协议新增错误码 TELEPORT_NOT_OPEN（2183）与阻止原因 TELEPORT_BLOCK_REASON_NOT_OPEN（13）。
// 生成代码随后端分支进 main；这里先备好文案，错误码文案按 loc.err.<错误码名小写> 取（errors.ts），阻止原因按界面档 not_open 取。
import { describe, expect, it } from "vitest";
import { TELEPORT_BLOCKS } from "../app/panels/map/map-model";
import { ErrorCode } from "../protocol/enums";
import { errorCopyKey } from "./errors";
import { hasCopy, lookupCopy } from "./index";
import { mapText } from "./map";

describe("传送路线未开放的文案", () => {
  it("错误码 TELEPORT_NOT_OPEN 有文案，写明没有传送、未扣灵石", () => {
    expect(hasCopy("loc.err.teleport_not_open")).toBe(true);
    expect(lookupCopy("loc.err.teleport_not_open")).toContain("未扣灵石");
    expect(errorCopyKey(ErrorCode.TELEPORT_NOT_OPEN)).toBe("loc.err.teleport_not_open");
  });

  it("传送窗口的阻止原因有 not_open 一档，且有文案", () => {
    expect(TELEPORT_BLOCKS).toContain("not_open");
    expect(mapText("loc.ui.map.teleport.block.not_open")).not.toBe("loc.ui.map.teleport.block.not_open");
  });
});
