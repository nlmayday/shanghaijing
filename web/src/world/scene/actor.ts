// 场景里的一个单位：按资源 ID 叠几层 Flare 精灵（角色是脚、腿、身、手、头、武器分层）。
// 精灵没到或缺失时显示占位立柱，不留空白。另带一个“轮廓”副本，被地物挡住时画在最上层。
import { Container, Sprite } from "pixi.js";
import type { AssetLoader } from "../../assets/loader";
import type { ResourceId } from "../../assets/manifest";
import { worldCircleRadiiPx, worldToScreen } from "../projection";
import config from "../render-config.json";
import { directionRow, FACING_CAMERA_ROW, frameIndex } from "../sprites/flare-sprite";
import type { LoadedSprite } from "../sprites/sprite-loader";
import { drawPlayerMarker } from "./markers";
import type { Palette } from "./palette";

const OUTLINE_ALPHA = 0.45;
/** 遮挡判断用的人体包围框：1.75 米高、左右各约 0.4 米（画面像素随投影常量换算）。 */
const BODY_HEIGHT_PX = -worldToScreen({ x: 0, y: 0, z: 1.75 }).sy;
const BODY_HALF_WIDTH_PX = worldCircleRadiiPx(0.4).rx;

export interface Actor {
  readonly id: string;
  readonly node: Container;
  readonly ghost: Container;
  /** 画面包围框（基准像素），用于遮挡判断。 */
  readonly halfWidthPx: number;
  readonly heightPx: number;
  pose(timeMs: number, screenDir: { x: number; y: number } | null): void;
}

interface Layer {
  readonly id: ResourceId;
  readonly sprite: Sprite;
  readonly ghost: Sprite;
}

export function createActor(id: string, layerIds: readonly ResourceId[], loader: AssetLoader<LoadedSprite>, palette: Palette): Actor {
  const node = new Container({ label: id });
  const ghost = new Container({ label: `${id}.ghost` });
  ghost.visible = false;
  const fallback = drawPlayerMarker(palette);
  node.addChild(fallback);
  const layers: Layer[] = layerIds.map((lid) => {
    const sprite = new Sprite();
    const g = new Sprite();
    g.tint = palette.outline;
    g.alpha = OUTLINE_ALPHA;
    sprite.scale.set(config.flareSpriteScale);
    g.scale.set(config.flareSpriteScale);
    node.addChild(sprite);
    ghost.addChild(g);
    return { id: lid, sprite, ghost: g };
  });
  let row = FACING_CAMERA_ROW;

  return {
    id,
    node,
    ghost,
    halfWidthPx: BODY_HALF_WIDTH_PX,
    heightPx: BODY_HEIGHT_PX,
    pose(timeMs, screenDir) {
      if (screenDir) row = directionRow(screenDir);
      const action = screenDir ? "run" : "stance";
      let shown = 0;
      for (const layer of layers) {
        const r = loader.peek(layer.id);
        if (r.status !== "ready") continue;
        const a = r.value.file.actions[action] ?? r.value.file.actions["stance"];
        const rect = a?.frames[frameIndex(a, timeMs)]?.[row];
        const tex = a && rect ? r.value.frameTexture(a.image, rect) : null;
        if (!tex || !rect) continue;
        for (const s of [layer.sprite, layer.ghost]) {
          s.texture = tex;
          s.pivot.set(rect[4], rect[5]);
        }
        shown += 1;
      }
      fallback.visible = shown === 0;
      layers.forEach((l) => (l.sprite.visible = !fallback.visible));
    },
  };
}
