// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { t } from "../../../i18n";
import { trd } from "../../../i18n/role-delete";
import { makeAccountError, type RosterState } from "../../../state/account";
import { RosterScreen, type RosterScreenProps } from "./RosterScreen";
import { character } from "./test-helpers";

afterEach(cleanup);

const ready = (characters = [character()], slotCount = 4): RosterState => ({ status: "ready", characters, slotCount, openClassIds: ["qmj"] });

function show(over: Partial<RosterScreenProps> = {}) {
  const props: RosterScreenProps = {
    roster: ready(),
    selectingId: null,
    enterFailure: null,
    onEnter: vi.fn(),
    onCreate: vi.fn(),
    onRetry: vi.fn(),
    onLogout: vi.fn(),
    ...over,
  };
  render(<RosterScreen {...props} />);
  return props;
}

describe("UI-ROLE-001 角色卡", () => {
  it("列表行显示名字与境界节点", () => {
    show();
    const card = screen.getByTestId("role-card-c1");
    expect(within(card).getByText("青锋")).toBeTruthy();
    expect(within(card).getByText("炼气初期")).toBeTruthy();
  });

  it("从未进入过显示“尚未进入”；没有名字的地图整行不显示，不写键名也不写“未知地图”", () => {
    show({ roster: ready([character({ login: 0, map: "zz9" })]) });
    const card = screen.getByTestId("role-info");
    expect(within(card).getByText(t("loc.ui.role.never_entered"))).toBeTruthy();
    expect(card.textContent).not.toContain("loc.");
    expect(within(card).queryByText(t("loc.ui.role.last_map"))).toBeNull();
  });

  it("服务端没给地图（空串）时同样不显示“所在地图”一行", () => {
    show({ roster: ready([character({ login: 0, map: "" })]) });
    expect(within(screen.getByTestId("role-info")).queryByText(t("loc.ui.role.last_map"))).toBeNull();
  });

  it("有名字的地图照常显示", () => {
    show({ roster: ready([character({ map: "w01" })]) });
    const card = screen.getByTestId("role-info");
    expect(within(card).getByText(t("loc.ui.role.last_map"))).toBeTruthy();
    expect(within(card).getByText("青丘外围")).toBeTruthy();
  });

  it("右下“创建角色”进入创建页；有空槽时可点，空槽在列表里标序号", () => {
    const p = show({ roster: ready([character()], 4) });
    expect(screen.getAllByText(/^空槽 \d$/u)).toHaveLength(3);
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.role.create_slot") }));
    expect(p.onCreate).toHaveBeenCalledTimes(1);
  });

  it("点空槽行同样进入创建页", () => {
    const p = show({ roster: ready([character()], 2) });
    fireEvent.click(screen.getByText(t("loc.ui.role.slot_empty", { n: 2 })));
    expect(p.onCreate).toHaveBeenCalledTimes(1);
  });

  it("没有角色时全部是空槽", () => {
    show({ roster: ready([], 4) });
    expect(screen.getAllByText(/^空槽 \d$/u)).toHaveLength(4);
  });

  it("槽已满：创建角色禁用并说明原因", () => {
    const p = show({ roster: ready([character()], 1) });
    const b = screen.getByRole("button", { name: t("loc.ui.role.create_slot") });
    expect(b.getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText(t("loc.ui.role.slots_full"))).toBeTruthy();
    fireEvent.click(b);
    expect(p.onCreate).not.toHaveBeenCalled();
  });

  it("点“进入世界”带角色 ID；在线中的角色有标记", () => {
    const p = show({ roster: ready([character({ online: true })]) });
    expect(screen.getByText(t("loc.ui.role.online"))).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.role.enter") }));
    expect(p.onEnter).toHaveBeenCalledWith("c1");
  });

  it("没有角色生命周期数据：右下“删除角色”置灰，悬停提示“即将开放”，点击无动作；不显示恢复入口", () => {
    show();
    const del = screen.getByRole("button", { name: trd("loc.ui.role_del.open") });
    expect(del.getAttribute("aria-disabled")).toBe("true");
    expect(del.closest("[title]")?.getAttribute("title")).toBe(t("loc.ui.role.delete_soon"));
    fireEvent.click(del);
    expect(screen.queryByText(/恢复/u)).toBeNull();
  });
});

describe("UI-ROLE-001 门派立绘与徽记（P1 界面打磨）", () => {
  it("列表行带角色头像（立绘取头部）与门派色调；中间大幅展示用门派立绘；信息卡带门派徽记，按资源 ID 取图", () => {
    show();
    const row = screen.getByTestId("role-card-c1");
    const ids = [...row.querySelectorAll("[data-asset-id]")].map((e) => e.getAttribute("data-asset-id"));
    // UI 逐屏第 9 条（总指挥 2026-12-30）：头像角上加小门派徽记（上线标准选角“门派徽记”），用现有徽记图。
    expect(ids).toEqual(["CHR_QMJ_DEFAULT_PORTRAIT_V001", "UI_QMJ_DEFAULT_EMBLEM_V001"]);
    expect(row.querySelector(".role-row__avatar .role-row__emblem [data-asset-id]")?.getAttribute("data-asset-id")).toBe("UI_QMJ_DEFAULT_EMBLEM_V001");
    expect(screen.getByTestId("role-info").querySelector("[data-asset-id]")?.getAttribute("data-asset-id")).toBe("UI_QMJ_DEFAULT_EMBLEM_V001");
    expect(row.dataset["sect"]).toBe("qingming");
    const stage = screen.getByTestId("role-showcase");
    expect(stage.querySelector("[data-asset-id]")?.getAttribute("data-asset-id")).toBe("CHR_QMJ_DEFAULT_PORTRAIT_V001");
    expect(stage.dataset["sect"]).toBe("qingming");
  });

  it("不认识的门派：行里没有图，展示区没有立绘，界面照常", () => {
    show({ roster: ready([character({ classId: "xyz" })]) });
    expect(screen.getByTestId("role-card-c1").querySelector("[data-asset-id]")).toBeNull();
    expect(screen.getByTestId("role-showcase").querySelector("[data-asset-id]")).toBeNull();
    expect(within(screen.getByTestId("role-card-c1")).getByText("青锋")).toBeTruthy();
  });
});

describe("UI-ROLE-001 信息卡与底部操作（概念图结构）", () => {
  it("列表下方的信息卡写所选角色的名字、门派、境界、所在地图、最近登录", () => {
    show({ roster: ready([character({ login: Date.UTC(2026, 10, 29, 12, 0) })]) });
    const info = screen.getByTestId("role-info");
    for (const text of ["青锋", "青冥剑宗", "炼气初期", "青丘外围"]) expect(within(info).getByText(text), text).toBeTruthy();
    expect(within(info).getByText(/2026-11-\d\d \d\d:\d\d/u)).toBeTruthy();
  });

  it("底部：左“返回登录”、中“进入游戏”、右“创建角色”“删除角色”", () => {
    show();
    const bar = screen.getByTestId("role-actions");
    const names = [...bar.querySelectorAll("button")].map((b) => b.getAttribute("aria-label") ?? b.textContent ?? "");
    expect(names[0]).toContain(t("loc.ui.role.logout"));
    expect(names[1]).toContain(t("loc.ui.role.enter"));
    expect(names[names.length - 2]).toContain(t("loc.ui.role.create_slot"));
    expect(names[names.length - 1]).toContain(trd("loc.ui.role_del.open"));
  });
});

describe("UI-ROLE-001 选择与展示（上线标准：中间大幅展示、右侧列表、底部居中进入游戏）", () => {
  const two = ready([character({ id: "c1", name: "青锋", login: 1000 }), character({ id: "c2", name: "寒露", classId: "bcd", login: 5000 })], 4);

  it("默认选中最近登录的角色，展示区显示它的名字、门派、境界、地图", () => {
    show({ roster: two });
    const stage = screen.getByTestId("role-showcase");
    expect(within(screen.getByTestId("role-info")).getByText("寒露")).toBeTruthy();
    expect(stage.querySelector("[data-asset-id]")?.getAttribute("data-asset-id")).toBe("CHR_BCD_DEFAULT_PORTRAIT_V001");
    expect(screen.getByTestId("role-card-c2").dataset["selected"]).toBe("true");
    expect(screen.getByTestId("role-card-c1").dataset["selected"]).toBe("false");
  });

  it("点另一行：展示区跟着换，进入游戏带该角色的 ID", () => {
    const p = show({ roster: two });
    fireEvent.click(screen.getByTestId("role-card-c1"));
    expect(within(screen.getByTestId("role-info")).getByText("青锋")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.role.enter") }));
    expect(p.onEnter).toHaveBeenCalledWith("c1");
  });

  it("进入游戏按钮标出 Enter 快捷键；键盘：上下键换角色，Enter 进入，Esc 返回登录", () => {
    const p = show({ roster: two });
    const enter = screen.getByRole("button", { name: t("loc.ui.role.enter") });
    expect(enter.querySelector(".ui-button__key")?.textContent).toBe("Enter");
    fireEvent.keyDown(window, { key: "ArrowUp" });
    expect(screen.getByTestId("role-card-c1").dataset["selected"]).toBe("true");
    fireEvent.keyDown(window, { key: "Enter" });
    expect(p.onEnter).toHaveBeenCalledWith("c1");
    fireEvent.keyDown(window, { key: "Escape" });
    expect(p.onLogout).toHaveBeenCalledTimes(1);
  });

  it("没有角色：展示区给出引导，进入游戏禁用并说明", () => {
    show({ roster: ready([], 4) });
    expect(screen.getByText(t("loc.ui.role.no_role"))).toBeTruthy();
    const enter = screen.getByRole("button", { name: t("loc.ui.role.enter") });
    expect(enter.getAttribute("aria-disabled")).toBe("true");
    // 还没选角色是可预期的未就绪：待填写态（保持外形只降亮度）。
    expect(enter.dataset["awaiting"]).toBe("true");
    expect(screen.getByText(t("loc.ui.role.pick_hint"))).toBeTruthy();
  });

  it("返回登录用通用次按钮（方案 C 样式），不是自定义的深色方块", () => {
    show({ roster: ready([character()], 3) });
    const back = screen.getByRole("button", { name: t("loc.ui.role.logout") });
    expect(back.classList.contains("ui-button--secondary")).toBe(true);
  });

  it("空槽标出序号", () => {
    show({ roster: ready([character()], 3) });
    expect(screen.getByText(t("loc.ui.role.slot_empty", { n: 2 }))).toBeTruthy();
    expect(screen.getByText(t("loc.ui.role.slot_empty", { n: 3 }))).toBeTruthy();
  });

  it("返回登录按钮可用", () => {
    const p = show();
    fireEvent.click(screen.getByRole("button", { name: new RegExp(t("loc.ui.role.logout"), "u") }));
    expect(p.onLogout).toHaveBeenCalledTimes(1);
  });
});

describe("UI-ROLE-001 五种状态", () => {
  it("加载中", () => {
    show({ roster: { status: "loading" } });
    expect(screen.getByRole("status").textContent).toContain(t("loc.ui.common.loading"));
  });

  it("尚未拉取（idle）按加载中显示", () => {
    show({ roster: { status: "idle" } });
    expect(screen.getByRole("status")).toBeTruthy();
  });

  it("错误：显示对应文案并可重试", () => {
    const p = show({ roster: { status: "error", error: makeAccountError(ErrorCode.UNAVAILABLE, [], true) } });
    expect(screen.getByRole("alert").textContent).toContain(t("loc.err.unavailable"));
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.common.retry") }));
    expect(p.onRetry).toHaveBeenCalledTimes(1);
  });

  it("进入中：进入游戏进行中，列表行与创建都禁用并说明原因", () => {
    show({ roster: ready([character({ id: "c1", login: 9 }), character({ id: "c2", name: "寒露" })], 4), selectingId: "c1" });
    expect(screen.getByRole("button", { name: t("loc.ui.role.enter") }).getAttribute("aria-busy")).toBe("true");
    expect(screen.getByTestId("role-card-c2").dataset["disabled"]).toBe("true");
    expect(screen.getByRole("button", { name: t("loc.ui.role.create_slot") }).getAttribute("aria-disabled")).toBe("true");
  });
});

describe("进入失败的恢复入口", () => {
  it("显示错误文案与“重试进入”，点击再次进入同一角色，不出现创建动作", () => {
    const p = show({ enterFailure: { characterId: "c1", error: makeAccountError(ErrorCode.WORLD_MAP_UNAVAILABLE, [], false) } });
    expect(screen.getByRole("alert").textContent).toContain(t("loc.err.world_map_unavailable"));
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.role.recover") }));
    expect(p.onEnter).toHaveBeenCalledWith("c1");
    expect(p.onCreate).not.toHaveBeenCalled();
  });
});

describe("UI-ROLE-001 版式（总指挥验收意见）", () => {
  it("头像用立绘取脸（资源 ID 取图，加脸部裁切类）；列表面板不再拉伸占满，信息卡紧跟其后", () => {
    show();
    const avatar = screen.getByTestId("role-card-c1").querySelector(".role-row__avatar-img");
    expect(avatar?.getAttribute("data-asset-id")).toBe("CHR_QMJ_DEFAULT_PORTRAIT_V001");
    const side = document.querySelector(".role-side");
    const kids = [...(side?.children ?? [])].map((e) => e.className);
    expect(kids).toHaveLength(2);
    expect(kids[0]).toContain("role-list-panel");
    expect(kids[1]).toContain("role-info");
  });

  it("展示区脚下有一圈地面光晕", () => {
    show();
    expect(screen.getByTestId("role-showcase").querySelector(".role-showcase__ground")).not.toBeNull();
  });
});

describe("世界页刷新后回选角：选中刚才那个角色（2026-12-15）", () => {
  const two = (): RosterState => ready([character({ id: "c1", login: 9000 }), character({ id: "c2", login: 1000 })]);

  it("给了刚才进入世界的角色：默认选中它（不是最近登录的那个），按回车进入它", () => {
    const p = show({ roster: two(), preferredId: "c2" });
    fireEvent.keyDown(window, { key: "Enter" });
    expect(p.onEnter).toHaveBeenCalledWith("c2");
  });

  it("刚才的角色不在列表里（被删了）：照旧选最近登录的", () => {
    const p = show({ roster: two(), preferredId: "gone" });
    fireEvent.keyDown(window, { key: "Enter" });
    expect(p.onEnter).toHaveBeenCalledWith("c1");
  });
});
