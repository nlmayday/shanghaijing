import { create } from "@bufbuild/protobuf";
import { describe, expect, it, vi } from "vitest";
import { QuestObjectiveSchema, QuestState, QuestTrackSchema, type QuestTrack } from "../gen/shj/v1/world_progress_pb";
import type { PositionMm } from "../state/world/types";
import { createQuestNav } from "./quest-nav";

// P2-C 任务追踪导航（C.md“点追踪条目后寻路到目标的合法交互距离；连续重算失败时停止并提示”）：
// 目标位置取服务端下发的 QuestObjective.target_position（P2-S07f），客户端不自己找目标。
const obj = (id: string, done: boolean, at: { x: number; y: number } | null, mapId = "w01") =>
  create(QuestObjectiveSchema, { objectiveId: id, done, current: done ? 1n : 0n, required: 1n, targetMapId: at === null ? "" : mapId, ...(at === null ? {} : { targetPosition: { xMm: at.x * 1000, yMm: at.y * 1000 } }) });
const quest = (questId: string, objectives: ReturnType<typeof obj>[]) => create(QuestTrackSchema, { questId, state: QuestState.ACTIVE, objectives });

function setup(quests: QuestTrack[], walkOk = true) {
  const walkTo = vi.fn<(p: PositionMm) => boolean>(() => walkOk);
  const nav = createQuestNav({ walkTo, quests: () => quests, mapId: () => "w01" });
  return { nav, walkTo };
}

describe("任务追踪导航", () => {
  it("点条目：走向第一个未完成、有目标位置的目标；寻路中；到达后结束", () => {
    const { nav, walkTo } = setup([quest("mq102", [obj("o1", true, { x: 57, y: 120 }), obj("o2", false, { x: 107, y: 168 })])]);
    nav.navigate("mq102");
    expect(walkTo).toHaveBeenCalledWith({ xMm: 107_000, yMm: 168_000 });
    expect(nav.get()).toEqual({ navigatingId: "mq102", failed: false });
    nav.walkEnded("arrived");
    expect(nav.get()).toEqual({ navigatingId: null, failed: false });
  });

  it("走不过去、路上停下：停止并提示", () => {
    const blocked = setup([quest("mq102", [obj("o1", false, { x: 57, y: 120 })])], false);
    blocked.nav.navigate("mq102");
    expect(blocked.nav.get()).toEqual({ navigatingId: "mq102", failed: true });
    const stopped = setup([quest("mq102", [obj("o1", false, { x: 57, y: 120 })])]);
    stopped.nav.navigate("mq102");
    stopped.nav.walkEnded("failed");
    expect(stopped.nav.get()).toEqual({ navigatingId: "mq102", failed: true });
  });

  it("没有目标位置、目标在别的地图、任务不在了：不走，停止并提示", () => {
    for (const quests of [[quest("q", [obj("o", false, null)])], [quest("q", [obj("o", false, { x: 1, y: 1 }, "w02")])], []]) {
      const { nav, walkTo } = setup(quests);
      nav.navigate("q");
      expect(walkTo).not.toHaveBeenCalled();
      expect(nav.get()).toEqual({ navigatingId: "q", failed: true });
    }
  });

  it("不在导航时别的走路结束不影响；状态变化通知订阅者", () => {
    const { nav } = setup([quest("mq102", [obj("o1", false, { x: 57, y: 120 })])]);
    const listener = vi.fn();
    nav.subscribe(listener);
    nav.walkEnded("failed");
    expect(nav.get()).toEqual({ navigatingId: null, failed: false });
    expect(listener).not.toHaveBeenCalled();
    nav.navigate("mq102");
    expect(listener).toHaveBeenCalledTimes(1);
  });
});

// 目标全部完成（可提交）时没有寻路目标：不报“找不到路线”，标为已完成，追踪栏提示回去找交付人（交付人位置等后端 S07f 补充字段）。
describe("可提交的任务", () => {
  it("没有未完成目标：不走路，标为已完成而不是寻路失败", () => {
    const q = create(QuestTrackSchema, { questId: "mq102", state: QuestState.COMPLETABLE, objectives: [obj("o1", true, { x: 57, y: 120 })] });
    const { nav, walkTo } = setup([q]);
    nav.navigate("mq102");
    expect(walkTo).not.toHaveBeenCalled();
    expect(nav.get()).toEqual({ navigatingId: "mq102", failed: true, completed: true });
  });

  it("进行中的任务走不过去：仍是寻路失败，不带已完成", () => {
    const { nav } = setup([quest("mq102", [obj("o1", false, { x: 57, y: 120 })])], false);
    nav.navigate("mq102");
    expect(nav.get().completed).toBeUndefined();
  });
});

// 交付人站位（后端 04f7fbfa，QuestTrack.submit_*）：可提交的任务点条目，走到交付人跟前（与点 NPC 同样停在 stopShortMm 外）。
describe("可提交：寻路到交付人", () => {
  const completable = (mapId: string, at: { x: number; y: number }) =>
    create(QuestTrackSchema, { questId: "mq102", state: QuestState.COMPLETABLE, objectives: [obj("o1", true, { x: 57, y: 120 })], submitNpcId: "npc_wl_02", submitMapId: mapId, submitPosition: { xMm: at.x * 1000, yMm: at.y * 1000 } });
  const withSelf = (quests: QuestTrack[], self: PositionMm) => {
    const walkTo = vi.fn<(p: PositionMm) => boolean>(() => true);
    const nav = createQuestNav({ walkTo, quests: () => quests, mapId: () => "w01", selfPosition: () => self, stopShortMm: 1500 });
    return { nav, walkTo };
  };

  it("交付人在本图：走到离他 1.5 米处，寻路中", () => {
    const { nav, walkTo } = withSelf([completable("w01", { x: 10, y: 0 })], { xMm: 0, yMm: 0 });
    nav.navigate("mq102");
    expect(walkTo).toHaveBeenCalledWith({ xMm: 8500, yMm: 0 });
    expect(nav.get()).toEqual({ navigatingId: "mq102", failed: false });
  });

  it("已经在交付人跟前：不走路，也不报错", () => {
    const { nav, walkTo } = withSelf([completable("w01", { x: 1, y: 0 })], { xMm: 0, yMm: 0 });
    nav.navigate("mq102");
    expect(walkTo).not.toHaveBeenCalled();
    expect(nav.get()).toEqual({ navigatingId: null, failed: false });
  });

  it("交付人在别的地图：仍提示回去找交付人", () => {
    const { nav, walkTo } = withSelf([completable("w02", { x: 10, y: 0 })], { xMm: 0, yMm: 0 });
    nav.navigate("mq102");
    expect(walkTo).not.toHaveBeenCalled();
    expect(nav.get()).toEqual({ navigatingId: "mq102", failed: true, completed: true });
  });
});
