import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { TutorialMode, TutorialStepUpdateSchema } from "../gen/shj/v1/world_progress_pb";
import { tutorialViewOf, withPersonalDrop } from "./tutorial-view";

// 教学接线（P2-B15）：服务端下发的当前一步换成引导面板的展示数据；客户端不自己记步骤、不判定完成。
const update = (over: Record<string, unknown> = {}) =>
  create(TutorialStepUpdateSchema, {
    flowId: "tut_forced",
    step: {
      flowId: "tut_forced",
      stepId: "tut_forced_2",
      mode: TutorialMode.FORCED,
      index: 2,
      total: 5,
      titleKey: "loc.tutorial.forced.title",
      hintKey: "loc.tutorial.forced.step2",
      hudElements: ["self", "skills", "loot", "bogus"],
      highlights: [
        { target: { case: "hud", value: { element: "skills" } } },
        { target: { case: "move", value: {} } },
        { target: { case: "world", value: { markerId: "m1", position: { xMm: 12500, yMm: -3000 } } } },
        { target: { case: "hud", value: { element: "bogus" } } },
      ],
    },
    ...over,
  });

describe("教学的一步 → 引导面板展示数据", () => {
  it("没有教学为就绪、无步骤（面板不显示，HUD 不限制）", () => {
    expect(tutorialViewOf(null)).toEqual({ phase: "ready", step: null, skipOffer: null });
  });

  it("步骤字段原样带上；强制教学的可见元素只留客户端认识的 HUD 元素", () => {
    const v = tutorialViewOf(update());
    expect(v.phase).toBe("ready");
    if (v.phase !== "ready" || v.step === null) throw new Error("step");
    expect(v.step).toMatchObject({ flowId: "tut_forced", stepId: "tut_forced_2", mode: "forced", index: 2, total: 5, titleKey: "loc.tutorial.forced.title", hintKey: "loc.tutorial.forced.step2" });
    expect(v.step.hudElements).toEqual(["self", "skills", "loot"]);
  });

  it("高亮：HUD 元素、移动提示、世界标记（毫米换成米）；不认识的 HUD 元素丢掉", () => {
    const v = tutorialViewOf(update());
    if (v.phase !== "ready" || v.step === null) throw new Error("step");
    expect(v.step.highlights).toEqual([
      { kind: "hud", element: "skills" },
      { kind: "move" },
      { kind: "world", markerId: "m1", pos: { x: 12.5, y: -3 } },
    ]);
  });

  it("可跳过教学为 optional；有跳过资格时带上跳过后得到的东西（服务端给，客户端不自拟）", () => {
    const v = tutorialViewOf(
      update({
        step: { flowId: "tut_elite", stepId: "e1", mode: TutorialMode.OPTIONAL, index: 1, total: 2, titleKey: "t", hintKey: "h" },
        skipOffer: { grants: [{ nameKey: "loc.item.qmj_w0.name", amount: 1n, bound: true }] },
      }),
    );
    if (v.phase !== "ready" || v.step === null) throw new Error("step");
    expect(v.step.mode).toBe("optional");
    expect(v.skipOffer).toEqual({ grants: [{ nameKey: "loc.item.qmj_w0.name", amount: 1, bound: true }] });
  });
});

// ISS-331（总指挥 2026-12-26）：教学武器掉在脚边。地上有自己的专属掉落时，当前一步的高亮改为指向它；捡起后恢复服务端的高亮（背包）。
describe("教学高亮指向脚边的专属掉落", () => {
  const drop = { dropId: "d9", templateId: "w", x: 30, y: 41 };

  it("有专属掉落：高亮只指向它（世界标记）", () => {
    const v = withPersonalDrop(tutorialViewOf(update()), drop);
    expect(v.phase === "ready" ? v.step?.highlights : null).toEqual([{ kind: "world", markerId: "drop:d9", pos: { x: 30, y: 41 } }]);
  });

  it("没有专属掉落：服务端的高亮原样", () => {
    const base = tutorialViewOf(update());
    expect(withPersonalDrop(base, null)).toBe(base);
  });

  it("没有教学：不加高亮", () => {
    const none = tutorialViewOf(null);
    expect(withPersonalDrop(none, drop)).toBe(none);
  });
});

// 总指挥 2026-12-26：武器已拾取（地上没有专属掉落）时，提示换成文案表里的“_picked”变体；没有变体的步骤不变。
describe("已拾取时的提示变体", () => {
  const has = (k: string) => k === "loc.tutorial.forced.step2_picked";
  const hintOf = (v: ReturnType<typeof tutorialViewOf>) => (v.phase === "ready" ? v.step?.hintKey : null);

  it("已拾取且有变体：换成 _picked", () => {
    expect(hintOf(withPersonalDrop(tutorialViewOf(update()), null, has, true))).toBe("loc.tutorial.forced.step2_picked");
  });

  it("地上没有但还不能确认已拾取（掉落消息未到）：用原提示", () => {
    expect(hintOf(withPersonalDrop(tutorialViewOf(update()), null, has, false))).toBe("loc.tutorial.forced.step2");
  });

  it("地上还有：用原提示", () => {
    expect(hintOf(withPersonalDrop(tutorialViewOf(update()), { dropId: "d9", x: 1, y: 2 }, has, false))).toBe("loc.tutorial.forced.step2");
  });

  it("没有变体：原样", () => {
    const base = tutorialViewOf(update());
    expect(withPersonalDrop(base, null, () => false, true)).toBe(base);
  });
});
