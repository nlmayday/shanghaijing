// 场景里的一个单位：按资源 ID 叠几层 Flare 精灵（角色是脚、腿、身、手、头、武器分层）。
// 精灵没到或缺失时显示占位立柱，不留空白。另带一个“轮廓”副本，被地物挡住时画在最上层，
// 以及头顶名字与生命条（屏幕像素固定大小，P1 v0.1）。显示对象可复用：换实体时用 setLayers 与 setInfo 重新绑定。
// 动作（挥砍、施法、受击、死亡）由动作时间线（action-timeline.ts）给出，这里只按它取帧。
import { type ColorMatrix, ColorMatrixFilter, Container, Graphics, Sprite, Text, type RenderLayer, type Texture, type TextStyleOptions } from "pixi.js";
import type { AssetLoader } from "../../assets/loader";
import type { MonsterRank } from "../../gen/shj/v1/world_pb";
import type { ResourceId } from "../../assets/manifest";
import { worldCircleRadiiPx, worldToScreen } from "../projection";
import config from "../render-config.json";
import { directionRow, FACING_CAMERA_ROW, frameIndex, runCycleMs, type FrameRect, type SpriteAction, type SpriteFile } from "../sprites/flare-sprite";
import { bodyExtent } from "../sprites/atlas-body";
import type { LoadedSprite } from "../sprites/sprite-loader";
import { frameOfProgress, frameOfProgressHit, pickFrameAction, type ActionFrame } from "./action-timeline";
import { drawPlayerMarker, drawStake } from "./markers";
import { bossPlateRaisePx } from "./overhead-layout";
import type { Palette } from "./palette";
import { atlasScaleFor, bodyHeightPx, referenceFootPx, spriteScaleFor, stakeShape, unitFitOf } from "./unit-fit";
import { castActionLog } from "./cast-action-log";
import { warnMissingAnim } from "./missing-anim";

const OUTLINE_ALPHA = 0.45;
/** 遮挡判断用的人体包围框：1.75 米高、左右各约 0.4 米（画面像素随投影常量换算）。 */
const BODY_HEIGHT_PX = -worldToScreen({ x: 0, y: 0, z: 1.75 }).sy;
const BODY_HALF_WIDTH_PX = worldCircleRadiiPx(0.4).rx;
/** 头顶名字的深色描边与阴影（总指挥 2026-12-26：名字压在红色预警上也要看得清）；颜色取 --world-bg。 */
const LABEL_STROKE_PX = config.labelStrokePx;

function labelStyle(fill: number, palette: Palette): TextStyleOptions {
  const s = config.labelShadow;
  return {
    fontSize: config.labelFontPx,
    fill,
    stroke: { color: palette.bg, width: LABEL_STROKE_PX, join: "round" },
    dropShadow: { color: palette.bg, alpha: s.alpha, blur: s.blurPx, distance: s.distancePx, angle: Math.PI / 2 },
  };
}

/** 把颜色向白色混合 white（0 到 1）的 5×4 颜色矩阵，透明度不变。 */
/** 受击闪白与被控变暗合在一个颜色矩阵里：先按 dim 变暗，再按 white 向白色靠（E01 裁定③）。 */
export function tintMatrix(white: number, dim: number): ColorMatrixFilter["matrix"] {
  const k = (1 - white) * (1 - dim);
  return [k, 0, 0, 0, white, 0, k, 0, 0, white, 0, 0, k, 0, white, 0, 0, 0, 1, 0];
}

export interface Actor {
  readonly node: Container;
  readonly ghost: Container;
  /** 身体包围框（基准像素），用于被遮挡判断与头顶位置；木桩等按 unitFit 配置的高度。 */
  readonly halfWidthPx: number;
  readonly heightPx: number;
  /** 当前所画精灵帧的包围框（基准像素），用于判断它挡不挡别人（大型怪物比人宽高）。 */
  extentPx(): Extent;
  /** 绑定精灵分层（从下往上）；与当前相同则不动。 */
  /** 换分层；tints 与 ids 一一对应（数值颜色，null 或缺省不染）。 */
  setLayers(ids: readonly ResourceId[], tints?: readonly (number | null)[]): void;
  /** 头顶名字与生命条；值没变不重画。hpMax 为 0 不画生命条。affix：名字前的词缀前缀与它的颜色（P2-C24，按品阶色）。 */
  setInfo(name: string, hp: number, hpMax: number, affix?: OverheadAffix): void;
  /** 头顶名字（含词缀前缀）的宽度（屏幕像素，未乘界面系数）：名字条避让按它判断重叠。 */
  nameWidthPx(): number;
  /** 头顶名字与血条显示与否（P1-C19 防重叠，规则见 overhead-rule.ts）；身体不受影响。 */
  setOverheadVisible(visible: boolean): void;
  /** 头顶服务标记（服务 NPC，P2-C14）：名字上方的菱形；值没变不重画。 */
  setServiceMark(on: boolean): void;
  /** 头顶名字条在原位之上再抬多少（世界像素，负为向上）：投影过近的名字条错开用。 */
  setOverheadLift(dyPx: number): void;
  /** 名牌按品阶额外抬高（首领类单位，总指挥 2026-12-30）；不是怪物传 undefined。 */
  setPlateRank(rank: MonsterRank | undefined): void;
  /** 头顶名字条底边在脚底之上的高度（世界像素，含错开的抬高量）：伤害数字从这之上起跳。 */
  overheadTopPx(): number;
  setVisible(visible: boolean): void;
  /** 界面系数（世界缩放的倒数）：头顶名字与生命条乘它，屏幕上大小固定。 */
  setUiScale(k: number): void;
  /** 受击反馈：white 为向白色混合的比例，dx、dy 为身体的表现位移，tilt 为后仰角（弧度）；全 0 恢复原样。 */
  /** dim：被控变暗（0 到 1，E01 裁定③）。 */
  react(white: number, dxPx: number, dyPx?: number, tilt?: number, dim?: number): void;
  /** 朝向某个屏幕方向（出招时朝目标），不移动。 */
  face(screenDir: { x: number; y: number }): void;
  /** 取帧：frame 为空时按是否在走播跑动或站立。 */
  pose(timeMs: number, screenDir: { x: number; y: number } | null, frame?: ActionFrame): void;
}

export interface Extent {
  readonly halfWidthPx: number;
  readonly heightPx: number;
}

const BODY_EXTENT: Extent = { halfWidthPx: BODY_HALF_WIDTH_PX, heightPx: BODY_HEIGHT_PX };

/** 一帧精灵（缩放后）的包围框：锚点左右取宽的一侧，高取锚点以上。 */
function frameExtent(rect: FrameRect, k: number): Extent {
  return { halfWidthPx: Math.max(rect[4], rect[2] - rect[4]) * k, heightPx: rect[5] * k };
}

const union = (a: Extent, b: Extent): Extent => ({ halfWidthPx: Math.max(a.halfWidthPx, b.halfWidthPx), heightPx: Math.max(a.heightPx, b.heightPx) });

/** 这组分层是否画程序化木桩（unitFit 的 draw: stake），是则返回木桩高度（米）。 */
function stakeHeightOf(ids: readonly ResourceId[]): number | null {
  const fit = ids.length === 1 && ids[0] !== undefined ? unitFitOf(ids[0]) : null;
  return fit?.draw === "stake" && fit.heightM !== undefined ? fit.heightM : null;
}

/** 亮度权重（Rec. 601）。 */
const LUMA = [0.299, 0.587, 0.114] as const;

/**
 * 重染色颜色矩阵（4×5，行主序）：先取亮度，再乘目标色各通道与增益，透明度不变。
 * Flare 衣服底色是棕、藏青、暗红，乘色只能更暗；这样白袍才能画白（w01 NPC 临时外观）。
 */
export function recolorMatrix(color: number, gain: number): number[] {
  const channel = (c: number): number[] => [...LUMA.map((k) => (k * gain * c) / 255), 0, 0];
  return [...channel((color >> 16) & 0xff), ...channel((color >> 8) & 0xff), ...channel(color & 0xff), 0, 0, 0, 1, 0];
}

const recolorFilters = new Map<number, ColorMatrixFilter>();
/** 同一颜色共用一个滤镜。 */
function recolorFilter(color: number): ColorMatrixFilter {
  const hit = recolorFilters.get(color);
  if (hit) return hit;
  const f = new ColorMatrixFilter();
  f.matrix = recolorMatrix(color, config.npcRecolorGain) as ColorMatrix;
  recolorFilters.set(color, f);
  return f;
}

interface Layer {
  id: ResourceId | null;
  readonly sprite: Sprite;
  readonly ghost: Sprite;
}

export interface ActorOptions {
  /** 画头顶名字与生命条（自己的角色也画）。 */
  readonly overhead: boolean;
  /** 头顶名字条改画到这一层（预警之上，2026-12-26）；不给时随角色节点绘制。 */
  readonly labelLayer?: RenderLayer;
}

/** 这一层精灵此刻的动作与帧号。 */
function frameOf(file: SpriteFile, frame: ActionFrame, id: ResourceId | null): { a: SpriteAction; index: number } | null {
  const name = pickFrameAction(frame, (n) => file.actions[n] !== undefined, id === null ? undefined : (anim) => warnMissingAnim(id, anim));
  if (id !== null && frame.mode === "progress") castActionLog.record(id, frame.variant ?? frame.action, name, performance.now());
  const a = file.actions[name] ?? file.actions["stance"];
  if (!a) return null;
  if (frame.mode === "progress" && name !== "stance") {
    const n = a.frames.length;
    return { a, index: a.hitFrame === undefined ? frameOfProgress(frame.progress, n) : frameOfProgressHit(frame.progress, n, a.hitFrame) };
  }
  const speed = frame.speedMmPerS ?? 0;
  const stride = frame.strideM ?? a.strideM;
  const timed = name === "run" && stride !== undefined && speed > 0 ? { ...a, durationMs: runCycleMs(a, speed, frame.strideM, frame.minCycleMs) } : a;
  return { a, index: frameIndex(timed, frame.elapsedMs) };
}

function drawBar(bar: Graphics, palette: Palette, hp: number, hpMax: number): void {
  bar.clear();
  if (hpMax <= 0) return;
  const w = config.hpBarWidthPx;
  const filled = Math.max(0, Math.min(1, hp / hpMax)) * w;
  bar.rect(0, 0, w, config.hpBarHeightPx).fill({ color: palette["hp-back"], alpha: 0.85 });
  if (filled > 0) bar.rect(0, 0, filled, config.hpBarHeightPx).fill({ color: palette["hp-fill"] });
}

/** 服务标记：名字上方的菱形（第一次需要时才画）。 */
function drawServiceMark(palette: Palette): Graphics {
  const r = config.npcMarkPx;
  const mark = new Graphics({ label: "service-mark" });
  mark.poly([0, -r, r, 0, 0, r, -r, 0]).fill({ color: palette.npc }).stroke({ color: palette.bg, width: 1 });
  mark.y = -config.overheadGapPx * 3 - config.hpBarHeightPx - config.labelFontPx - r;
  return mark;
}

export interface OverheadAffix {
  readonly text: string;
  readonly color: number;
}

function makeOverhead(palette: Palette): { root: Container; bar: Graphics; name: Text; affix: Text } {
  const root = new Container({ label: "overhead" });
  root.y = -BODY_HEIGHT_PX;
  const bar = new Graphics({ label: "hp-bar" });
  const name = new Text({ text: "", style: labelStyle(palette.label, palette) });
  name.anchor.set(0.5, 1);
  bar.position.set(-config.hpBarWidthPx / 2, -config.overheadGapPx - config.hpBarHeightPx);
  name.position.set(0, -config.overheadGapPx * 2 - config.hpBarHeightPx);
  const affix = new Text({ text: "", style: labelStyle(palette.elite, palette) });
  affix.anchor.set(0, 1);
  affix.position.set(0, name.position.y);
  affix.visible = false;
  root.addChild(bar, name, affix);
  return { root, bar, name, affix };
}

/** 名字一段或两段：有词缀时词缀前缀（品阶色）与名字左右相接、整体居中；没有时名字居中。 */
function layoutName(overhead: { readonly name: Text; readonly affix: Text }, name: string, affix: OverheadAffix | undefined): void {
  overhead.name.text = name;
  const text = affix?.text ?? "";
  overhead.affix.visible = text !== "";
  if (affix === undefined || text === "") {
    overhead.name.anchor.set(0.5, 1);
    overhead.name.x = 0;
    return;
  }
  overhead.affix.text = text;
  overhead.affix.style.fill = affix.color;
  const total = overhead.affix.width + overhead.name.width;
  overhead.affix.x = -total / 2;
  overhead.name.anchor.set(0, 1);
  overhead.name.x = -total / 2 + overhead.affix.width;
}

export function createActor(label: string, loader: AssetLoader<LoadedSprite>, palette: Palette, options: ActorOptions): Actor {
  const node = new Container({ label });
  const ghost = new Container({ label: `${label}.ghost` });
  ghost.visible = false;
  // 精灵与占位立柱放进 body，受击闪白的滤镜、位移与后仰只作用于它；头顶内容是 node 的另一个子级，不受影响。
  const body = new Container({ label: `${label}.body` });
  const fallback = drawPlayerMarker(palette);
  body.addChild(fallback);
  node.addChild(body);
  const layers: Layer[] = [];
  const overhead = makeOverhead(palette);
  if (options.overhead) {
    node.addChild(overhead.root);
    options.labelLayer?.attach(overhead.root);
  }
  let row = FACING_CAMERA_ROW;
  let whiteFilter: ColorMatrixFilter | null = null;
  let shownName = "";
  let shownAffix = "";
  let shownAffixColor = -1;
  let shownHp = -1;
  let shownMax = -1;
  let heightPx = BODY_HEIGHT_PX;
  /** 名字条错开的抬高量（世界像素，负为向上）。 */
  let lift = 0;
  let plateRank: MonsterRank | undefined;
  const placeOverhead = (): void => {
    overhead.root.y = -heightPx - bossPlateRaisePx(plateRank, heightPx) + lift;
  };
  let extent: Extent = BODY_EXTENT;
  /** 程序化木桩（unitFit 配了 draw: stake 时用），第一次需要时才画。 */
  let stake: Graphics | null = null;
  let serviceMark: Graphics | null = null;
  let stakeHeightM: number | null = null;

  const bindStake = (heightM: number | null): void => {
    stakeHeightM = heightM;
    if (heightM === null || stake !== null) return;
    stake = drawStake(heightM, palette);
    stake.visible = false;
    body.addChild(stake);
  };

  const slot = (i: number): Layer => {
    const have = layers[i];
    if (have) return have;
    const sprite = new Sprite();
    sprite.label = "layer";
    const g = new Sprite();
    g.tint = palette.outline;
    g.alpha = OUTLINE_ALPHA;
    body.addChildAt(sprite, 1 + i);
    ghost.addChild(g);
    const made: Layer = { id: null, sprite, ghost: g };
    layers.push(made);
    return made;
  };

  const textureOf = (sprite: LoadedSprite, frame: ActionFrame, id: ResourceId | null = null): { tex: Texture; rect: FrameRect } | null => {
    const picked = frameOf(sprite.file, frame, id);
    const rect = picked?.a.frames[picked.index]?.[row];
    const tex = picked && rect ? sprite.frameTexture(picked.a.image, rect) : null;
    return tex && rect ? { tex, rect } : null;
  };

  /** 显示这一层这一帧，返回它的包围框；没画出来返回 null。 */
  const showLayer = (layer: Layer, frame: ActionFrame): Extent | null => {
    layer.sprite.visible = false;
    if (!layer.id || stakeHeightM !== null) return null;
    const r = loader.peek(layer.id);
    if (r.status !== "ready") return null;
    // 动作图集缺失时退回站立，而不是退回占位立柱。
    const got = textureOf(r.value, frame, layer.id) ?? textureOf(r.value, { ...frame, action: "stance", mode: "clock" });
    if (!got) return null;
    const { tex, rect } = got;
    const k = r.value.scale === undefined ? spriteScaleFor(layer.id, referenceFootPx(r.value.file)) : atlasScaleFor(layer.id, r.value.scale);
    for (const s of [layer.sprite, layer.ghost]) {
      s.texture = tex;
      s.pivot.set(rect[4], rect[5]);
      s.scale.set(k);
    }
    layer.sprite.visible = true;
    const body = r.value.bodyBox?.(rect);
    if (body === undefined) return frameExtent(rect, k);
    return body === null ? { halfWidthPx: 0, heightPx: 0 } : bodyExtent(body, rect, k);
  };

  const stakeExtent = (heightM: number): Extent => {
    const s = stakeShape(heightM);
    return { halfWidthPx: s.halfWidthPx, heightPx: s.heightPx };
  };

  return {
    node,
    ghost,
    halfWidthPx: BODY_HALF_WIDTH_PX,
    get heightPx() {
      return heightPx;
    },
    extentPx: () => extent,
    setLayers(ids, tints) {
      ids.forEach((id, i) => {
        const layer = slot(i);
        layer.id = id;
        const tint = tints?.[i] ?? null;
        layer.sprite.filters = tint === null ? null : [recolorFilter(tint)];
      });
      for (let i = ids.length; i < layers.length; i += 1) {
        const rest = layers[i] as Layer;
        rest.id = null;
        rest.sprite.filters = null;
      }
      bindStake(stakeHeightOf(ids));
      heightPx = bodyHeightPx(ids);
      placeOverhead();
    },
    setServiceMark(on) {
      if (on && serviceMark === null) {
        serviceMark = drawServiceMark(palette);
        overhead.root.addChild(serviceMark);
      }
      if (serviceMark !== null) serviceMark.visible = on;
    },
    setOverheadVisible(visible) {
      overhead.root.visible = visible;
    },
    setOverheadLift(dyPx) {
      lift = dyPx;
      placeOverhead();
    },
    setPlateRank(rank) {
      if (rank === plateRank) return;
      plateRank = rank;
      placeOverhead();
    },
    overheadTopPx: () => heightPx + bossPlateRaisePx(plateRank, heightPx) - lift,
    nameWidthPx: () => overhead.name.width + (overhead.affix.visible ? overhead.affix.width : 0),
    setInfo(name, hp, hpMax, affix) {
      const affixText = affix?.text ?? "";
      if (name !== shownName || affixText !== shownAffix || (affix !== undefined && affix.color !== shownAffixColor)) {
        shownName = name;
        shownAffix = affixText;
        shownAffixColor = affix?.color ?? -1;
        layoutName(overhead, name, affix);
      }
      if (hp === shownHp && hpMax === shownMax) return;
      shownHp = hp;
      shownMax = hpMax;
      drawBar(overhead.bar, palette, hp, hpMax);
    },
    setVisible(visible) {
      node.visible = visible;
      if (!visible) ghost.visible = false;
    },
    setUiScale(k) {
      overhead.root.scale.set(k);
    },
    react(white, dxPx, dyPx = 0, tilt = 0, dim = 0) {
      body.position.set(dxPx, dyPx);
      body.rotation = tilt;
      if (white <= 0 && dim <= 0) {
        body.filters = [];
        return;
      }
      whiteFilter ??= new ColorMatrixFilter();
      whiteFilter.matrix = tintMatrix(white, dim);
      body.filters = [whiteFilter];
    },
    face(screenDir) {
      row = directionRow(screenDir);
    },
    pose(timeMs, screenDir, frame) {
      if (screenDir) row = directionRow(screenDir);
      const f: ActionFrame = frame ?? { action: screenDir ? "run" : "stance", mode: "clock", progress: 0, elapsedMs: timeMs };
      let shown: Extent | null = null;
      for (const layer of layers) {
        const e = showLayer(layer, f);
        if (e) shown = shown ? union(shown, e) : e;
      }
      if (stake) stake.visible = stakeHeightM !== null;
      fallback.visible = shown === null && stakeHeightM === null;
      extent = stakeHeightM !== null ? stakeExtent(stakeHeightM) : (shown ?? BODY_EXTENT);
    },
  };
}
