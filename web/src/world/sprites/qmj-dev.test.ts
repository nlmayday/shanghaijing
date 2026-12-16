// 开发预览：青冥男弟子八方向序列帧（DEC-173 试点，?sprite=qmj）。不进素材包，只在开发构建里由 URL 打开。
import { describe, expect, it, vi } from "vitest";
import type { AssetLoader } from "../../assets/loader";
import { rid } from "../../assets/manifest";
import { directionRow, frameIndex } from "./flare-sprite";
import { QMJ_DEV_ID, qmjCycleMs, qmjRequested, qmjSheet, qmjSheetUrl, qmjSpriteFile, qmjStrideM, withDevSprite } from "./qmj-dev";
import type { LoadedSprite } from "./sprite-loader";

describe("图集帧表", () => {
  const file = qmjSpriteFile(640);

  it("站立 4 帧（列 0–3）、跑动 8 帧（列 4–11）；格 224×192，脚底锚点 (112,164)", () => {
    expect(file.actions["stance"]?.frames).toHaveLength(4);
    expect(file.actions["run"]?.frames).toHaveLength(8);
    expect(file.actions["run"]?.durationMs).toBe(640);
    expect(file.actions["run"]?.frames[0]?.[0]).toEqual([4 * 224, 2 * 192, 224, 192, 112, 164]);
  });

  it.each([
    [{ x: 1, y: 0 }, 6, "东"],
    [{ x: -1, y: 0 }, 2, "西"],
    [{ x: 0, y: 1 }, 0, "南（朝镜头）"],
    [{ x: 0, y: -1 }, 4, "北"],
    [{ x: 1, y: 1 }, 7, "东南"],
    [{ x: -1, y: 1 }, 1, "西南"],
    [{ x: 1, y: -1 }, 5, "东北"],
    [{ x: -1, y: -1 }, 3, "西北"],
  ])("屏幕方向 %o 取图集第 %i 行（%s）", (dir, sheetRow) => {
    const rect = file.actions["run"]?.frames[3]?.[directionRow(dir)];
    expect(rect?.[1]).toBe(sheetRow * 192);
    expect(rect?.[0]).toBe(7 * 224);
  });

  it("跑动按周期循环", () => {
    const run = file.actions["run"];
    if (run === undefined) throw new Error("no run");
    expect(frameIndex(run, 0)).toBe(0);
    expect(frameIndex(run, 640 + 80)).toBe(1);
  });
});

describe("步频：一个行走周期走完两步的距离，不滑步", () => {
  it("周期 = 两步步长 ÷ 移动速度", () => {
    expect(qmjCycleMs(5000, 1.6)).toBe(320);
    expect(qmjCycleMs(2500, 1.6)).toBe(640);
  });
});

describe("开关", () => {
  it("只认 sprite=qmj", () => {
    expect(qmjRequested("#/world?sprite=qmj")).toBe(true);
    expect(qmjRequested("#/world?sprite=other")).toBe(false);
    expect(qmjRequested("#/world")).toBe(false);
  });
});

describe("图集选择 &sheet=", () => {
  it("默认 Codex 图集；sheet=3d 选 3D 渲染图集；其他值回默认", () => {
    expect(qmjSheet("#/world?sprite=qmj")).toBe("codex");
    expect(qmjSheet("#/world?sprite=qmj&sheet=3d")).toBe("3d");
    expect(qmjSheet("#/world?sprite=qmj&sheet=xx")).toBe("codex");
  });

  it("两张图集各自的本机路径", () => {
    expect(qmjSheetUrl("codex")).toBe("packs/_wip/qmj/CHR_QMJ_LOCOMOTION_SPRITE_V001.png");
    expect(qmjSheetUrl("3d")).toBe("packs/_wip/qmj/CHR_QMJ_3D_LOCOMOTION_SPRITE_V001.png");
  });

  it("默认步距：Codex 行走 1.3 米，3D 跑步 3.0 米；&stride= 两张都能覆盖", () => {
    expect(qmjStrideM("#/world?sprite=qmj")).toBe(1.3);
    expect(qmjStrideM("#/world?sprite=qmj&sheet=3d")).toBe(3);
    expect(qmjStrideM("#/world?sprite=qmj&sheet=3d&stride=2.5")).toBe(2.5);
    expect(qmjStrideM("#/world?sprite=qmj&stride=-1")).toBe(1.3);
  });

  it("3D 跑步按 5 米/秒约 600 毫秒一轮", () => {
    expect(qmjCycleMs(5000, qmjStrideM("#/world?sprite=qmj&sheet=3d"))).toBe(600);
  });
});

describe("参数也可放在页面地址的 ? 后（测试机登录、选角后 #/world 不带参数）", () => {
  it("search 里的 sprite、sheet、stride 同样生效；hash 里的优先", () => {
    expect(qmjRequested("#/world", "?sprite=qmj")).toBe(true);
    expect(qmjSheet("#/world", "?sprite=qmj&sheet=3d")).toBe("3d");
    expect(qmjStrideM("#/world", "?sprite=qmj&sheet=3d")).toBe(3);
    expect(qmjStrideM("#/world?stride=2", "?sprite=qmj&sheet=3d&stride=2.6")).toBe(2);
    expect(qmjRequested("#/world", "")).toBe(false);
  });
});

describe("加载器包装", () => {
  const loaded = { file: qmjSpriteFile(640), sheets: [], frameTexture: () => null, scale: 0.5 } as LoadedSprite;

  it("预览 ID 返回就绪的图集；其他 ID 交给原加载器", async () => {
    const base: AssetLoader<LoadedSprite> = { get: vi.fn(async () => ({ status: "missing" }) as const), peek: vi.fn(() => ({ status: "loading" }) as const), subscribe: vi.fn(() => () => undefined) };
    const load = vi.fn(async () => loaded);
    const wrapped = withDevSprite(base, load);
    expect(wrapped.peek(QMJ_DEV_ID).status).toBe("loading");
    await expect(wrapped.get(QMJ_DEV_ID)).resolves.toMatchObject({ status: "ready", value: loaded });
    expect(wrapped.peek(QMJ_DEV_ID)).toMatchObject({ status: "ready", value: loaded });
    expect(load).toHaveBeenCalledTimes(1);
    wrapped.peek(rid("CHR_FLAREMALE_HEADSHORT_SPRITE_V001"));
    expect(base.peek).toHaveBeenCalled();
  });
});
