import "../../i18n/gallery-copy";
import { useEffect, useRef, type ReactElement } from "react";
import { Application, Container, Graphics, Text } from "pixi.js";
import { worldToScreen } from "../../world/projection";
import { createActor, type Actor } from "../../world/scene/actor";
import { readDocumentPalette } from "../../world/scene/palette";
import { getSpriteLoader } from "../../world/sprites/sprite-loader";
import { PREVIEW_ROWS, previewDirsFrom, previewFrame, previewIdsFrom, previewTuningFrom, walkOffsetPx, type PreviewRow } from "./sprite-preview";
import "../../world/world.css";

// 精灵验收页（P2-C21，只在开发构建与开发机部署里）：#/dev/sprites?id=<资源 ID>[,<资源 ID>]&zoom=2
// 每个精灵一块：8 列方向（S、SW、W、NW、N、NE、E、SE）× 5 行动作（待机、走路、攻击、受击、死亡），用世界里的 actor 取帧，比例取帧表的 scale。
// &dir=E,SE 只看这些方向（放大看）。调步距：&stride=<米>&speed=<毫米/秒>（移速默认 3000），走路行的精灵在 1 米地面格上按移速移动，周期按步距 ÷ 移速，目测脚是否打滑。
const CELL_W = 200;
const CELL_H = 150;
const LABEL_W = 70;
const TOP = 30;
/** 调步距模式只画走路一行，格子加高，精灵在格内来回走。 */
const TUNE_H = 360;

interface Cell {
  readonly actor: Actor;
  readonly row: PreviewRow;
  readonly dir: { readonly x: number; readonly y: number };
  readonly x: number;
  readonly y: number;
}

/** 调步距时走路格里画的 1 米地面格（固定不动，精灵从上面走过），裁在格子里。 */
function groundGrid(cx: number, cy: number, h: number, color: number): Container {
  const box = new Container();
  const g = new Graphics();
  const line = (a: { x: number; y: number }, b: { x: number; y: number }): void => {
    const p = worldToScreen(a);
    const q = worldToScreen(b);
    g.moveTo(cx + p.sx, cy + p.sy).lineTo(cx + q.sx, cy + q.sy);
  };
  for (let i = -6; i <= 6; i += 1) {
    line({ x: i, y: -6 }, { x: i, y: 6 });
    line({ x: -6, y: i }, { x: 6, y: i });
  }
  g.stroke({ width: 1, color, alpha: 0.35 });
  const mask = new Graphics().rect(cx - CELL_W / 2 + 2, cy - h / 2, CELL_W - 4, h).fill(0xffffff);
  box.addChild(mask, g);
  g.mask = mask;
  return box;
}

/** &zoom= 给的倍率，但不超过整块放进窗口的倍率。 */
function zoomOf(hash: string, blocks: number, columns: number, blockH: number, screenW: number, screenH: number): number {
  const v = Number(new URLSearchParams(hash.split("?")[1] ?? "").get("zoom"));
  const want = Number.isFinite(v) && v > 0 && v <= 4 ? v : 1.5;
  const w = LABEL_W + columns * CELL_W;
  const h = TOP + blocks * (blockH + TOP);
  return Math.min(want, screenW / w, screenH / h);
}

export default function SpritePreview(): ReactElement {
  const hostRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const host = hostRef.current;
    if (host === null) return undefined;
    const palette = readDocumentPalette();
    const app = new Application();
    let disposed = false;
    const ids = previewIdsFrom(window.location.hash);
    const tuning = previewTuningFrom(window.location.hash);
    const rows: readonly PreviewRow[] = tuning === null ? PREVIEW_ROWS : ["walk"];
    const rowH = tuning === null ? CELL_H : TUNE_H;
    const blockH = rows.length * rowH;
    const dirs = previewDirsFrom(window.location.hash);
    const style = { fontSize: 14, fill: palette.label };
    void app.init({ resizeTo: host, background: palette.ground, antialias: false }).then(() => {
      if (disposed) return app.destroy(true);
      host.appendChild(app.canvas);
      const stage = new Container();
      stage.scale.set(zoomOf(window.location.hash, ids.length, dirs.length, blockH, app.screen.width, app.screen.height));
      app.stage.addChild(stage);
      const cells: Cell[] = [];
      const loader = getSpriteLoader();
      if (tuning !== null) {
        const note = new Text({ text: `stride ${tuning.strideM ?? "table"} m · speed ${tuning.speedMmPerS} mm/s · min cycle ${tuning.minCycleMs ?? "config"} ms`, style });
        note.position.set(4, TOP + 22);
        stage.addChild(note);
      }
      dirs.forEach((d, c) => {
        const head = new Text({ text: d.name, style });
        head.position.set(LABEL_W + c * CELL_W + CELL_W / 2 - 8, 4);
        stage.addChild(head);
      });
      ids.forEach((id, block) => {
        const y0 = TOP + block * (blockH + TOP);
        const title = new Text({ text: id, style });
        title.position.set(4, y0 - TOP + 4 + (block === 0 ? 14 : 0));
        stage.addChild(title);
        rows.forEach((row, r) => {
          const label = new Text({ text: row, style });
          label.position.set(4, y0 + r * rowH + rowH / 2);
          stage.addChild(label);
          dirs.forEach((d, c) => {
            const x = LABEL_W + c * CELL_W + CELL_W / 2;
            const y = tuning === null ? y0 + (r + 1) * rowH - 16 : y0 + r * rowH + rowH / 2;
            if (tuning !== null) stage.addChild(groundGrid(x, y, rowH, palette.label));
            const actor = createActor(`${id}-${row}-${d.name}`, loader, palette, { overhead: false });
            actor.setLayers([id]);
            actor.node.position.set(x, y);
            stage.addChild(actor.node);
            cells.push({ actor, row, dir: d.dir, x, y });
          });
        });
      });
      const start = performance.now();
      app.ticker.add(() => {
        const t = performance.now() - start;
        for (const cell of cells) {
          if (tuning !== null && cell.row === "walk") {
            const o = walkOffsetPx(cell.dir, tuning.speedMmPerS, t, CELL_W - 60);
            cell.actor.node.position.set(cell.x + o.dx, cell.y + o.dy);
          }
          cell.actor.pose(t, cell.dir, previewFrame(cell.row, t, tuning));
        }
      });
      return undefined;
    });
    return () => {
      disposed = true;
      if (app.renderer !== undefined) app.destroy(true);
    };
  }, []);

  return <div ref={hostRef} data-testid="sprite-preview" style={{ position: "fixed", inset: 0 }} />;
}
