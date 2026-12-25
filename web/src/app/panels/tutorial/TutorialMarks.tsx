// 教学高亮：HUD 元素的高亮框、PC 移动提示、世界目标光圈，各带一个箭头。只画，不拦指针（玩家照常点得到下面的 HUD 与世界）。
import type { ReactElement, ReactNode } from "react";
import type { HudElement } from "../hud/hud-elements";
import { tt } from "../../../i18n/tutorial";
import { cssNumbers } from "../../../ui/css-vars";
import type { HudRect } from "../hud/hud-layout";
import { arrowDir, highlightRect, MARKER_RADIUS, MOVE_RECT } from "./tutorial-layout";
import type { TutorialHighlight, WorldPos } from "./tutorial-model";

/** 世界坐标（米）按当前镜头投影到屏幕：相对屏幕中心的偏移（设计单位）；不在视野里时为 null。由世界层提供，镜头动了就重新投影。 */
/** edge：目标在屏幕外时，世界层算好的边缘位置（同一单位）与指向目标的角度（0 朝右、顺时针）；给了就画边缘箭头、不画光圈。 */
export type MarkerProjector = (pos: WorldPos) => { readonly x: number; readonly y: number; readonly edge?: { readonly x: number; readonly y: number; readonly angleDeg: number } | null } | null;

interface BoxProps {
  readonly rect: HudRect;
  readonly target: string;
  readonly children?: ReactNode;
}

function Box({ rect, target, children }: BoxProps): ReactElement {
  return (
    <div
      className="hud__slot tutorial-hl"
      data-testid="tutorial-highlight"
      data-target={target}
      data-anchor={rect.anchor}
      style={cssNumbers({ "--hx": rect.x, "--hy": rect.y, "--hw": rect.w, "--hh": rect.h })}
    >
      {children}
      <span className="tutorial-arrow" data-testid="tutorial-arrow" data-dir={arrowDir(rect)} aria-hidden="true" />
    </div>
  );
}

function MoveHint(): ReactElement {
  return (
    <Box rect={MOVE_RECT} target="move">
      <div className="tutorial-move" data-testid="tutorial-move">
        <span className="tutorial-move__title">{tt("loc.ui.tutorial.move.title")}</span>
        <span className="tutorial-move__keys">{tt("loc.ui.tutorial.move.keys")}</span>
        <span className="tutorial-move__mouse">{tt("loc.ui.tutorial.move.mouse")}</span>
      </div>
    </Box>
  );
}

function WorldMarker({ markerId, pos, project }: { readonly markerId: string; readonly pos: WorldPos; readonly project: MarkerProjector | undefined }): ReactElement | null {
  const at = project?.(pos) ?? null;
  const edge = at?.edge ?? null;
  return (
    <div className="tutorial-hl tutorial-hl--world" data-testid="tutorial-highlight" data-target={`world:${markerId}`}>
      {edge !== null ? (
        <span className="tutorial-edge" data-testid="tutorial-edge-pointer" role="img" aria-label={tt("loc.ui.tutorial.marker")} style={cssNumbers({ "--ex": edge.x, "--ey": edge.y, "--ea": edge.angleDeg })} />
      ) : at !== null ? (
        <span className="tutorial-marker" data-testid="tutorial-marker" role="img" aria-label={tt("loc.ui.tutorial.marker")} style={cssNumbers({ "--mx": at.x, "--my": at.y, "--mr": MARKER_RADIUS })}>
          <span className="tutorial-arrow" data-testid="tutorial-arrow" data-dir="down" aria-hidden="true" />
        </span>
      ) : null}
    </div>
  );
}

function Mark({ highlight, project }: { readonly highlight: TutorialHighlight; readonly project: MarkerProjector | undefined }): ReactElement | null {
  switch (highlight.kind) {
    case "move":
      return <MoveHint />;
    case "world":
      return <WorldMarker markerId={highlight.markerId} pos={highlight.pos} project={project} />;
    default:
      return <Box rect={highlightRect(highlight.element)} target={`hud:${highlight.element}`} />;
  }
}

const keyOf = (h: TutorialHighlight): string => (h.kind === "hud" ? `hud:${h.element}` : h.kind === "world" ? `world:${h.markerId}` : "move");

/** HUD 元素当前是否空着（没选中目标、没有掉落）：空着的不画高亮框（总指挥 2026-12-26）。 */
export type EmptyHud = (element: HudElement) => boolean;

const NEVER_EMPTY: EmptyHud = () => false;

export function TutorialMarks({ highlights, project, emptyHud = NEVER_EMPTY }: { readonly highlights: readonly TutorialHighlight[]; readonly project: MarkerProjector | undefined; readonly emptyHud?: EmptyHud }): ReactElement {
  return (
    <>
      {highlights.filter((h) => h.kind !== "hud" || !emptyHud(h.element)).map((h) => (
        <Mark key={keyOf(h)} highlight={h} project={project} />
      ))}
    </>
  );
}
