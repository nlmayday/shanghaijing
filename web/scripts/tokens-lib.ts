// 读取 tokens.css 的工具：解析基准 :root 块、解析 var() 引用、计算对比度。只给测试和检查脚本用。

export type TokenMap = ReadonlyMap<string, string>;

/** 取第一个顶层 `:root {}` 块（基准 844×390、默认主题）里的自定义属性。 */
export function parseBaseTokens(css: string): TokenMap {
  const text = css.replace(/\/\*[\s\S]*?\*\//gu, "");
  const start = text.search(/(^|\})\s*:root\s*(,[^{]*)?\{/u);
  if (start < 0) throw new Error("tokens.css 缺少 :root 块");
  const open = text.indexOf("{", start + 1);
  const close = text.indexOf("}", open);
  const body = text.slice(open + 1, close);
  const map = new Map<string, string>();
  for (const decl of body.split(";")) {
    const m = /^\s*(--[\w-]+)\s*:\s*([\s\S]+?)\s*$/u.exec(decl);
    if (m?.[1] && m[2]) map.set(m[1], m[2]);
  }
  return map;
}

/** 递归展开 var(--x)；遇到未定义或循环时抛错。 */
export function resolve(tokens: TokenMap, name: string, seen: ReadonlySet<string> = new Set()): string {
  if (seen.has(name)) throw new Error(`token 循环引用：${name}`);
  const raw = tokens.get(name);
  if (raw === undefined) throw new Error(`未定义的 token：${name}`);
  const next = new Set(seen).add(name);
  return raw.replace(/var\((--[\w-]+)\)/gu, (_m, ref: string) => resolve(tokens, ref, next));
}

/**
 * 基准像素值：tokens 里尺寸写成 `calc(N * var(--u))`（可再乘 `var(--font-scale)`），
 * 基准下 --u=1px、--font-scale=1，所以就是 N。纯 `Npx` 也接受。
 */
export function basePx(tokens: TokenMap, name: string): number {
  const raw = tokens.get(name);
  if (raw === undefined) throw new Error(`未定义的 token：${name}`);
  const scaled = /^calc\(\s*(-?[\d.]+)\s*\*\s*var\(--u\)(\s*\*\s*var\(--font-scale\))?\s*\)$/u.exec(raw);
  if (scaled?.[1]) return Number(scaled[1]);
  const px = /^(-?[\d.]+)px$/u.exec(raw);
  if (px?.[1]) return Number(px[1]);
  const ref = /^var\((--[\w-]+)\)$/u.exec(raw);
  if (ref?.[1]) return basePx(tokens, ref[1]);
  throw new Error(`${name} 不是基准尺寸写法：${raw}`);
}

export type Rgb = readonly [number, number, number];

export function parseHex(value: string): Rgb {
  const m = /^#([0-9a-f]{6})$/iu.exec(value.trim());
  if (!m?.[1]) throw new Error(`不是 #rrggbb 颜色：${value}`);
  const n = Number.parseInt(m[1], 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function channel(c: number): number {
  const s = c / 255;
  return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
}

export function luminance([r, g, b]: Rgb): number {
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b);
}

/** WCAG 2.x 对比度。 */
export function contrast(a: Rgb, b: Rgb): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number];
  return (hi + 0.05) / (lo + 0.05);
}
