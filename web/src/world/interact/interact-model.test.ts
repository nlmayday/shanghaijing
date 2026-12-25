import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { QuestObjectiveSchema, QuestState, QuestTrackSchema } from "../../gen/shj/v1/world_progress_pb";
import { nearestInteract, pendingInteractIds } from "./interact-model";

const obj = (id: string, markerId: string, done = false) => create(QuestObjectiveSchema, { objectiveId: id, interactMarkerId: markerId, current: done ? 1n : 0n, required: 1n, done });
const quest = (questId: string, state: QuestState, objectives: ReturnType<typeof obj>[]) => create(QuestTrackSchema, { questId, state, objectives });

// P2-S07f：交互按钮只在任务日志里有对应的、未完成的交互目标时出现（客户端不判条件，服务端再校验）。
describe("等待交互的标记", () => {
  it("进行中任务里未完成、带交互点的目标；完成的、不是交互的、任务不在进行中的不算", () => {
    const ids = pendingInteractIds([
      quest("mq102", QuestState.ACTIVE, [obj("o1", "int_qh_mq102_1", true), obj("o2", "int_qh_mq102_2"), obj("o3", "")]),
      quest("mq9", QuestState.COMPLETABLE, [obj("o1", "int_x")]),
    ]);
    expect([...ids]).toEqual(["int_qh_mq102_2"]);
  });
});

describe("身边可交互的点", () => {
  const markers = [
    { id: "int_a", type: "INTERACT", xMm: 10_000, yMm: 10_000, enabled: true, artId: null },
    { id: "int_b", type: "INTERACT", xMm: 11_500, yMm: 10_000, enabled: true, artId: null },
    { id: "lm_c", type: "LANDMARK", xMm: 10_000, yMm: 10_000, enabled: true, artId: null },
  ];

  it("只看在等交互的 INTERACT 标记，取半径内最近的一个", () => {
    expect(nearestInteract(markers, new Set(["int_a", "int_b"]), { x: 11.2, y: 10 }, 2)).toEqual({ markerId: "int_b", distM: 0.3 });
    expect(nearestInteract(markers, new Set(["int_a"]), { x: 11.2, y: 10 }, 2)?.markerId).toBe("int_a");
  });

  it("半径外、没有在等的、或类型不对的不算", () => {
    expect(nearestInteract(markers, new Set(["int_a"]), { x: 13, y: 10 }, 2)).toBeNull();
    expect(nearestInteract(markers, new Set(), { x: 10, y: 10 }, 2)).toBeNull();
    expect(nearestInteract(markers, new Set(["lm_c"]), { x: 10, y: 10 }, 2)).toBeNull();
  });
});
