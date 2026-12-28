import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { QuestKind, QuestObjectiveSchema, QuestState, QuestTrackSchema, type QuestTrack } from "../gen/shj/v1/world_progress_pb";
import { hudTrackerOf, pinnedIds, questLiveReader, questLogOf } from "./quest-live";

const obj = (id: string, current: number, required: number) => create(QuestObjectiveSchema, { objectiveId: id, descKey: `loc.quest.obj.${id}`, current: BigInt(current), required: BigInt(required), done: current >= required });
const track = (questId: string, over: MessageInitShape<typeof QuestTrackSchema> = {}): QuestTrack =>
  create(QuestTrackSchema, { questId, state: QuestState.ACTIVE, kind: QuestKind.MAIN, titleKey: `loc.quest.${questId}.name`, tracked: true, trackOrder: 1, objectives: [obj(`${questId}_o1`, 2, 5)], ...over });

describe("任务日志视图（questLogOf）", () => {

  it("目标带门派视角的全部各句（P2-B19）：原样带上供任务日志只读显示；普通目标不带", () => {
    const o = create(QuestObjectiveSchema, { objectiveId: "v", descKey: "loc.quest.obj.v", current: 0n, required: 1n, factionViews: [
      { dialogueId: "d_v01", classId: "qmj", speakerNpcId: "npc_a", textKey: "loc.dialogue.sq106.v01" },
      { dialogueId: "d_v02", classId: "zyw", speakerNpcId: "npc_b", textKey: "loc.dialogue.sq106.v02" },
    ] });
    const log = questLogOf([track("a", { objectives: [o, obj("w", 0, 1)] })]);
    const [first, second] = log.entries[0]?.objectives ?? [];
    expect(first?.factionViews).toEqual([
      { classId: "qmj", speakerNpcId: "npc_a", textKey: "loc.dialogue.sq106.v01" },
      { classId: "zyw", speakerNpcId: "npc_b", textKey: "loc.dialogue.sq106.v02" },
    ]);
    expect(second && "factionViews" in second).toBe(false);
  });

  it("状态与类别映射：进行中、可提交、奖励结算中、失败；主线、支线", () => {
    const log = questLogOf([
      track("a"),
      track("b", { state: QuestState.COMPLETABLE, kind: QuestKind.SIDE }),
      track("c", { state: QuestState.REWARDING }),
      track("d", { state: QuestState.FAILED, kind: QuestKind.SIDE }),
    ]);
    expect(log.entries.map((e) => [e.questId, e.type, e.state])).toEqual([
      ["a", "main", "in_progress"],
      ["b", "side", "submittable"],
      ["c", "main", "settling"],
      ["d", "side", "failed"],
    ]);
    expect(log.trackLimit).toBe(8);
  });

  it("目标、标题键、追踪标记取服务端；没有奖励、摘要和替代路径；可提交才有红点", () => {
    const e = questLogOf([track("a", { state: QuestState.COMPLETABLE, tracked: false })]).entries[0];
    expect(e).toMatchObject({ titleKey: "loc.quest.a.name", tracked: false, rewards: [], summaryKey: "", altPathKey: null, redDot: true });
    expect(e?.objectives).toEqual([{ objectiveId: "a_o1", textKey: "loc.quest.obj.a_o1", current: 2, required: 5, hintKey: "" }]);
  });

  it("新手引导、未标明类别归支线；不在日志里的状态（已完成、未知等）不显示，不抛错", () => {
    const log = questLogOf([
      track("t", { kind: QuestKind.TUTORIAL }),
      track("u", { kind: QuestKind.UNSPECIFIED }),
      track("x", { state: QuestState.COMPLETED }),
      track("y", { state: QuestState.UNSPECIFIED }),
      track("z", { state: 99 as QuestState }),
    ]);
    expect(log.entries.map((e) => [e.questId, e.type])).toEqual([
      ["t", "side"],
      ["u", "side"],
    ]);
  });
});

describe("HUD 追踪视图（hudTrackerOf）", () => {
  it("只取追踪的任务，按 track_order 排；标题键、第一个未完成目标、可提交标记", () => {
    const t = hudTrackerOf([
      track("b", { trackOrder: 2 }),
      track("n", { tracked: false, trackOrder: 0 }),
      track("a", { trackOrder: 1, objectives: [obj("a1", 5, 5), obj("a2", 1, 3)] }),
      track("c", { trackOrder: 3, state: QuestState.COMPLETABLE, objectives: [obj("c1", 4, 4)] }),
    ]);
    expect(t.phase).toBe("ready");
    expect(t.entries.map((e) => e.questId)).toEqual(["a", "b", "c"]);
    expect(t.entries[0]).toEqual({ questId: "a", titleKey: "loc.quest.a.name", objectiveKey: "loc.quest.obj.a2", current: 1, required: 3, submittable: false, hintKey: "" });
    expect(t.entries[2]).toMatchObject({ objectiveKey: "loc.quest.obj.c1", current: 4, required: 4, submittable: true });
    expect(t.navigatingId).toBeNull();
    expect(t.navigationFailed).toBe(false);
  });

  it("没有目标的任务：目标键为空、进度 0/0；不显示未映射状态", () => {
    const t = hudTrackerOf([track("a", { objectives: [] }), track("x", { state: QuestState.COMPLETED })]);
    expect(t.entries).toEqual([{ questId: "a", titleKey: "loc.quest.a.name", objectiveKey: "", current: 0, required: 0, submittable: false, hintKey: "" }]);
  });

  it("没有任务时为空列表", () => {
    expect(hudTrackerOf([]).entries).toEqual([]);
  });
});

describe("questLiveReader", () => {
  it("任务数组没变就返回同一个对象；没有自己状态时返回空", () => {
    const quests = [track("a")];
    let self: { readonly quests: readonly QuestTrack[] } | null = { quests };
    const read = questLiveReader(() => self);
    const first = read();
    expect(read()).toBe(first);
    self = { quests: [...quests] };
    expect(read()).not.toBe(first);
    self = null;
    expect(read().tracker.entries).toEqual([]);
    expect(read().log.entries).toEqual([]);
  });

  it("目标文案键表（地图任务标记用名字）：键为 任务:目标，只收进行中与可交付的任务", () => {
    const read = questLiveReader(() => ({ quests: [
      track("sq102", { kind: QuestKind.SIDE, objectives: [obj("obj_sq102_resin_1", 0, 1), obj("obj_sq102_resin_2", 0, 1)] }),
      track("done", { state: QuestState.COMPLETED }),
    ] }));
    expect([...read().objectiveKeys]).toEqual([
      ["sq102:obj_sq102_resin_1", "loc.quest.obj.obj_sq102_resin_1"],
      ["sq102:obj_sq102_resin_2", "loc.quest.obj.obj_sq102_resin_2"],
    ]);
  });
});

// P2-S07e：目标的系统提示或旁白（hint_key），进行中的目标在任务追踪和任务详情里显示，空串表示没有。
describe("目标提示 hint_key", () => {
  const hinted = (id: string, current: number, required: number, hintKey: string) => create(QuestObjectiveSchema, { objectiveId: id, descKey: `loc.quest.obj.${id}`, current: BigInt(current), required: BigInt(required), done: current >= required, hintKey });

  it("任务日志的目标带上提示键", () => {
    const log = questLogOf([track("a", { objectives: [hinted("a1", 0, 1, "loc.dialogue.mq102.m01"), obj("a2", 0, 1)] })]);
    expect(log.entries[0]!.objectives.map((o) => o.hintKey)).toEqual(["loc.dialogue.mq102.m01", ""]);
  });

  it("追踪取当前未完成目标的提示；任务可交付时不显示提示", () => {
    expect(hudTrackerOf([track("a", { objectives: [hinted("a1", 1, 1, "loc.x.done"), hinted("a2", 0, 1, "loc.x.now")] })]).entries[0]!.hintKey).toBe("loc.x.now");
    expect(hudTrackerOf([track("c", { state: QuestState.COMPLETABLE, objectives: [hinted("c1", 1, 1, "loc.x.done")] })]).entries[0]!.hintKey).toBe("");
  });
});

// P2-C22：手动置顶取服务端的 pinned；当前置顶顺序按 track_order（置顶的排在最前、按玩家顺序）。
describe("手动置顶", () => {
  it("任务日志条目带 pinned；置顶列表按 track_order 排", () => {
    const quests = [track("a", { pinned: true, trackOrder: 2 }), track("b", { trackOrder: 3 }), track("c", { pinned: true, trackOrder: 1 })];
    expect(questLogOf(quests).entries.map((e) => [e.questId, e.pinned])).toEqual([["a", true], ["b", false], ["c", true]]);
    expect(pinnedIds(quests)).toEqual(["c", "a"]);
  });
});

// P2-B21 目标前置：被锁的目标照常下发、locked=true，prerequisite_objective_ids 列出前置；客户端只显示锁与“先完成谁”。
describe("目标前置（P2-B21）", () => {
  const obj = (objectiveId: string, over: MessageInitShape<typeof QuestObjectiveSchema> = {}) => create(QuestObjectiveSchema, { objectiveId, descKey: `loc.quest.${objectiveId}`, required: 1n, ...over });
  const sq103 = track("SQ103", {
    tracked: true,
    objectives: [
      obj("letter1", { done: true, current: 1n }),
      obj("letter2"),
      obj("stele", { locked: true, prerequisiteObjectiveIds: ["letter1", "letter2"] }),
    ],
  });

  it("被锁的目标带上第一个未完成前置的文案键；没锁的没有", () => {
    const objectives = questLogOf([sq103]).entries[0]?.objectives ?? [];
    expect(objectives.map((o) => o.lockedByKey)).toEqual([undefined, undefined, "loc.quest.letter2"]);
  });

  it("前置都完成了但服务端仍标锁：取最后一个前置；没给前置 ID 时不显示名字（空串）", () => {
    const allDone = track("Q", { objectives: [obj("a", { done: true }), obj("b", { locked: true, prerequisiteObjectiveIds: ["a"] }), obj("c", { locked: true })] });
    expect(questLogOf([allDone]).entries[0]?.objectives.map((o) => o.lockedByKey)).toEqual([undefined, "loc.quest.a", ""]);
  });

  it("HUD 追踪显示第一个未完成且没锁的目标；全被锁时显示第一个未完成的并带锁", () => {
    expect(hudTrackerOf([sq103]).entries[0]).toMatchObject({ objectiveKey: "loc.quest.letter2" });
    expect(hudTrackerOf([sq103]).entries[0]?.lockedByKey).toBeUndefined();
    const reordered = track("Q", { tracked: true, objectives: [obj("stele", { locked: true, prerequisiteObjectiveIds: ["letter"] }), obj("letter")] });
    expect(hudTrackerOf([reordered]).entries[0]).toMatchObject({ objectiveKey: "loc.quest.letter" });
    const allLocked = track("Q", { tracked: true, objectives: [obj("x", { done: true }), obj("y", { locked: true, prerequisiteObjectiveIds: ["z"] })] });
    expect(hudTrackerOf([allLocked]).entries[0]).toMatchObject({ objectiveKey: "loc.quest.y", lockedByKey: "" });
  });
});
