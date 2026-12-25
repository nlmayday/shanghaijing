import { describe, expect, it } from "vitest";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { dialogueChooseSpec, movePin, nextPins, questAbandonSpec, questAcceptSpec, questPinSetSpec, questSubmitSpec } from "./quest-commands";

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

// P2-C22：手动置顶整份替换（quest_pin_set.quest_ids 按玩家顺序，最多 8，空表清空）。
describe("任务置顶命令（P2-C22）", () => {
  it("命令体是完整的置顶顺序，操作 QUEST_PIN_SET", () => {
    const p = questPinSetSpec(["mq102", "sq1"]).build(ctx);
    if (p.case !== "assetCommand") throw new Error("not an asset command");
    const c = p.value as unknown as { operation: AssetOperation; body: { case?: string; value?: { questIds?: string[] } } };
    expect(c.operation).toBe(AssetOperation.QUEST_PIN_SET);
    expect(c.body.case).toBe("questPinSet");
    expect(c.body.value?.questIds).toEqual(["mq102", "sq1"]);
  });

  it("置顶加在最后，取消置顶去掉它，其余顺序不变；重复置顶不重复", () => {
    expect(nextPins(["a", "b"], "c", true)).toEqual(["a", "b", "c"]);
    expect(nextPins(["a", "b", "c"], "b", false)).toEqual(["a", "c"]);
    expect(nextPins(["a"], "a", true)).toEqual(["a"]);
    expect(nextPins([], "x", false)).toEqual([]);
  });
});

describe("置顶上移下移（P2-C22）", () => {
  it("和相邻的一条换位；到头不动；不在置顶里不动", () => {
    expect(movePin(["a", "b", "c"], "b", -1)).toEqual(["b", "a", "c"]);
    expect(movePin(["a", "b", "c"], "b", 1)).toEqual(["a", "c", "b"]);
    expect(movePin(["a", "b"], "a", -1)).toEqual(["a", "b"]);
    expect(movePin(["a", "b"], "b", 1)).toEqual(["a", "b"]);
    expect(movePin(["a"], "x", 1)).toEqual(["a"]);
  });
});

describe("对白选择命令（P2-S07f）", () => {
  it("NPC 实体、对白 ID、选项 ID，操作 DIALOGUE_CHOOSE", () => {
    const p = dialogueChooseSpec(7n, "dlg_mq101_c01", "mq101_nod").build(ctx);
    if (p.case !== "assetCommand") throw new Error("not an asset command");
    const c = p.value as unknown as { operation: AssetOperation; body: { case?: string; value?: Record<string, unknown> } };
    expect(c.operation).toBe(AssetOperation.DIALOGUE_CHOOSE);
    expect(c.body.case).toBe("dialogueChoose");
    expect(c.body.value).toMatchObject({ npcEntityId: 7n, dialogueId: "dlg_mq101_c01", optionId: "mq101_nod" });
  });
});
