import type { ReactNode } from "react";

/** 品阶 ID，取 item/qualities 的 id（DEC-2026-072）。 */
export type QualityId = "fan" | "ling" | "bao" | "xian" | "shen";

/**
 * 展示类控件的五种状态（AGENTS.md §7、04_ux/02 §7）。禁用必须带原因，错误必须带原因文字。
 * 服务器按钮另用 idle/pending/success/error/disabled（04_ux/01 §5），见 Button。
 */
export type ViewState =
  | { readonly view: "loading" }
  | { readonly view: "empty"; readonly emptyText: string; readonly nextStep?: ReactNode }
  | { readonly view: "ready" }
  | { readonly view: "error"; readonly errorText: string; readonly onRetry?: () => void }
  | { readonly view: "disabled"; readonly disabledReason: string };

export type ViewKind = ViewState["view"];

/** 物品大类（占位字用）：装备、兽魂、材料、消耗品。 */
export type ItemGlyphCategory = "equipment" | "soul" | "material" | "consumable";
