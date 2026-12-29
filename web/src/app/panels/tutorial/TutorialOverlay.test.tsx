// @vitest-environment jsdom
import { cleanup, fireEvent, render, renderHook, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tt } from "../../../i18n/tutorial";
import { TutorialOverlay, type TutorialOverlayProps } from "./TutorialOverlay";
import { hudWhitelist, useHudWhitelist, type TutorialView } from "./tutorial-model";
import { OPTIONAL_FLOWS, optional, ready, step } from "./test-helpers";

afterEach(cleanup);

function show(view: TutorialView, over: Partial<TutorialOverlayProps> = {}) {
  const props: TutorialOverlayProps = {
    view,
    projectMarker: () => ({ x: 640, y: 300 }),
    onFlowProgressed: vi.fn(),
    onSkipForced: vi.fn(),
    onSkipOptional: vi.fn(),
    onRetry: vi.fn(),
    ...over,
  };
  const r = render(<TutorialOverlay {...props} />);
  return { ...r, props, again: (next: TutorialView) => r.rerender(<TutorialOverlay {...props} view={next} />) };
}

const targets = (): string[] => screen.queryAllByTestId("tutorial-highlight").map((el) => el.dataset["target"] ?? "");

describe("按服务端下发的步骤显示", () => {
  it("提示条显示这一步的提示与第几步；高亮框只框步骤里给的对象，并有箭头指向", () => {
    show(ready(step("s2", { index: 2, highlights: [{ kind: "hud", element: "target" }, { kind: "hud", element: "skill-basic" }] })));
    const hint = screen.getByTestId("tutorial-hint");
    expect(within(hint).getByText("test.tutorial.s2.hint")).toBeTruthy();
    expect(within(hint).getByText(tt("loc.ui.tutorial.progress", { index: 2, total: 5 }))).toBeTruthy();
    expect(targets()).toEqual(["hud:target", "hud:skill-basic"]);
    expect(screen.getAllByTestId("tutorial-arrow").length).toBe(2);
  });

  // 总指挥 2026-12-26：高亮框只框当前有可见内容的元素。目标框没选中目标、拾取列表还没掉落时不画空框，
  // 内容出现后再框上；没有框时指引靠世界标记和提示文字。
  it("当前空着的 HUD 元素不画高亮框，内容出现后再框上", () => {
    const view = ready(step("s2", { highlights: [{ kind: "hud", element: "target" }, { kind: "hud", element: "loot" }, { kind: "hud", element: "skill-basic" }] }));
    const { rerender, props } = show(view, { emptyHud: (el) => el === "target" || el === "loot" });
    expect(targets()).toEqual(["hud:skill-basic"]);
    rerender(<TutorialOverlay {...props} emptyHud={(el) => el === "loot"} />);
    expect(targets()).toEqual(["hud:target", "hud:skill-basic"]);
    rerender(<TutorialOverlay {...props} emptyHud={() => false} />);
    expect(targets()).toEqual(["hud:target", "hud:loot", "hud:skill-basic"]);
  });

  // 总指挥 2026-12-26：系统窗口盖住提示条时提示条让开（不半截露在窗口后面），窗口挪开或关掉再出现；只藏起来、位置不变，好再量。
  it("提示条让开：hintYielded 时提示条所在的格子标为让开，提示条仍在（可再量位置）；不让开时不标", () => {
    const { again, props } = show(ready(step("s1")), { hintYielded: true });
    const slot = () => screen.getByTestId("tutorial-hint").closest(".tutorial-slot");
    expect(slot()?.hasAttribute("data-yield")).toBe(true);
    cleanup();
    show(props.view);
    expect(slot()?.hasAttribute("data-yield")).toBe(false);
    void again;
  });

  it("第一步：PC 上的移动提示（W A S D、方向键、左键点地）代替手机摇杆，世界标记画出目标光圈", () => {
    show(ready(step("s1")));
    expect(targets()).toEqual(["move", "world:goal"]);
    const move = screen.getByTestId("tutorial-move");
    expect(within(move).getByText(tt("loc.ui.tutorial.move.keys"))).toBeTruthy();
    expect(within(move).getByText(tt("loc.ui.tutorial.move.mouse"))).toBeTruthy();
    expect(screen.getByTestId("tutorial-marker")).toBeTruthy();
  });

  it("世界标记给的是世界坐标（米），由客户端投影到屏幕，跟着镜头走", () => {
    const projectMarker = vi.fn(() => ({ x: 120, y: 40 }));
    show(ready(step("s1", { highlights: [{ kind: "world", markerId: "goal", pos: { x: 12.5, y: 30 } }] })), { projectMarker });
    expect(projectMarker).toHaveBeenCalledWith({ x: 12.5, y: 30 });
    expect(screen.getByTestId("tutorial-marker")).toBeTruthy();
  });

  it("世界标记投影不到屏幕（不在视野里）时不画光圈，提示照常", () => {
    show(ready(step("s1")), { projectMarker: () => null });
    expect(screen.queryByTestId("tutorial-marker")).toBeNull();
    expect(screen.getByTestId("tutorial-hint")).toBeTruthy();
  });

  // 实测 2026-12-25：目标在屏幕外时光圈看不到。世界层给出边缘位置与方向，这里在边缘画指向目标的箭头，不画光圈。
  it("世界标记在屏幕外：在边缘画指向它的箭头，不画光圈", () => {
    show(ready(step("s1", { highlights: [{ kind: "world", markerId: "goal", pos: { x: 90, y: 10 } }] })), { projectMarker: () => ({ x: 3000, y: 0, edge: { x: 900, y: 0, angleDeg: 0 } }) });
    expect(screen.queryByTestId("tutorial-marker")).toBeNull();
    const pointer = screen.getByTestId("tutorial-edge-pointer");
    expect(pointer.style.getPropertyValue("--ex")).toBe("900");
    expect(pointer.style.getPropertyValue("--ea")).toBe("0");
  });

  it("没有进行中的教学时什么都不显示", () => {
    show(ready(null));
    expect(screen.queryByTestId("tutorial-hint")).toBeNull();
    expect(screen.queryAllByTestId("tutorial-highlight")).toEqual([]);
  });
});

describe("强制教学的可见元素", () => {
  it("强制教学时 HUD 白名单取这一步的名单；第一步为空（只有移动提示与目标光圈）", () => {
    expect(hudWhitelist(ready(step("s1")))).toEqual([]);
    expect(hudWhitelist(ready(step("s2", { hudElements: ["self", "target", "skill-basic"] })))).toEqual(["self", "target", "skill-basic"]);
  });

  it("可跳过教学、没有教学、读取失败时不限制 HUD（读取失败另有错误提示，不把玩家卡住）", () => {
    const previous = ["self"] as const;
    expect(hudWhitelist(ready(optional("test.elite_warning")), previous)).toBeUndefined();
    expect(hudWhitelist(ready(null), previous)).toBeUndefined();
    expect(hudWhitelist({ phase: "error", errorText: "x" }, previous)).toBeUndefined();
  });

  it("加载中与重连中（禁用且没有步骤）保持上一步的名单，不闪出完整 HUD", () => {
    const previous = ["self", "target"] as const;
    expect(hudWhitelist({ phase: "loading" }, previous)).toEqual(previous);
    expect(hudWhitelist({ phase: "disabled", step: null, disabledReason: "x" }, previous)).toEqual(previous);
    expect(hudWhitelist({ phase: "loading" }, undefined)).toBeUndefined();
  });

  it("useHudWhitelist 记住上一步：强制教学第 2 步之后进入加载，名单仍是第 2 步的", () => {
    const s2 = ready(step("s2", { hudElements: ["self", "target", "skill-basic"] }));
    const { result, rerender } = renderHook(({ view }: { view: TutorialView }) => useHudWhitelist(view), { initialProps: { view: s2 } });
    expect(result.current).toEqual(["self", "target", "skill-basic"]);
    rerender({ view: { phase: "loading" } });
    expect(result.current).toEqual(["self", "target", "skill-basic"]);
    rerender({ view: { phase: "error", errorText: "x" } });
    expect(result.current).toBeUndefined();
  });
});

describe("断线重连", () => {
  it("组件不自己记步骤：重连后服务端给第 3 步就显示第 3 步", () => {
    const h = show(ready(step("s1")));
    h.again({ phase: "disabled", step: step("s1"), disabledReason: "reconnecting" });
    h.again({ phase: "loading" });
    expect(screen.queryByTestId("tutorial-hint")).toBeNull();
    h.again(ready(step("s3", { index: 3, highlights: [{ kind: "hud", element: "self" }] })));
    expect(screen.getByText("test.tutorial.s3.hint")).toBeTruthy();
    expect(targets()).toEqual(["hud:self"]);
  });

  it("重连中（禁用）：仍显示服务端给的步骤，并说明原因；跳过不可用", () => {
    show({ phase: "disabled", step: step("s1"), disabledReason: "reconnecting" });
    expect(screen.getByText("test.tutorial.s1.hint")).toBeTruthy();
    expect(screen.getByText("reconnecting")).toBeTruthy();
    expect(screen.queryByRole("button", { name: tt("loc.ui.tutorial.skip_forced") })).toBeNull();
  });

  it("读取失败：显示原因与重试，不挡移动与战斗（没有高亮与白名单）", () => {
    const h = show({ phase: "error", errorText: "load failed" });
    expect(screen.getByText("load failed")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: tt("loc.ui.tutorial.retry") }));
    expect(h.props.onRetry).toHaveBeenCalledTimes(1);
    expect(screen.queryAllByTestId("tutorial-highlight")).toEqual([]);
  });
});

describe("一键跳过强制教学", () => {
  it("服务端没给跳过资格时没有跳过入口", () => {
    show(ready(step("s1")));
    expect(screen.queryByRole("button", { name: tt("loc.ui.tutorial.skip_forced") })).toBeNull();
  });

  it("服务端允许时出现；点了先弹确认框，写明还剩几步、直接获得什么、不发其他资源；确认才发跳过", () => {
    const offer = { grants: [{ nameKey: "test.item.weapon", amount: 1, bound: true }] };
    const h = show(ready(step("s2", { index: 2 }), offer));
    fireEvent.click(screen.getByRole("button", { name: tt("loc.ui.tutorial.skip_forced") }));
    expect(h.props.onSkipForced).not.toHaveBeenCalled();
    const dialog = screen.getByRole("dialog", { name: tt("loc.ui.tutorial.skip_confirm.title") });
    expect(within(dialog).getByText(tt("loc.ui.tutorial.skip_confirm.object", { left: 4 }))).toBeTruthy();
    const grants = tt("loc.ui.tutorial.grant_bound", { name: "test.item.weapon", amount: 1 });
    expect(within(dialog).getByText(tt("loc.ui.tutorial.skip_confirm.result", { grants }))).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("button", { name: tt("loc.ui.tutorial.skip_confirm.ok") }));
    expect(h.props.onSkipForced).toHaveBeenCalledTimes(1);
    expect(typeof vi.mocked(h.props.onSkipForced).mock.calls[0]?.[0]).toBe("string");
  });

  it("确认框里取消：不发跳过，确认框关闭", () => {
    const h = show(ready(step("s2"), { grants: [] }));
    fireEvent.click(screen.getByRole("button", { name: tt("loc.ui.tutorial.skip_forced") }));
    expect(screen.getByText(tt("loc.ui.tutorial.skip_confirm.result_none"))).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /取消/u }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(h.props.onSkipForced).not.toHaveBeenCalled();
  });

  it("跳过请求成功（处理中结束且没有错误）：确认框关闭，等服务端推教学结束（C16 第 20 步，2026-12-30 实跑框一直不关）", () => {
    const h = show(ready(step("s2"), { grants: [] }));
    fireEvent.click(screen.getByRole("button", { name: tt("loc.ui.tutorial.skip_forced") }));
    h.rerender(<TutorialOverlay {...h.props} skipPending />);
    expect(screen.getByRole("dialog")).toBeTruthy();
    h.rerender(<TutorialOverlay {...h.props} skipPending={false} />);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("跳过请求失败：处理中结束后确认框留着显示原因", () => {
    const h = show(ready(step("s2"), { grants: [] }));
    fireEvent.click(screen.getByRole("button", { name: tt("loc.ui.tutorial.skip_forced") }));
    h.rerender(<TutorialOverlay {...h.props} skipPending />);
    h.rerender(<TutorialOverlay {...h.props} skipPending={false} skipError="skip failed" />);
    expect(within(screen.getByRole("dialog")).getByText("skip failed")).toBeTruthy();
  });

  it("跳过请求失败：确认框显示原因，可再试", () => {
    show(ready(step("s2"), { grants: [] }), { skipError: "skip failed" });
    fireEvent.click(screen.getByRole("button", { name: tt("loc.ui.tutorial.skip_forced") }));
    expect(within(screen.getByRole("dialog")).getByText("skip failed")).toBeTruthy();
  });
});

describe("可跳过教学（精英预警、属性比较、分解与锁定）", () => {
  it.each(OPTIONAL_FLOWS)("%s：有跳过入口，点了报告这条流程；写明可在帮助里重看", (flowId) => {
    const h = show(ready(optional(flowId)));
    expect(screen.getByText(`${flowId}.title`)).toBeTruthy();
    expect(screen.getByText(tt("loc.ui.tutorial.replay_where"))).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: tt("loc.ui.tutorial.skip_optional") }));
    expect(h.props.onSkipOptional).toHaveBeenCalledWith(flowId);
  });

  it("强制教学没有“跳过此教学”入口", () => {
    show(ready(step("s1")));
    expect(screen.queryByRole("button", { name: tt("loc.ui.tutorial.skip_optional") })).toBeNull();
  });
});

describe("关键操作提示不依赖对白", () => {
  it("提示条是覆盖层自己的元素，不在对话框里；没有对话框时照常显示", () => {
    show(ready(step("s5", { index: 5 })));
    const hint = screen.getByTestId("tutorial-hint");
    expect(hint.closest(".ui-dialogue")).toBeNull();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(hint.getAttribute("role")).toBe("status");
  });
});

describe("ui.flow.progressed", () => {
  it("进入一步报告 enter；换步先报上一步 exit 再报新一步 enter；同一步重渲染不重复；卸载报 exit", () => {
    const h = show(ready(step("s1")));
    const calls = vi.mocked(h.props.onFlowProgressed).mock.calls;
    expect(calls).toEqual([["s1", "enter"]]);
    h.again(ready(step("s1")));
    expect(calls).toEqual([["s1", "enter"]]);
    h.again(ready(step("s2")));
    expect(calls).toEqual([["s1", "enter"], ["s1", "exit"], ["s2", "enter"]]);
    h.unmount();
    expect(calls).toEqual([["s1", "enter"], ["s1", "exit"], ["s2", "enter"], ["s2", "exit"]]);
  });

  it("教学结束（服务端不再给步骤）时报最后一步 exit", () => {
    const h = show(ready(step("s5")));
    h.again(ready(null));
    expect(vi.mocked(h.props.onFlowProgressed).mock.calls).toEqual([["s5", "enter"], ["s5", "exit"]]);
  });
});
