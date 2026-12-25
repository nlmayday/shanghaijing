import type { ReactElement } from "react";

// 状态图标还没画好时（占位格），在格子上叠状态名的末字（沉默→默、缴械→械，总指挥 2026-12-25），不只是空格子。
// 字一直渲染，由 CSS 只在图标是占位（.ui-icon--fallback）时显示；图到了自动让位。
export function StatusGlyph({ name }: { readonly name: string }): ReactElement {
  return (
    <span className="hud-glyph" aria-hidden="true">
      {[...name].at(-1) ?? ""}
    </span>
  );
}
