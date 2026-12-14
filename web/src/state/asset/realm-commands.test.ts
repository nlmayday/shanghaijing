import { describe, expect, it } from "vitest";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { breakthroughSpec } from "./realm-commands";

const ctx = { requestId: "r-1", configHash: "cfg-1", clientBuild: "test" };

describe("突破命令（B09）", () => {
  it("命令体写目标节点；操作为 REALM_BREAKTHROUGH；没有物品目标", () => {
    const p = breakthroughSpec(5).build(ctx);
    if (p.case !== "assetCommand") throw new Error("not an asset command");
    const c = p.value as unknown as { operation: AssetOperation; targetIds: string[]; body: { case?: string; value?: Record<string, unknown> } };
    expect(c.operation).toBe(AssetOperation.REALM_BREAKTHROUGH);
    expect(c.targetIds).toEqual([]);
    expect(c.body.case).toBe("realmBreakthrough");
    expect(c.body.value).toMatchObject({ targetNode: 5 });
  });

  it("按钮键按目标节点区分", () => {
    expect(breakthroughSpec(5).key).not.toBe(breakthroughSpec(9).key);
  });
});
