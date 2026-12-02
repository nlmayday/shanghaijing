import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { afterEach, describe, expect, it, vi } from "vitest";
import { activePreset, CAMERA_PRESETS, cornerDistanceM, limitBoxPx, pickPreset, setCameraPreset, subscribeFrame, veilActive, visibleFrame, worldScale } from "./camera-frame";
import config from "./render-config.json";

// 画面比例基准（docs/architecture/world-projection.md“画面比例基准（mir3 对照）”）：固定像素模型。
// 世界缩放固定，让 1.75 米的角色在屏幕上约 66 像素（mir3 实测），任何窗口都不放大；比 1920×1080 小的窗口看得少，
// 比它大的窗口以 1920×1080 的视野为上限框（横向约 44 米），框外画遮罩、不画实体（用户 2026-12-02 定）。投影常量 30/15/36.75 不变。
const ACROSS_PX_PER_M = config.tileHalfWidthPx * Math.SQRT2;
const DOWN_PX_PER_M = config.tileHalfHeightPx * Math.SQRT2;
const CHARACTER_LOGICAL_PX = 1.75 * config.metreHeightPx;
const CAP_M = config.camera.aoiEnterRadiusM - config.camera.aoiMarginM;

const acrossM = (w: number, h: number): number => w / worldScale(w, h) / ACROSS_PX_PER_M;
const downM = (w: number, h: number): number => h / worldScale(w, h) / DOWN_PX_PER_M;
const characterPx = (w: number, h: number): number => CHARACTER_LOGICAL_PX * worldScale(w, h);

describe("固定像素镜头（标准档 = mir3 比例）", () => {
  afterEach(() => setCameraPreset(config.cameraPreset));

  it("1920×1080：角色约 66 像素，视野横向约 44 米、纵向约 49 米，没有遮罩", () => {
    expect(characterPx(1920, 1080)).toBeCloseTo(66, 0);
    expect(acrossM(1920, 1080)).toBeCloseTo(44, 0);
    expect(downM(1920, 1080)).toBeCloseTo(49, 0);
    expect(veilActive(1920, 1080)).toBe(false);
    expect(limitBoxPx(1920, 1080)).toEqual({ width: 1920, height: 1080 });
  });

  it("1920×1080 的上限框四角离镜头中心不超过可见范围进入半径减余量（36 米）", () => {
    expect(cornerDistanceM(1920, 1080)).toBeLessThanOrEqual(CAP_M);
    expect(cornerDistanceM(3440, 1440)).toBeCloseTo(cornerDistanceM(1920, 1080), 9);
  });

  it("1280×720：没有遮罩，视野比 1920 小（约 29 米），角色仍约 66 像素", () => {
    expect(characterPx(1280, 720)).toBeCloseTo(66, 0);
    expect(worldScale(1280, 720)).toBeCloseTo(worldScale(1920, 1080), 9);
    expect(acrossM(1280, 720)).toBeCloseTo(29, 0);
    expect(veilActive(1280, 720)).toBe(false);
  });

  it("比 1920×1080 大的窗口：人物与场景不放大，上限框是 1920×1080 那么大，框外有遮罩", () => {
    for (const [w, h] of [[2560, 1440], [3440, 1440], [5120, 1440]] as const) {
      expect(characterPx(w, h), `${w}×${h}`).toBeCloseTo(66, 0);
      expect(limitBoxPx(w, h), `${w}×${h}`).toEqual({ width: 1920, height: 1080 });
      expect(veilActive(w, h), `${w}×${h}`).toBe(true);
    }
  });

  it("上限取服务端可见范围的进入半径（WORLD-RUNTIME-V1）减余量", () => {
    const yaml = readFileSync(fileURLToPath(new URL("../../../data/config/world/params/WORLD-RUNTIME-V1.yaml", import.meta.url)), "utf8");
    const m = /world_runtime\.aoi_enter_radius_m:\s*\{[^}]*value:\s*(\d+)/u.exec(yaml);
    expect(Number(m?.[1])).toBe(config.camera.aoiEnterRadiusM);
    expect(CAP_M).toBe(36);
  });

  it("21:9 宽高比上限照旧：上限框宽不超过高的 21/9（窗口又宽又矮时框左右收窄，外面是遮罩）", () => {
    expect(limitBoxPx(3000, 800)).toEqual({ width: (800 * 21) / 9, height: 800 });
    expect(veilActive(3000, 800)).toBe(true);
    expect(limitBoxPx(2520, 1080)).toEqual({ width: 1920, height: 1080 });
  });

  it("可见画面（逻辑像素）= 窗口像素 ÷ 缩放", () => {
    const f = visibleFrame(1920, 1080);
    expect(f.width).toBeCloseTo(1920 / worldScale(1920, 1080), 6);
    expect(f.height).toBeCloseTo(1080 / worldScale(1920, 1080), 6);
  });
});

describe("镜头档位（固定像素基准下的系数）", () => {
  afterEach(() => setCameraPreset(config.cameraPreset));

  it("默认档是标准（mir3 比例，系数 1）；四档都有", () => {
    expect(config.cameraPreset).toBe("standard");
    expect(Object.keys(CAMERA_PRESETS)).toEqual(["standard", "near", "mid", "far"]);
    expect(CAMERA_PRESETS.standard.zoom).toBe(1);
  });

  it("近档更近、中档与远档更远（任何窗口都是固定系数）；上限框的米数不随档位变，任何档位框四角都不超过 36 米", () => {
    const at = (p: keyof typeof CAMERA_PRESETS, w: number, h: number): number => worldScale(w, h, p);
    for (const [w, h] of [[1280, 720], [1920, 1080], [2560, 1440]] as const) {
      expect(at("near", w, h)).toBeGreaterThan(at("standard", w, h));
      expect(at("mid", w, h)).toBeLessThan(at("standard", w, h));
      expect(at("far", w, h)).toBeLessThan(at("mid", w, h));
    }
    for (const p of Object.keys(CAMERA_PRESETS) as (keyof typeof CAMERA_PRESETS)[]) {
      for (const [w, h] of [[1280, 720], [1920, 1080], [2560, 1440], [3440, 1440]] as const) {
        expect(cornerDistanceM(w, h, p), `${p} ${w}×${h}`).toBeLessThanOrEqual(CAP_M + 1e-9);
      }
    }
    // 远档在 1920×1080 上能看到更远的地面，但上限框外照样是遮罩（不给信息优势）。
    expect(veilActive(1920, 1080, "far")).toBe(true);
    expect(veilActive(1920, 1080, "near")).toBe(false);
  });

  it("默认档取渲染配置；开发构建可用 ?cam= 覆盖，写错或正式构建时用默认", () => {
    expect(pickPreset("", true)).toBe(config.cameraPreset);
    expect(pickPreset("#/world?cam=far", true)).toBe("far");
    expect(pickPreset("#/world?units=3&cam=near", true)).toBe("near");
    expect(pickPreset("#/world?cam=zzz", true)).toBe(config.cameraPreset);
    expect(pickPreset("#/world?cam=far", false)).toBe(config.cameraPreset);
  });
});

// P2-C11 世界接线：设置里的“镜头远近”运行中换档，不用重进游戏。
describe("运行中换档", () => {
  afterEach(() => setCameraPreset(config.cameraPreset));

  it("换档后当前缩放按该档算", () => {
    setCameraPreset("far");
    expect(activePreset()).toBe("far");
    expect(worldScale(1280, 720)).toBeCloseTo(worldScale(1280, 720, "far"), 9);
  });

  it("不认识的档位不改", () => {
    setCameraPreset("mid");
    setCameraPreset("zzz");
    expect(activePreset()).toBe("mid");
  });

  it("换档通知订阅者；同一档重复设置不通知；退订后不再通知", () => {
    const listener = vi.fn();
    const off = subscribeFrame(listener);
    setCameraPreset("far");
    setCameraPreset("far");
    expect(listener).toHaveBeenCalledTimes(1);
    off();
    setCameraPreset("mid");
    expect(listener).toHaveBeenCalledTimes(1);
  });
});
