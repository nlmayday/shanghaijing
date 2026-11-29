// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import type { AccountStore } from "../../state/account";
import { enterWorldFlow, type EnterSessionModule } from "./enter-world";

afterEach(() => {
  window.location.hash = "";
});

const base = {
  store: {} as AccountStore,
  characterId: "c-1",
  baseUrl: "",
  clientBuild: "b1",
  now: () => 5,
};

describe("点进入后的世界装配", () => {
  it("成功：把页面切到世界页，并带着选中的角色和接口配置调用装配", async () => {
    const enterFromRoster = vi.fn(() => Promise.resolve({ ok: true as const }));
    const load = (): Promise<EnterSessionModule> => Promise.resolve({ enterFromRoster });
    expect(await enterWorldFlow({ ...base, load })).toEqual({ ok: true });
    expect(window.location.hash).toBe("#/world");
    expect(enterFromRoster).toHaveBeenCalledWith(
      expect.objectContaining({ characterId: "c-1", clientBuild: "b1", origin: window.location.origin }),
    );
  });

  it("失败：不切页面，带回文案键", async () => {
    const load = (): Promise<EnterSessionModule> =>
      Promise.resolve({ enterFromRoster: () => Promise.resolve({ ok: false as const, copyKey: "loc.err.timeout" as const, code: 7 }) });
    expect(await enterWorldFlow({ ...base, load })).toEqual({ ok: false, copyKey: "loc.err.timeout" });
    expect(window.location.hash).toBe("");
  });

  it("世界分包加载失败：不切页面，提示服务暂不可用而不是抛出", async () => {
    const load = (): Promise<EnterSessionModule> => Promise.reject(new Error("chunk"));
    expect(await enterWorldFlow({ ...base, load })).toEqual({ ok: false, copyKey: "loc.err.unavailable" });
    expect(window.location.hash).toBe("");
  });

  it("装配本身抛错：同样回选角页提示", async () => {
    const load = (): Promise<EnterSessionModule> =>
      Promise.resolve({
        enterFromRoster: () => {
          throw new Error("boom");
        },
      });
    expect(await enterWorldFlow({ ...base, load })).toEqual({ ok: false, copyKey: "loc.err.unavailable" });
  });
});
