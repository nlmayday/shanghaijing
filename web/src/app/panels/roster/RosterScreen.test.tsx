// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { t } from "../../../i18n";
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
  it("显示门派、境界节点、最后所在地图与最近登录", () => {
    show({ roster: ready([character({ login: Date.UTC(2026, 10, 29, 12, 0) })]) });
    const card = screen.getByTestId("role-card-c1");
    expect(within(card).getByText("青锋")).toBeTruthy();
    expect(within(card).getByText("青冥剑宗")).toBeTruthy();
    expect(within(card).getByText("炼气初期")).toBeTruthy();
    expect(within(card).getByText("青丘外围")).toBeTruthy();
    expect(within(card).getByText(/2026-11-\d\d \d\d:\d\d/u)).toBeTruthy();
  });

  it("从未进入过显示“尚未进入”；未知地图不显示键名", () => {
    show({ roster: ready([character({ login: 0, map: "zz9" })]) });
    const card = screen.getByTestId("role-card-c1");
    expect(within(card).getByText(t("loc.ui.role.never_entered"))).toBeTruthy();
    expect(card.textContent).not.toContain("loc.");
  });

  it("空槽显示“创建”，点击进入创建页；已有角色的槽不显示", () => {
    const p = show({ roster: ready([character()], 4) });
    const creates = screen.getAllByRole("button", { name: t("loc.ui.role.create_slot") });
    expect(creates).toHaveLength(3);
    fireEvent.click(creates[0] as HTMLElement);
    expect(p.onCreate).toHaveBeenCalledTimes(1);
  });

  it("没有角色时全部是空槽", () => {
    show({ roster: ready([], 4) });
    expect(screen.getAllByRole("button", { name: t("loc.ui.role.create_slot") })).toHaveLength(4);
  });

  it("点“进入世界”带角色 ID；在线中的角色有标记", () => {
    const p = show({ roster: ready([character({ online: true })]) });
    expect(screen.getByText(t("loc.ui.role.online"))).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.role.enter") }));
    expect(p.onEnter).toHaveBeenCalledWith("c1");
  });

  it("本阶段不显示删除与恢复入口", () => {
    show();
    expect(screen.queryByText(/删除/u)).toBeNull();
    expect(screen.queryByText(/恢复/u)).toBeNull();
  });
});

describe("UI-ROLE-001 门派立绘与徽记（P1 界面打磨）", () => {
  it("角色卡用门派建角展示图作头像、门派徽记作标记，按资源 ID 取图；卡带门派色调", () => {
    show();
    const card = screen.getByTestId("role-card-c1");
    const ids = [...card.querySelectorAll("[data-asset-id]")].map((e) => e.getAttribute("data-asset-id"));
    expect(ids).toEqual(["CHR_QMJ_DEFAULT_PORTRAIT_V001", "UI_QMJ_DEFAULT_EMBLEM_V001"]);
    expect(card.dataset["sect"]).toBe("qingming");
  });

  it("不认识的门派：没有头像图，卡照常显示", () => {
    show({ roster: ready([character({ classId: "xyz" })]) });
    const card = screen.getByTestId("role-card-c1");
    expect(card.querySelector("[data-asset-id]")).toBeNull();
    expect(within(card).getByText("青锋")).toBeTruthy();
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

  it("进入中：该卡的按钮进行中，其他卡的进入与创建都禁用并说明原因", () => {
    show({ roster: ready([character({ id: "c1" }), character({ id: "c2", name: "寒露" })], 4), selectingId: "c1" });
    const first = within(screen.getByTestId("role-card-c1")).getByRole("button", { name: t("loc.ui.role.enter") });
    const second = within(screen.getByTestId("role-card-c2")).getByRole("button", { name: t("loc.ui.role.enter") });
    expect(first.getAttribute("aria-busy")).toBe("true");
    expect(second.getAttribute("aria-disabled")).toBe("true");
    for (const b of screen.getAllByRole("button", { name: t("loc.ui.role.create_slot") })) {
      expect(b.getAttribute("aria-disabled")).toBe("true");
    }
  });
});

describe("进入失败的恢复入口", () => {
  it("显示错误文案与“重试进入”，点击再次进入同一角色，不出现创建动作", () => {
    const p = show({ enterFailure: { characterId: "c1", error: makeAccountError(ErrorCode.WORLD_MAP_UNAVAILABLE, [], false) } });
    const card = screen.getByTestId("role-card-c1");
    expect(within(card).getByRole("alert").textContent).toContain(t("loc.err.world_map_unavailable"));
    fireEvent.click(within(card).getByRole("button", { name: t("loc.ui.role.recover") }));
    expect(p.onEnter).toHaveBeenCalledWith("c1");
    expect(p.onCreate).not.toHaveBeenCalled();
  });
});
