// 地面掉落的 PixiJS 绘制（P2-C13）：脚下一圈地面椭圆加一根光柱（高度按品阶，世界像素），光柱顶上是屏幕大小固定的标签：
// 名称（品阶色）、归属标记（自己实心圆、他人空心方，形状加文字区分）、保护剩余与总剩余。取值在 loot-labels.ts（有单元测试）。
// 文案由页面注入（世界代码不静态引用文案表）；颜色取 tokens（readLootPalette）。
import { Container, Graphics, Text } from "pixi.js";
import type { LootOwner } from "../../app/panels/loot/loot-model";
import { worldCircleRadiiPx, worldToScreen } from "../projection";
import config from "../render-config.json";
import { beamHeightPx, hoveredLoot, lootInfoVisible, lootLabelOf, stackLootLabels, visibleGroundLoot, type GroundLoot, type LootLabel } from "./loot-labels";
import type { LootPalette } from "./palette";

const cfg = config.loot;

export interface LootLabelCopy {
  owner(owner: LootOwner): string;
  protect(seconds: number): string;
  expire(seconds: number): string;
}

export interface LootLayerDeps {
  /** 光柱与地面圈（贴地，单位之下）。 */
  readonly beams: Container;
  /** 标签（单位之上）。 */
  readonly labels: Container;
  readonly palette: LootPalette;
  readonly copy: LootLabelCopy;
  /** 文字描边色（世界底色）。 */
  readonly strokeColor: number;
  readonly urgentWarnMs: number;
  /** 大屏上限框过滤（scene/limit-filter.ts）：框外的掉落不画光柱与标签。 */
  readonly inLimit?: () => (p: { sx: number; sy: number }) => boolean;
}

/** 指针在世界逻辑像素里的位置；不在画面上为 null。 */
export type LootPointer = { readonly sx: number; readonly sy: number } | null;

export interface LootLayer {
  /** focusId：被选中的掉落（世界接线时给）；悬停由 pointer 判定。 */
  frame(drops: readonly GroundLoot[], nowMs: number, uiScale: number, pointer?: LootPointer, focusId?: string | null): void;
  count(): number;
  /** 上一帧指针悬停的掉落（点地上掉落拾取用）；没有为 null。 */
  hovered(): string | null;
  destroy(): void;
}

interface Node {
  readonly beam: Graphics;
  readonly label: Container;
  readonly mark: Graphics;
  readonly backing: Graphics;
  readonly name: Text;
  readonly info: Text;
  /** 光柱上次按哪个品阶画的（品阶不变不重画）。 */
  drawn: string | null;
}

function makeNode(deps: LootLayerDeps): Node {
  const stroke = { color: deps.strokeColor, width: cfg.strokePx, join: "round" as const };
  const beam = new Graphics();
  const label = new Container();
  const mark = new Graphics();
  const backing = new Graphics();
  const name = new Text({ text: "", style: { fontSize: cfg.nameFontPx, fontWeight: "bold", stroke } });
  const info = new Text({ text: "", style: { fontSize: cfg.infoFontPx, fill: deps.palette.ownerOther, stroke } });
  name.anchor.set(0.5, 1);
  info.anchor.set(0.5, 1);
  label.addChild(backing, mark, name, info);
  deps.beams.addChild(beam);
  deps.labels.addChild(label);
  return { beam, label, mark, backing, name, info, drawn: null };
}

function drawBeam(g: Graphics, color: number, heightPx: number): void {
  const { rx, ry } = worldCircleRadiiPx(cfg.ringRadiusM);
  const half = cfg.beamWidthPx / 2;
  g.clear();
  g.ellipse(0, 0, rx, ry).fill({ color, alpha: cfg.beamAlpha }).stroke({ width: 1, color, alpha: cfg.coreAlpha });
  g.rect(-half, -heightPx, cfg.beamWidthPx, heightPx).fill({ color, alpha: cfg.beamAlpha });
  g.moveTo(0, 0).lineTo(0, -heightPx).stroke({ width: 1, color, alpha: cfg.coreAlpha });
}

/** 归属标记：自己实心圆，他人空心方，无归属不画。 */
function drawOwnerMark(g: Graphics, owner: LootOwner, palette: LootPalette, x: number, y: number): void {
  const s = cfg.ownerMarkPx;
  g.clear();
  if (owner === "self") g.circle(x, y, s / 2).fill({ color: palette.ownerSelf });
  if (owner === "other") g.rect(x - s / 2, y - s / 2, s, s).stroke({ width: 2, color: palette.ownerOther });
}

function infoText(l: LootLabel, copy: LootLabelCopy): string {
  const parts = [copy.owner(l.owner)];
  if (l.protectLeftS !== null) parts.push(copy.protect(l.protectLeftS));
  parts.push(copy.expire(l.totalLeftS));
  return parts.join(" · ");
}

/** 名称后的深色底衬：地面颜色各异，名称靠它保证可读。 */
function drawBacking(g: Graphics, name: Text, color: number): void {
  const pad = cfg.backingPadPx;
  const w = name.width + pad * 2;
  const h = name.height + pad;
  g.clear();
  g.roundRect(name.x - w / 2, name.y - name.height - pad / 2, w, h, pad).fill({ color, alpha: cfg.backingAlpha });
}

function paintLabel(n: Node, l: LootLabel, deps: LootLayerDeps, focused: boolean): void {
  const showInfo = lootInfoVisible(l, focused);
  n.name.text = l.name;
  n.name.style.fill = deps.palette.quality[l.quality];
  n.info.visible = showInfo;
  n.mark.visible = showInfo;
  n.name.position.set(0, showInfo ? -cfg.infoFontPx - cfg.backingPadPx : 0);
  drawBacking(n.backing, n.name, deps.palette.backing);
  if (!showInfo) return;
  n.info.text = infoText(l, deps.copy);
  n.info.style.fill = l.urgent ? deps.palette.urgent : l.owner === "self" ? deps.palette.ownerSelf : deps.palette.ownerOther;
  n.info.position.set(0, 0);
  drawOwnerMark(n.mark, l.owner, deps.palette, -n.info.width / 2 - cfg.ownerMarkPx, -cfg.infoFontPx / 2);
}

export function createLootLayer(deps: LootLayerDeps): LootLayer {
  const nodes = new Map<string, Node>();
  const drop = (id: string): void => {
    const n = nodes.get(id);
    if (n === undefined) return;
    n.beam.destroy();
    n.label.destroy({ children: true });
    nodes.delete(id);
  };
  let lastHovered: string | null = null;
  return {
    frame(drops, nowMs, uiScale, pointer = null, focusId = null) {
      const shown = visibleGroundLoot(drops, nowMs, deps.inLimit?.());
      const hovered = hoveredLoot(drops, pointer, uiScale, nowMs);
      lastHovered = hovered;
      const keep = new Set(shown.map((d) => d.dropId));
      for (const id of [...nodes.keys()]) if (!keep.has(id)) drop(id);
      const anchors = shown.map((d) => {
        const foot = worldToScreen({ x: d.xM, y: d.yM });
        return { id: d.dropId, sx: foot.sx, sy: foot.sy - beamHeightPx(d.quality) - cfg.labelGapPx * uiScale };
      });
      const lifts = stackLootLabels([...anchors].reverse(), uiScale);
      shown.forEach((d, i) => {
        const n = nodes.get(d.dropId) ?? makeNode(deps);
        nodes.set(d.dropId, n);
        const foot = worldToScreen({ x: d.xM, y: d.yM });
        const a = anchors[i];
        if (n.drawn !== d.quality) {
          drawBeam(n.beam, deps.palette.quality[d.quality], beamHeightPx(d.quality));
          n.drawn = d.quality;
        }
        n.beam.position.set(foot.sx, foot.sy);
        paintLabel(n, lootLabelOf(d, nowMs, deps.urgentWarnMs), deps, d.dropId === hovered || d.dropId === focusId);
        n.label.scale.set(uiScale);
        n.label.position.set(a?.sx ?? foot.sx, (a?.sy ?? foot.sy) + (lifts.get(d.dropId) ?? 0));
      });
    },
    count: () => nodes.size,
    hovered: () => lastHovered,
    destroy() {
      for (const id of [...nodes.keys()]) drop(id);
    },
  };
}
