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

// 埋点 navigation.route.result（06_data/03：target、result、recalc_count、deviation_s）。deviation_s 按总指挥 2026-12-26 临时口径：
// 导航中玩家手动打断、并走离路线的累计秒数——手动移动打断时暂停这次导航，再点同一条目接着走，中间的时间计入；
// 到达、失败时报；去导航别的任务或会话结束时，没走完的那次报 interrupted。重算次数取移动控制器每段走路报来的次数之和。
describe("任务导航埋点", () => {
  function tracked(quests: QuestTrack[], walkOk = true) {
    let nowMs = 1_000;
    const results: unknown[] = [];
    const walkTo = vi.fn<(p: PositionMm) => boolean>(() => walkOk);
    const nav = createQuestNav({ walkTo, quests: () => quests, mapId: () => "w01", now: () => nowMs, onResult: (r) => results.push(r) });
    return { nav, results, advance: (ms: number) => void (nowMs += ms) };
  }
  const q1 = () => quest("mq102", [obj("o1", false, { x: 57, y: 120 })]);
  const q2 = () => quest("sq104", [obj("o1", false, { x: 67, y: 116 })]);

  it("一路走到：result arrived，重算次数累加，没有偏离", () => {
    const { nav, results } = tracked([q1()]);
    nav.navigate("mq102");
    nav.walkEnded("arrived", 2);
    expect(results).toEqual([{ target: "mq102", result: "arrived", recalc_count: 2, deviation_s: 0 }]);
  });

  it("手动打断后再点同一条目接着走：中间的秒数计入偏离；打断时追踪栏不再显示寻路中", () => {
    const { nav, results, advance } = tracked([q1()]);
    nav.navigate("mq102");
    nav.walkEnded("interrupted", 1);
    expect(nav.get()).toEqual({ navigatingId: null, failed: false });
    advance(4_500);
    nav.navigate("mq102");
    nav.walkEnded("arrived", 0);
    expect(results).toEqual([{ target: "mq102", result: "arrived", recalc_count: 1, deviation_s: 4.5 }]);
  });

  it("走不过去：result failed；一开始就没有路：同样 failed", () => {
    const later = tracked([q1()]);
    later.nav.navigate("mq102");
    later.nav.walkEnded("failed", 3);
    expect(later.results).toEqual([{ target: "mq102", result: "failed", recalc_count: 3, deviation_s: 0 }]);
    const none = tracked([q1()], false);
    none.nav.navigate("mq102");
    expect(none.results).toEqual([{ target: "mq102", result: "failed", recalc_count: 0, deviation_s: 0 }]);
  });

  it("打断后去导航别的任务：没走完的那次报 interrupted（偏离算到换任务为止）；会话结束同样报", () => {
    const { nav, results, advance } = tracked([q1(), q2()]);
    nav.navigate("mq102");
    nav.walkEnded("interrupted", 0);
    advance(2_000);
    nav.navigate("sq104");
    expect(results).toEqual([{ target: "mq102", result: "interrupted", recalc_count: 0, deviation_s: 2 }]);
    nav.dispose();
    expect(results[1]).toEqual({ target: "sq104", result: "interrupted", recalc_count: 0, deviation_s: 0 });
  });
});
