import { describe, expect, it } from "vitest";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { questAbandonSpec } from "./quest-commands";

const ctx = { requestId: "r-1", configHash: "cfg-1", clientBuild: "test" };

describe("放弃任务命令（B13）", () => {
  it("命令体写任务 ID；操作为 QUEST_ABANDON；没有物品目标", () => {
    const p = questAbandonSpec("q_side_1").build(ctx);
    if (p.case !== "assetCommand") throw new Error("not an asset command");
    const c = p.value as unknown as { operation: AssetOperation; targetIds: string[]; body: { case?: string; value?: Record<string, unknown> } };
    expect(c.operation).toBe(AssetOperation.QUEST_ABANDON);
    expect(c.targetIds).toEqual([]);
    expect(c.body.case).toBe("questAbandon");
    expect(c.body.value).toMatchObject({ questId: "q_side_1" });
  });

  it("按钮键按任务区分", () => {
    expect(questAbandonSpec("a").key).not.toBe(questAbandonSpec("b").key);
  });
});
