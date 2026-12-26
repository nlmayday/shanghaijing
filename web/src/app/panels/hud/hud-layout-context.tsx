// 玩家改过的 HUD 布局（UI-SET-002）：Hud 外面包一层，Slot 从这里取每格的规格与缩放；不包时就是默认布局。
import { createContext, useMemo, type ReactElement, type ReactNode } from "react";
import { HUD_LAYOUT, type HudRect } from "./hud-layout";
import { EDIT_BLOCKS, editRects, type HudLayoutEdits } from "./layout-edit";

export interface HudLayoutValue {
  readonly rects: ReadonlyMap<string, HudRect>;
  readonly scale: ReadonlyMap<string, number>;
}

const fromEdits = (edits: HudLayoutEdits): HudLayoutValue => ({
  rects: new Map(editRects(edits).map((r) => [r.id, r] as const)),
  scale: new Map(EDIT_BLOCKS.flatMap((b) => b.members.map((id) => [id, edits[b.id]?.scale ?? 1] as const))),
});

export const HudLayoutContext = createContext<HudLayoutValue>({ rects: new Map(HUD_LAYOUT.map((r) => [r.id, r] as const)), scale: new Map() });

export function HudLayoutProvider({ edits, children }: { readonly edits: HudLayoutEdits; readonly children: ReactNode }): ReactElement {
  const value = useMemo(() => fromEdits(edits), [edits]);
  return <HudLayoutContext.Provider value={value}>{children}</HudLayoutContext.Provider>;
}
