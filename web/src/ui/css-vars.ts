import type { CSSProperties } from "react";

/** 只允许给样式传 tokens 变量引用（例如 "var(--q-bao)"），不传裸值。 */
export type CssVarRef = `var(--${string})`;
export type CssVars = CSSProperties & { readonly [k: `--${string}`]: CssVarRef | string };

export function cssVars(vars: Readonly<Record<`--${string}`, CssVarRef>>): CssVars {
  return vars as CssVars;
}

/** 运行时算出的像素数（例如摇杆位置）作为无单位数传给样式，样式里乘 var(--px) 换成长度。 */
export function cssNumbers(vars: Readonly<Record<`--${string}`, number>>): CssVars {
  return Object.fromEntries(Object.entries(vars).map(([k, v]) => [k, String(v)])) as CssVars;
}
