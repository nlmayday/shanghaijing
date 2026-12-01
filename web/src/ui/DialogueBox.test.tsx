// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { t } from "../i18n";
import { DialogueBox, type DialogueBoxProps, type DialogueLine } from "./DialogueBox";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const LINES: readonly DialogueLine[] = [
  { lineKey: "test.dlg.l1", speakerKey: "test.npc.a" },
  { lineKey: "test.dlg.l2", speakerKey: "test.npc.a" },
];

const show = (over: Partial<DialogueBoxProps> = {}): DialogueBoxProps => {
  const p = {
    view: "ready",
    lines: LINES,
    options: [],
    skippable: true,
    inline: true,
    onLinePresented: vi.fn(),
    onSkip: vi.fn(),
    onChoose: vi.fn(),
    onFinish: vi.fn(),
    ...over,
  } as DialogueBoxProps;
  render(<DialogueBox {...p} />);
  return p;
};

const box = (): HTMLElement => screen.getByRole("dialog", { name: t("loc.ui.dialogue.label") });
const next = (): void => {
  fireEvent.click(screen.getByRole("button", { name: t("loc.ui.dialogue.next") }));
};

describe("对话框控件", () => {
  it("逐屏显示说话人与台词；每屏出现时报告 onLinePresented 一次（调用方据此发 dialogue.line.presented）", () => {
    const p = show();
    expect(box().textContent).toContain("test.npc.a");
    expect(box().textContent).toContain("test.dlg.l1");
    expect(p.onLinePresented).toHaveBeenCalledTimes(1);
    expect(p.onLinePresented).toHaveBeenLastCalledWith("test.dlg.l1");
    next();
    expect(box().textContent).toContain("test.dlg.l2");
    expect(p.onLinePresented).toHaveBeenCalledTimes(2);
    expect(p.onLinePresented).toHaveBeenLastCalledWith("test.dlg.l2");
  });

  it("最后一屏没有选项时“结束”报告 onFinish", () => {
    const p = show();
    next();
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.dialogue.finish") }));
    expect(p.onFinish).toHaveBeenCalledTimes(1);
  });

  it("可跳过：报告 onSkip；不可跳过时没有跳过按钮", () => {
    const p = show();
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.dialogue.skip") }));
    expect(p.onSkip).toHaveBeenCalledTimes(1);
    cleanup();
    show({ skippable: false });
    expect(screen.queryByRole("button", { name: t("loc.ui.dialogue.skip") })).toBeNull();
  });

  it("最后一屏显示选项，并标明是否影响任务结果", () => {
    const p = show({
      lines: [LINES[0] as DialogueLine],
      options: [
        { optionId: "o1", textKey: "test.opt.1", affectsResult: true },
        { optionId: "o2", textKey: "test.opt.2", affectsResult: false },
      ],
    });
    const o1 = screen.getByRole("button", { name: /test\.opt\.1/u });
    const o2 = screen.getByRole("button", { name: /test\.opt\.2/u });
    expect(o1.textContent).toContain(t("loc.ui.dialogue.affects_result"));
    expect(o2.textContent).toContain(t("loc.ui.dialogue.flavor_only"));
    fireEvent.click(o1);
    expect(p.onChoose).toHaveBeenCalledWith("o1");
  });

  it("超过内容上限时不截断，开发构建里警告", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    const long = "山".repeat(80);
    show({ lines: [{ lineKey: "x", speakerKey: "s" }], resolve: (k) => (k === "x" ? long : k) });
    expect(box().textContent).toContain(long);
    expect(warn).toHaveBeenCalled();
  });

  it("缺键显示键名，不显示空白；有解析函数时用它", () => {
    show({ resolve: (k) => (k === "test.dlg.l1" ? "台词一" : k) });
    expect(box().textContent).toContain("台词一");
    expect(box().textContent).toContain("test.npc.a");
  });

  it("加载、空、错误、禁用", () => {
    show({ view: "loading" } as Partial<DialogueBoxProps>);
    expect(box().getAttribute("data-state")).toBe("loading");
    cleanup();
    show({ view: "empty", emptyText: "nothing" } as Partial<DialogueBoxProps>);
    expect(box().textContent).toContain("nothing");
    cleanup();
    show({ view: "error", errorText: "err" } as Partial<DialogueBoxProps>);
    expect(screen.getByRole("alert").textContent).toContain("err");
    cleanup();
    const p = show({ view: "disabled", disabledReason: "combat" } as Partial<DialogueBoxProps>);
    expect(box().textContent).toContain("combat");
    expect(p.onLinePresented).not.toHaveBeenCalled();
  });
});
