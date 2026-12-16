import { useEffect, useRef, type ReactElement } from "react";
import { Application, Container, Text } from "pixi.js";
import { createActor, type Actor } from "../../world/scene/actor";
import { readDocumentPalette } from "../../world/scene/palette";
import { getSpriteLoader } from "../../world/sprites/sprite-loader";
import { PREVIEW_DIRECTIONS, PREVIEW_ROWS, previewFrame, previewIdsFrom, type PreviewRow } from "./sprite-preview";
import "../../world/world.css";

// 精灵验收页（P2-C21，只在开发构建与开发机部署里）：#/dev/sprites?id=<资源 ID>[,<资源 ID>]&zoom=2
// 每个精灵一块：8 列方向（S、SW、W、NW、N、NE、E、SE）× 3 行动作（待机、走路、攻击），用世界里的 actor 取帧，比例取帧表的 scale。
const CELL_W = 200;
const CELL_H = 150;
const LABEL_W = 70;
const TOP = 30;

interface Cell {
  readonly actor: Actor;
  readonly row: PreviewRow;
  readonly dir: { readonly x: number; readonly y: number };
}

/** &zoom= 给的倍率，但不超过整块放进窗口的倍率。 */
function zoomOf(hash: string, blocks: number, screenW: number, screenH: number): number {
  const v = Number(new URLSearchParams(hash.split("?")[1] ?? "").get("zoom"));
  const want = Number.isFinite(v) && v > 0 && v <= 4 ? v : 1.5;
  const w = LABEL_W + PREVIEW_DIRECTIONS.length * CELL_W;
  const h = TOP + blocks * (PREVIEW_ROWS.length * CELL_H + TOP);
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
    const style = { fontSize: 14, fill: palette.label };
    void app.init({ resizeTo: host, background: palette.ground, antialias: false }).then(() => {
      if (disposed) return app.destroy(true);
      host.appendChild(app.canvas);
      const stage = new Container();
      stage.scale.set(zoomOf(window.location.hash, ids.length, app.screen.width, app.screen.height));
      app.stage.addChild(stage);
      const cells: Cell[] = [];
      const loader = getSpriteLoader();
      PREVIEW_DIRECTIONS.forEach((d, c) => {
        const head = new Text({ text: d.name, style });
        head.position.set(LABEL_W + c * CELL_W + CELL_W / 2 - 8, 4);
        stage.addChild(head);
      });
      ids.forEach((id, block) => {
        const y0 = TOP + block * (PREVIEW_ROWS.length * CELL_H + TOP);
        const title = new Text({ text: id, style });
        title.position.set(4, y0 - TOP + 4 + (block === 0 ? 14 : 0));
        stage.addChild(title);
        PREVIEW_ROWS.forEach((row, r) => {
          const label = new Text({ text: row, style });
          label.position.set(4, y0 + r * CELL_H + CELL_H / 2);
          stage.addChild(label);
          PREVIEW_DIRECTIONS.forEach((d, c) => {
            const actor = createActor(`${id}-${row}-${d.name}`, loader, palette, { overhead: false });
            actor.setLayers([id]);
            actor.node.position.set(LABEL_W + c * CELL_W + CELL_W / 2, y0 + (r + 1) * CELL_H - 16);
            stage.addChild(actor.node);
            cells.push({ actor, row, dir: d.dir });
          });
        });
      });
      const start = performance.now();
      app.ticker.add(() => {
        const t = performance.now() - start;
        for (const cell of cells) cell.actor.pose(t, cell.dir, previewFrame(cell.row, t));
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
