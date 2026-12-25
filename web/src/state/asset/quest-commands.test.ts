import { describe, expect, it } from "vitest";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { questAbandonSpec, questAcceptSpec, questSubmitSpec } from "./quest-commands";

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

// P2-C08：在 NPC 处接取与交付（服务端判定能不能接、能不能交，客户端不预判）。
describe("接取与交付命令（P2-C08）", () => {
  const built = (spec: ReturnType<typeof questAcceptSpec>) => {
    const p = spec.build(ctx);
    if (p.case !== "assetCommand") throw new Error("not an asset command");
    return p.value as unknown as { operation: AssetOperation; targetIds: string[]; body: { case?: string; value?: Record<string, unknown> } };
  };

  it("接取：任务 ID 与 NPC 实体 ID，操作 QUEST_ACCEPT", () => {
    const c = built(questAcceptSpec("mq102", 77n));
    expect(c.operation).toBe(AssetOperation.QUEST_ACCEPT);
    expect(c.body.case).toBe("questAccept");
    expect(c.body.value).toMatchObject({ questId: "mq102", npcEntityId: 77n });
  });

  it("交付：任务 ID 与 NPC 实体 ID，操作 QUEST_SUBMIT，没有可选奖励", () => {
    const c = built(questSubmitSpec("mq101", 77n));
    expect(c.operation).toBe(AssetOperation.QUEST_SUBMIT);
    expect(c.body.case).toBe("questSubmit");
    expect(c.body.value).toMatchObject({ questId: "mq101", npcEntityId: 77n, rewardOptionId: "" });
  });

  it("按钮键按动作和任务区分", () => {
    expect(new Set([questAcceptSpec("a", 1n).key, questSubmitSpec("a", 1n).key, questAcceptSpec("b", 1n).key]).size).toBe(3);
  });
});
