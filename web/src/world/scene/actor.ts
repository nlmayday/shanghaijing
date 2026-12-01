// 场景里的一个单位：按资源 ID 叠几层 Flare 精灵（角色是脚、腿、身、手、头、武器分层）。
// 精灵没到或缺失时显示占位立柱，不留空白。另带一个“轮廓”副本，被地物挡住时画在最上层，
// 以及头顶名字与生命条。显示对象可复用：换实体时用 setLayers 与 setInfo 重新绑定。
import { ColorMatrixFilter, Container, Graphics, Sprite, Text } from "pixi.js";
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

/** 把颜色向白色混合 white（0 到 1）的 5×4 颜色矩阵，透明度不变。 */
function whiteMatrix(white: number): ColorMatrixFilter["matrix"] {
  const k = 1 - white;
  return [k, 0, 0, 0, white, 0, k, 0, 0, white, 0, 0, k, 0, white, 0, 0, 0, 1, 0];
}

export interface Actor {
  readonly node: Container;
  readonly ghost: Container;
  /** 画面包围框（基准像素），用于遮挡判断与点选。 */
  readonly halfWidthPx: number;
  readonly heightPx: number;
  /** 绑定精灵分层（从下往上）；与当前相同则不动。 */
  setLayers(ids: readonly ResourceId[]): void;
  /** 头顶名字与生命条；值没变不重画。hpMax 为 0 不画生命条。 */
  setInfo(name: string, hp: number, hpMax: number): void;
  setVisible(visible: boolean): void;
  /** 受击反馈（P1-F03）：white 为向白色混合的比例，dxPx 为水平抖动；0、0 恢复原样。 */
  react(white: number, dxPx: number): void;
  pose(timeMs: number, screenDir: { x: number; y: number } | null): void;
}

interface Layer {
  id: ResourceId | null;
  readonly sprite: Sprite;
  readonly ghost: Sprite;
}

export interface ActorOptions {
  /** 画头顶名字与生命条（自己的角色也画）。 */
  readonly overhead: boolean;
}

export function createActor(label: string, loader: AssetLoader<LoadedSprite>, palette: Palette, options: ActorOptions): Actor {
  const node = new Container({ label });
  const ghost = new Container({ label: `${label}.ghost` });
  ghost.visible = false;
  // 精灵与占位立柱放进 body，受击闪白的滤镜只挂在它上面；名字与血条是 node 的直接子级，不受影响。
  const body = new Container({ label: `${label}.body` });
  const fallback = drawPlayerMarker(palette);
  body.addChild(fallback);
  node.addChild(body);
  const layers: Layer[] = [];
  const bar = new Graphics({ label: "hp-bar" });
  const nameText = new Text({ text: "", style: { fontSize: config.labelFontPx, fill: palette.label } });
  nameText.anchor.set(0.5, 1);
  const overheadY = -BODY_HEIGHT_PX - config.overheadGapPx;
  bar.position.set(-config.hpBarWidthPx / 2, overheadY - config.hpBarHeightPx);
  nameText.position.set(0, overheadY - config.hpBarHeightPx - config.overheadGapPx);
  if (options.overhead) node.addChild(bar, nameText);
  let row = FACING_CAMERA_ROW;
  let shake = 0;
  let whiteFilter: ColorMatrixFilter | null = null;
  let shownName = "";
  let shownHp = -1;
  let shownMax = -1;

  const slot = (i: number): Layer => {
    const have = layers[i];
    if (have) return have;
    const sprite = new Sprite();
    const g = new Sprite();
    g.tint = palette.outline;
    g.alpha = OUTLINE_ALPHA;
    sprite.scale.set(config.flareSpriteScale);
    g.scale.set(config.flareSpriteScale);
    body.addChildAt(sprite, 1 + i);
    ghost.addChild(g);
    const made: Layer = { id: null, sprite, ghost: g };
    layers.push(made);
    return made;
  };

  return {
    node,
    ghost,
    halfWidthPx: BODY_HALF_WIDTH_PX,
    heightPx: BODY_HEIGHT_PX,
    setLayers(ids) {
      ids.forEach((id, i) => {
        slot(i).id = id;
      });
      for (let i = ids.length; i < layers.length; i += 1) (layers[i] as Layer).id = null;
    },
    setInfo(name, hp, hpMax) {
      if (name !== shownName) {
        shownName = name;
        nameText.text = name;
      }
      if (hp === shownHp && hpMax === shownMax) return;
      shownHp = hp;
      shownMax = hpMax;
      bar.clear();
      if (hpMax <= 0) return;
      const w = config.hpBarWidthPx;
      const filled = Math.max(0, Math.min(1, hp / hpMax)) * w;
      bar.rect(0, 0, w, config.hpBarHeightPx).fill({ color: palette["hp-back"], alpha: 0.8 });
      if (filled > 0) bar.rect(0, 0, filled, config.hpBarHeightPx).fill({ color: palette["hp-fill"] });
    },
    setVisible(visible) {
      node.visible = visible;
      if (!visible) ghost.visible = false;
    },
    react(white, dxPx) {
      shake = dxPx;
      if (white <= 0) {
        body.filters = [];
        return;
      }
      whiteFilter ??= new ColorMatrixFilter();
      whiteFilter.matrix = whiteMatrix(white);
      body.filters = [whiteFilter];
    },
    pose(timeMs, screenDir) {
      fallback.x = shake;
      if (screenDir) row = directionRow(screenDir);
      const action = screenDir ? "run" : "stance";
      let shown = 0;
      for (const layer of layers) {
        layer.sprite.visible = false;
        if (!layer.id) continue;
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
        layer.sprite.visible = true;
        layer.sprite.x = shake;
        shown += 1;
      }
      fallback.visible = shown === 0;
    },
  };
}
