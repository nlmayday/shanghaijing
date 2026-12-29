// 空装备格的部位线描剪影（UI 逐屏第 10 条，总指挥 2026-12-30）：内联 SVG，线色取样式（tokens），不用图片。
import type { ReactElement } from "react";
import type { EquipSlot } from "./character-model";

/** 每个部位的线条（viewBox 24×24）。 */
const LINES: Readonly<Record<EquipSlot, string>> = {
  // 剑：剑身、护手、剑柄
  weapon: "M17 3l4 0l0 4l-9 9l-4-4zM6 14l4 4M5 19l2-2M4 20l1 1",
  // 道袍：领口、宽袖、下摆
  robe: "M9 3l3 3l3-3l5 3l-2 5l-2-1v11H8V10l-2 1l-2-5zM12 6v15",
  // 头冠：冠身、三峰、冠簪
  crown: "M5 17h14M6 17l-1-8l4 3l3-6l3 6l4-3l-1 8M3 14h3M18 14h3",
  // 护腕：筒身与两道箍
  bracer: "M7 5h10l-1 14H8zM7.5 9h9M8 15h8",
  // 靴子：靴筒、靴底
  boots: "M8 3h5v10l6 3v4H6l2-7zM6 20h13",
  // 项链：链圈与坠子
  necklace: "M5 4c0 7 3 10 7 10s7-3 7-10M12 14v2M10 18a2 2 0 1 0 4 0a2 2 0 1 0-4 0",
  // 戒指：环与宝石
  ring: "M7 14a5 5 0 1 0 10 0a5 5 0 1 0-10 0M10 8l2-3l2 3z",
  // 玉佩：圆环与穗
  pendant: "M12 3v3M7 11a5 5 0 1 0 10 0a5 5 0 1 0-10 0M10 11a2 2 0 1 0 4 0a2 2 0 1 0-4 0M12 16v5M10 21h4",
};

export function SlotSilhouette({ slot }: { readonly slot: EquipSlot }): ReactElement {
  return (
    <svg className="char__silhouette" data-silhouette={slot} viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <path d={LINES[slot]} />
    </svg>
  );
}
