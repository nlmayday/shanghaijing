import { describe, expect, it } from "vitest";
import { prefetchRosterBackdrop } from "./KeyArtBackdrop";

// 总指挥 2026-12-02：登录提交后预取选角背景（选角与建角用美术出的选角背景图），进选角页时已在加载器缓存里。
describe("预取选角背景", () => {
  it("向图片加载器请求选角页用的背景", () => {
    const asked: string[] = [];
    prefetchRosterBackdrop({ get: (id) => (asked.push(id), Promise.resolve({ status: "missing" })) });
    expect(asked).toEqual(["UI_ROLESELECT_BG_ILLUST_V001"]);
  });
});
