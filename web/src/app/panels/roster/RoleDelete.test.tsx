// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { trd } from "../../../i18n/role-delete";
import { t } from "../../../i18n";
import { RoleDeleteDialog, type RoleDeleteDialogProps } from "./RoleDeleteDialog";
import { RoleRecycle, type RoleRecycleProps } from "./RoleRecycle";
import { remainingParts, type RoleDeleteView } from "./role-delete-model";
import { RosterScreen } from "./RosterScreen";
import { character } from "./test-helpers";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const NOW = Date.UTC(2026, 11, 2, 4, 0);
const MIN = 60_000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

const VIEW: RoleDeleteView = {
  characterId: "c1",
  name: "青衫客",
  recycleDays: 7,
  blocks: [],
  quota: { used: 1, limit: 3, windowDays: 30, nextAvailableAtMs: null },
  notes: [],
};

const dialogProps = (over: Partial<RoleDeleteDialogProps> = {}): RoleDeleteDialogProps => ({
  view: VIEW,
  command: { state: "idle" },
  inline: true,
  onConfirm: vi.fn(),
  onCancel: vi.fn(),
  ...over,
});

const typePassword = (v = "pw-secret"): void => {
  fireEvent.change(screen.getByLabelText(trd("loc.ui.role_del.password_label")), { target: { value: v } });
};

const confirmBtn = (): HTMLElement => screen.getByRole("button", { name: trd("loc.ui.role_del.ok") });

describe("删除角色确认（UI-ROLE-003）", () => {
  it("必须输入完整角色名才能确认；确认带角色 ID 与请求 ID", () => {
    const p = dialogProps();
    render(<RoleDeleteDialog {...p} />);
    expect(screen.getByRole("dialog").closest("[data-screen='UI-ROLE-003']")).not.toBeNull();
    fireEvent.click(confirmBtn());
    expect(p.onConfirm).not.toHaveBeenCalled();
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "青衫" } });
    fireEvent.click(confirmBtn());
    expect(p.onConfirm).not.toHaveBeenCalled();
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "青衫客" } });
    typePassword();
    fireEvent.click(confirmBtn());
    expect(p.onConfirm).toHaveBeenCalledWith("c1", expect.any(String), "pw-secret");
  });

  it("名字对了但没输密码：不提交，提示先输入账号密码；密码框是密码类型", () => {
    const p = dialogProps();
    render(<RoleDeleteDialog {...p} />);
    expect(screen.getByLabelText(trd("loc.ui.role_del.password_label")).getAttribute("type")).toBe("password");
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "青衫客" } });
    fireEvent.click(confirmBtn());
    expect(p.onConfirm).not.toHaveBeenCalled();
    expect(screen.getByRole("alert").textContent).toContain(trd("loc.ui.role_del.need_password"));
    typePassword();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("提交失败（密码错、令牌过期等）：显示原因并清空密码框，要求重新输入密码；角色名保留", () => {
    const p = dialogProps();
    const { rerender } = render(<RoleDeleteDialog {...p} />);
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "青衫客" } });
    typePassword();
    rerender(<RoleDeleteDialog {...p} command={{ state: "pending" }} />);
    rerender(<RoleDeleteDialog {...p} command={{ state: "error", errorText: "需要再次验证身份" }} />);
    expect(screen.getByRole("alert").textContent).toContain("需要再次验证身份");
    expect((screen.getByLabelText(trd("loc.ui.role_del.password_label")) as HTMLInputElement).value).toBe("");
    expect((screen.getByRole("textbox") as HTMLInputElement).value).toBe("青衫客");
    fireEvent.click(confirmBtn());
    expect(p.onConfirm).not.toHaveBeenCalled();
  });

  it("写明回收期天数（服务端给）与删除次数（服务端给），以及期间不能登录、资产保持原状", () => {
    render(<RoleDeleteDialog {...dialogProps()} />);
    const d = screen.getByRole("dialog");
    expect(d.textContent).toContain(trd("loc.ui.role_del.result", { days: 7 }));
    expect(d.textContent).toContain(trd("loc.ui.role_del.quota", { days: 30, used: 1, limit: 3 }));
  });

  it("达到删除次数上限：服务端给出阻止原因时显示说明并禁用确认；客户端不按次数自行判定", () => {
    const at = NOW + 5 * DAY;
    const p = dialogProps({ view: { ...VIEW, blocks: ["quota"], quota: { used: 3, limit: 3, windowDays: 30, nextAvailableAtMs: at } } });
    render(<RoleDeleteDialog {...p} />);
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "青衫客" } });
    fireEvent.click(confirmBtn());
    expect(p.onConfirm).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog").textContent).toContain(trd("loc.ui.role_del.block.quota"));
    cleanup();
    // 次数看似用满但服务端没给阻止：照常可删（结果以服务端为准）。
    const q = dialogProps({ view: { ...VIEW, quota: { used: 3, limit: 3, windowDays: 30, nextAvailableAtMs: null } } });
    render(<RoleDeleteDialog {...q} />);
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "青衫客" } });
    typePassword();
    fireEvent.click(confirmBtn());
    expect(q.onConfirm).toHaveBeenCalled();
  });

  it("宗主、个人悬赏、灵脉战名单等阻止原因全部列出；市场托管与分红照常结算的提示列出", () => {
    render(<RoleDeleteDialog {...dialogProps({ view: { ...VIEW, blocks: ["sect_leader", "bounty"], notes: ["market_escrow"] } })} />);
    const d = screen.getByRole("dialog");
    expect(d.textContent).toContain(trd("loc.ui.role_del.block.sect_leader"));
    expect(d.textContent).toContain(trd("loc.ui.role_del.block.bounty"));
    expect(d.textContent).toContain(trd("loc.ui.role_del.note.market_escrow"));
  });

  it("失败与结果未知：显示原因或查询态", () => {
    const { rerender } = render(<RoleDeleteDialog {...dialogProps({ command: { state: "error", errorText: "服务繁忙" } })} />);
    expect(screen.getByRole("alert").textContent).toContain("服务繁忙");
    rerender(<RoleDeleteDialog {...dialogProps({ command: { state: "querying" } })} />);
    expect(screen.getByRole("dialog").getAttribute("data-state")).toBe("querying");
  });
});

const recycleProps = (over: Partial<RoleRecycleProps> = {}): RoleRecycleProps => ({
  characterId: "c1",
  purgeAtMs: NOW + 6 * DAY + 3 * HOUR + 5 * MIN + 30_000,
  restoreBlock: null,
  command: { state: "idle" },
  now: () => NOW,
  onRestore: vi.fn(),
  ...over,
});

describe("回收期（UI-ROLE-003）", () => {
  it("剩余时间按服务端给的绝对到期时间与当前时刻算，向下取整到分", () => {
    expect(remainingParts(NOW + 6 * DAY + 3 * HOUR + 5 * MIN + 59_000, NOW)).toEqual({ days: 6, hours: 3, minutes: 5 });
    expect(remainingParts(NOW - 1, NOW)).toEqual({ days: 0, hours: 0, minutes: 0 });
    render(<RoleRecycle {...recycleProps()} />);
    expect(screen.getByTestId("role-recycle-c1").textContent).toContain(trd("loc.ui.role_del.left", { days: 6, hours: 3, minutes: 5 }));
  });

  it("倒计时随时间走：过一分钟少一分钟，不保存剩余秒数", () => {
    vi.useFakeTimers();
    let now = NOW;
    render(<RoleRecycle {...recycleProps({ now: () => now })} />);
    now += 2 * MIN;
    act(() => {
      vi.advanceTimersByTime(2 * MIN);
    });
    expect(screen.getByTestId("role-recycle-c1").textContent).toContain(trd("loc.ui.role_del.left", { days: 6, hours: 3, minutes: 3 }));
  });

  it("恢复按钮报告意图；服务端说没有空槽时禁用并说明", () => {
    const p = recycleProps();
    const { rerender } = render(<RoleRecycle {...p} />);
    fireEvent.click(screen.getByRole("button", { name: trd("loc.ui.role_del.restore") }));
    expect(p.onRestore).toHaveBeenCalledWith("c1", expect.any(String));
    const q = recycleProps({ restoreBlock: "no_slot" });
    rerender(<RoleRecycle {...q} />);
    fireEvent.click(screen.getByRole("button", { name: trd("loc.ui.role_del.restore") }));
    expect(q.onRestore).not.toHaveBeenCalled();
    expect(screen.getByTestId("role-recycle-c1").textContent).toContain(trd("loc.ui.role_del.restore_block.no_slot"));
  });
});

describe("选角屏上的删除与恢复入口", () => {
  const roster = { status: "ready", slotCount: 4, openClassIds: ["qmj"], characters: [character({ id: "c1" }), character({ id: "c2", name: "b" })] } as const;
  const base = { roster, selectingId: null, enterFailure: null, onEnter: vi.fn(), onCreate: vi.fn(), onRetry: vi.fn(), onLogout: vi.fn() };

  it("没有给生命周期视图（合同未接）时删除入口置灰，点击不触发删除", () => {
    render(<RosterScreen {...base} />);
    expect(screen.getByRole("button", { name: trd("loc.ui.role_del.open") }).getAttribute("aria-disabled")).toBe("true");
  });

  it("正常角色卡有删除入口；回收期中的角色卡不能进入，显示倒计时与恢复", () => {
    const onDelete = vi.fn();
    render(
      <RosterScreen
        {...base}
        lifecycle={{ roles: { c2: { state: "pending_delete", purgeAtMs: NOW + DAY, restoreBlock: null } }, restoring: {}, now: () => NOW, onDelete, onRestore: vi.fn() }}
      />,
    );
    fireEvent.click(screen.getByTestId("role-card-c1"));
    fireEvent.click(screen.getByRole("button", { name: trd("loc.ui.role_del.open") }));
    expect(onDelete).toHaveBeenCalledWith("c1");
    const c2 = screen.getByTestId("role-card-c2");
    fireEvent.click(c2);
    expect(screen.getByRole("button", { name: t("loc.ui.role.enter") }).getAttribute("aria-disabled")).toBe("true");
    // 回收期角色不能进入是真正不可用：参考单禁用样式，不是待填写态。
    expect(screen.getByRole("button", { name: t("loc.ui.role.enter") }).dataset["awaiting"]).toBeUndefined();
    expect(screen.getByText(trd("loc.ui.role_del.enter_blocked"))).toBeTruthy();
    expect(screen.queryByRole("button", { name: trd("loc.ui.role_del.open") })).toBeNull();
    expect(within(c2).getByTestId("role-recycle-c2")).toBeTruthy();
  });
});
