// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import Gallery, { GALLERY_CONTROLS, GalleryShell } from "./Gallery";

afterEach(cleanup);

// 测试环境里没有资源包：图片加载器桩成“清单里没有”，免得去取相对地址的清单、打印 manifest-failed。
vi.mock("../../assets/runtime", async (importOriginal) => {
  const actual = await importOriginal<Record<string, unknown>>();
  const missing = { status: "missing" } as const;
  const loader = { get: () => Promise.resolve(missing), peek: () => missing, subscribe: () => () => undefined };
  return { ...actual, getImageLoader: () => loader };
});

/** 整页样张渲染 20 个控件 × 5 种状态，负载高时（与 Go 测试并行）会超过默认 5 秒；完整检查里 20 秒也超过过（后端 2026-12-29），放宽到 40 秒。 */
const FULL_RENDER_MS = 40_000;

describe("样张页", () => {
  it("五十四个控件与界面各列出五种状态（P1-C19 加提示框与窗口式面板，P2 骨架加背包、角色总览、角色仓库与账号仓库、境界与功法、商店购买出售回购，P2-C02 加物品提示、对比、数量、虚拟列表，P2-C08 加任务日志、任务追踪、对话框，P2-C09 加新手引导覆盖层与帮助重看列表，P2-C10 加世界地图、区域地图、传送确认、回城读条，P2-C11 加设置、删除角色确认、回收期与恢复，P2-C13 加拾取列表，登录重做加勾选框、区服选择、公告栏，DEC-2026-167 PC 布局加月弧资源槽、聊天框、经验条、小地图框、系统按钮）", () => {
    const { container } = render(<Gallery />);
    expect(GALLERY_CONTROLS.map((c) => c.id).sort()).toEqual(
      ["announcement", "arts", "bag", "button", "character", "checkbox", "combat-fx", "compare", "confirm", "context-menu", "create-character", "danger", "death", "dialogue", "hud", "hud-arc", "hud-chat", "hud-exp", "hud-map", "hud-system", "item-slot", "item-tooltip", "login", "loot", "map", "map-region", "net-status", "npc-menu", "panel", "progress", "quantity", "quest", "quest-tracker", "realm", "recall", "role-delete", "role-recycle", "roster", "server-picker", "settings", "shop", "shop-buyback", "shop-sell", "skill-bar", "skill-tip", "stack-tooltip", "startup-check", "tabs", "takeover", "teleport", "teleport-list", "text-field", "toast", "tooltip", "tutorial", "tutorial-help", "unopened", "virtual-list", "warehouse", "warehouse-account", "window"].sort(),
    );
    for (const control of GALLERY_CONTROLS) {
      const cells = container.querySelectorAll(`[data-control="${control.id}"] [data-sample-state]`);
      const states = [...cells].map((c) => (c as HTMLElement).dataset["sampleState"]);
      expect(states, control.id).toEqual([...control.states]);
      expect(new Set(states).size, control.id).toBe(5);
    }
  }, FULL_RENDER_MS);

  it("显示状态覆盖加载、空、正常、错误、禁用；按钮按服务器按钮五态", () => {
    // 按钮和死亡复活界面（核心是复活按钮）用服务器按钮五态。
    for (const id of ["button", "death"]) {
      expect(GALLERY_CONTROLS.find((c) => c.id === id)?.states, id).toEqual(["idle", "pending", "success", "error", "disabled"]);
    }
    for (const c of GALLERY_CONTROLS.filter((x) => x.id !== "button" && x.id !== "death")) {
      expect(c.states, c.id).toEqual(["loading", "empty", "ready", "error", "disabled"]);
    }
  });

  // 只测视口切换本身：用外壳加一个占位子元素，不渲染整页样张（整页在高负载下会超时，总指挥 2026-12-02）。
  // PC 优先：1920×1080 与 1280×720 两种视口，默认 1280×720；844×390 留到 P9 手机适配。
  it("可切换 1920×1080 与 1280×720 两种视口，默认 1280×720，没有手机视口", () => {
    const { container } = render(
      <GalleryShell>
        <span data-testid="sample" />
      </GalleryShell>,
    );
    const frame = container.querySelector("[data-viewport]") as HTMLElement;
    expect(frame.dataset["viewport"]).toBe("pc");
    expect(screen.queryByRole("button", { name: /844/u })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /1920/u }));
    expect(frame.dataset["viewport"]).toBe("pc-1080");
    fireEvent.click(screen.getByRole("button", { name: /1280/u }));
    expect(frame.dataset["viewport"]).toBe("pc");
    expect(screen.getByTestId("sample")).toBeTruthy();
  });
});
