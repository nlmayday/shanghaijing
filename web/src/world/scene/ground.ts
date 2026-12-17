// 地面（P1 v0.1）：按 chunkM 分块，块在第一次进入镜头附近时才向“地面来源”要显示对象（之后静态复用），
// 离开镜头附近的块隐藏，不每帧重画。渲染层只依赖 GroundSource 接口：现在是程序化地面
// （procedural-ground.ts），地表图集到位后（P1-C20）换成图集实现，场景其他代码不用改。
import type { Container } from "pixi.js";
import { Container as PixiContainer } from "pixi.js";
import type { WhiteboxMap } from "../map";
import { activeFrame, type CameraFrame } from "../camera-frame";
import { worldToScreen } from "../projection";
import config from "../render-config.json";

const CHUNK_M = config.ground.chunkM;
/** 地表向地图外延伸的宽度（米）：地图边外也铺地，外沿暗化带盖在上面（map-edge.ts）。 */
const EDGE_M = config.ground.edgeMarginM;
const HALF = 0.5;

/** 一个地面块覆盖的世界范围（米，夹在地图外沿 edgeMarginM 以内），cx、cy 是块序号（地图外的块为负）。 */
export interface GroundChunkRect {
  readonly cx: number;
  readonly cy: number;
  readonly x0: number;
  readonly y0: number;
  readonly x1: number;
  readonly y1: number;
}

/** 地面来源：给一个块画出它的地面（贴地、静态）。程序化与图集各是一种实现。 */
export interface GroundSource {
  drawChunk(rect: GroundChunkRect): Container;
}

interface Chunk {
  readonly rect: GroundChunkRect;
  readonly sx: number;
  readonly sy: number;
  node: Container | null;
}

export interface Ground {
  readonly node: Container;
  /** 镜头中心（米）与场景镜头系数 → 只显示镜头附近的块，第一次显示时才画。 */
  /** shown：窗口里实际显示的逻辑画面范围（不给时按当前档位画框）。 */
  cull(center: { x: number; y: number }, zoom: number, shown?: CameraFrame): void;
  /** 已画好的块数（测试与调试用）。 */
  builtCount(): number;
  /** 换地面来源（图集加载完成后替换程序化地面）：已画过的块用新来源重画。 */
  replaceSource(next: GroundSource): void;
}

function chunksOf(map: WhiteboxMap): Chunk[] {
  const { width, height } = map.bounds;
  const out: Chunk[] = [];
  const first = -Math.ceil(EDGE_M / CHUNK_M);
  const clamp = (v: number, size: number): number => Math.max(-EDGE_M, Math.min(size + EDGE_M, v));
  for (let cx = first; cx < Math.ceil((width + EDGE_M) / CHUNK_M); cx += 1) {
    for (let cy = first; cy < Math.ceil((height + EDGE_M) / CHUNK_M); cy += 1) {
      const rect = { cx, cy, x0: clamp(cx * CHUNK_M, width), y0: clamp(cy * CHUNK_M, height), x1: clamp((cx + 1) * CHUNK_M, width), y1: clamp((cy + 1) * CHUNK_M, height) };
      const c = worldToScreen({ x: (cx + HALF) * CHUNK_M, y: (cy + HALF) * CHUNK_M });
      out.push({ rect, sx: c.sx, sy: c.sy, node: null });
    }
  }
  return out;
}

export function createGround(map: WhiteboxMap, initial: GroundSource): Ground {
  let source = initial;
  const node = new PixiContainer({ label: "ground-chunks" });
  const chunks = chunksOf(map);
  // 一块正方形投影成菱形：半宽 chunkM×半格宽，半高 chunkM×半格高。
  const chunkHalfW = worldToScreen({ x: CHUNK_M, y: 0 }).sx;
  const chunkHalfH = -worldToScreen({ x: CHUNK_M, y: 0 }).sy;
  let built = 0;

  return {
    node,
    cull(center, zoom, shown = activeFrame()) {
      const cam = worldToScreen(center);
      const frame = shown;
      const halfW = frame.width / 2 / zoom + chunkHalfW;
      const halfH = frame.height / 2 / zoom + chunkHalfH;
      for (const c of chunks) {
        const near = Math.abs(c.sx - cam.sx) <= halfW && Math.abs(c.sy - cam.sy) <= halfH;
        if (near && c.node === null) {
          c.node = source.drawChunk(c.rect);
          node.addChild(c.node);
          built += 1;
        }
        if (c.node) c.node.visible = near;
      }
    },
    builtCount: () => built,
    replaceSource(next) {
      source = next;
      for (const c of chunks) {
        if (c.node === null) continue;
        const visible = c.node.visible;
        node.removeChild(c.node);
        c.node.destroy({ children: true });
        c.node = source.drawChunk(c.rect);
        c.node.visible = visible;
        node.addChild(c.node);
        built += 1;
      }
    },
  };
}
