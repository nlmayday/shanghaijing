import type { CSSProperties } from "react";

/** 只允许给样式传 tokens 变量引用（例如 "var(--q-bao)"），不传裸值。 */
export type CssVarRef = `var(--${string})`;
export type CssVars = CSSProperties & { readonly [k: `--${string}`]: CssVarRef | string };

export function cssVars(vars: Readonly<Record<`--${string}`, CssVarRef>>): CssVars {
  return vars as CssVars;
}
