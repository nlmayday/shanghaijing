// 样式检查：除 tokens.css 外，样式表里不写裸色值和裸像素值（AGENTS.md §7）。
// 用法：node scripts/check-styles.ts [目录...]，默认检查 src。
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";

export interface StyleProblem {
  readonly file: string;
  readonly line: number;
  readonly kind: "color" | "length";
  readonly text: string;
}

const HEX = /#[0-9a-f]{3,8}\b/iu;
const COLOR_FN = /\b(rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\s*\(/iu;
const PX = /(^|[^\w-])-?\d*\.?\d+px\b/u;
const NAMED = new Set(
  (
    "aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue blueviolet brown " +
    "burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan darkblue darkcyan " +
    "darkgoldenrod darkgray darkgreen darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid " +
    "darkred darksalmon darkseagreen darkslateblue darkslategray darkslategrey darkturquoise darkviolet " +
    "deeppink deepskyblue dimgray dimgrey dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro " +
    "ghostwhite gold goldenrod gray green greenyellow grey honeydew hotpink indianred indigo ivory khaki " +
    "lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan lightgoldenrodyellow " +
    "lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen lightskyblue lightslategray " +
    "lightslategrey lightsteelblue lightyellow lime limegreen linen magenta maroon mediumaquamarine " +
    "mediumblue mediumorchid mediumpurple mediumseagreen mediumslateblue mediumspringgreen mediumturquoise " +
    "mediumvioletred midnightblue mintcream mistyrose moccasin navajowhite navy oldlace olive olivedrab " +
    "orange orangered orchid palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru " +
    "pink plum powderblue purple rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown " +
    "seagreen seashell sienna silver skyblue slateblue slategray slategrey snow springgreen steelblue tan " +
    "teal thistle tomato turquoise violet wheat white whitesmoke yellow yellowgreen"
  ).split(" "),
);

// 只有 tokens 文件可以定义原始值。
export function isTokenFile(file: string): boolean {
  return /(^|\/)tokens(\.[\w-]+)?\.css$/u.test(file);
}

function hasNamedColor(value: string): boolean {
  const withoutVars = value.replace(/var\([^)]*\)/gu, " ");
  return withoutVars
    .toLowerCase()
    .split(/[^a-z-]+/u)
    .some((word) => NAMED.has(word));
}

function classify(value: string): StyleProblem["kind"] | null {
  if (HEX.test(value) || COLOR_FN.test(value) || hasNamedColor(value)) return "color";
  if (PX.test(value)) return "length";
  return null;
}

export function checkCss(file: string, source: string): StyleProblem[] {
  if (isTokenFile(file)) return [];
  const text = source.replace(/\/\*[\s\S]*?\*\//gu, (c) => c.replace(/[^\n]/gu, " "));
  const problems: StyleProblem[] = [];
  let start = 0;
  for (let i = 0; i <= text.length; i += 1) {
    const ch = text[i];
    if (ch !== "{" && ch !== "}" && ch !== ";" && i !== text.length) continue;
    const segment = text.slice(start, i);
    // 紧跟 “{” 的段是选择器或 @规则前导（例如媒体查询），不是声明。
    if (ch !== "{") {
      const colon = segment.indexOf(":");
      if (colon > 0) {
        const value = segment.slice(colon + 1);
        const kind = classify(value);
        if (kind !== null) {
          const lead = segment.length - segment.trimStart().length;
          const line = text.slice(0, start + lead).split("\n").length;
          problems.push({ file, line, kind, text: segment.trim() });
        }
      }
    }
    start = i + 1;
  }
  return problems;
}

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) return walk(full);
    return full.endsWith(".css") ? [full] : [];
  });
}

function main(): void {
  const root = fileURLToPath(new URL("..", import.meta.url));
  const dirs = process.argv.slice(2);
  const targets = (dirs.length > 0 ? dirs : ["src"]).map((d) => join(root, d));
  const problems = targets
    .flatMap(walk)
    .flatMap((file) => checkCss(relative(root, file), readFileSync(file, "utf8")));
  for (const p of problems) {
    const what = p.kind === "color" ? "裸色值" : "裸像素值";
    console.error(`${p.file}:${p.line} ${what}，请改用 tokens.css 的变量：${p.text}`);
  }
  if (problems.length > 0) process.exit(1);
  console.log(`样式检查通过（${targets.length} 个目录）`);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) main();
