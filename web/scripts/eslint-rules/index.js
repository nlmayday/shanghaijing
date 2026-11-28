// 本仓库的客户端检查规则（AGENTS.md §6、§7）。只给 ESLint 用，不进构建。

// 中日韩文字与全角标点。文案只能写在文案表里。
const CJK = /[　-〿㐀-䶿一-鿿豈-﫿＀-￯]/u;

// 资源文件扩展名。资源只能按 ID 从资源清单取，代码里不出现文件路径。
const ASSET_FILE = /\.(png|jpe?g|webp|gif|svg|avif|ktx2|basis|atlas|ogg|mp3|wav|m4a|ttf|otf|woff2?)(\?[^"'`]*)?$/iu;
const ASSET_DIR = /^\/?(packs|assets|art)\//u;

// 样式字面量：十六进制色、颜色函数、带 px 的长度。
const RAW_COLOR = /#[0-9a-f]{3,8}\b|\b(rgba?|hsla?|hwb|lab|lch|oklab|oklch)\s*\(/iu;
const RAW_PX = /(^|[^\w-])-?\d*\.?\d+px\b/u;

// React 内联样式里允许写数字的无单位属性。
const UNITLESS = new Set([
  "opacity",
  "zIndex",
  "flex",
  "flexGrow",
  "flexShrink",
  "order",
  "fontWeight",
  "lineHeight",
  "aspectRatio",
]);

function stringOf(node) {
  if (node.type === "Literal" && typeof node.value === "string") return node.value;
  if (node.type === "TemplateElement") return node.value.cooked ?? node.value.raw;
  if (node.type === "JSXText") return node.value;
  return null;
}

const noCjkLiteral = {
  meta: {
    type: "problem",
    docs: { description: "组件与逻辑代码里不写中文字面量，文案走文案表" },
    messages: { cjk: "中文文案请放进 src/i18n 的文案表，用键取用" },
    schema: [],
  },
  create(context) {
    const check = (node) => {
      const text = stringOf(node);
      if (text !== null && CJK.test(text)) context.report({ node, messageId: "cjk" });
    };
    return { Literal: check, TemplateElement: check, JSXText: check };
  },
};

const noAssetPath = {
  meta: {
    type: "problem",
    docs: { description: "代码里不写资源文件路径，资源按 ID 从清单加载" },
    messages: { path: "资源请按资源 ID 通过 src/assets 加载，不写文件路径" },
    schema: [],
  },
  create(context) {
    const check = (node) => {
      const text = stringOf(node);
      if (text === null) return;
      const trimmed = text.trim();
      if (ASSET_FILE.test(trimmed) || ASSET_DIR.test(trimmed)) context.report({ node, messageId: "path" });
    };
    return { Literal: check, TemplateElement: check };
  },
};

function isStyleObject(node) {
  // <x style={{ ... }}>
  const container = node.parent;
  if (!container || container.type !== "JSXExpressionContainer") return false;
  const attr = container.parent;
  return attr?.type === "JSXAttribute" && attr.name?.name === "style";
}

const noRawStyleValue = {
  meta: {
    type: "problem",
    docs: { description: "样式值只用 tokens.css 的变量，不写裸色值和裸像素值" },
    messages: {
      color: "颜色请用 tokens.css 里的变量",
      length: "尺寸请用 tokens.css 里的变量",
    },
    schema: [],
  },
  create(context) {
    const checkString = (node) => {
      const text = stringOf(node);
      if (text === null) return;
      if (RAW_COLOR.test(text)) context.report({ node, messageId: "color" });
      else if (RAW_PX.test(text)) context.report({ node, messageId: "length" });
    };
    return {
      Literal: checkString,
      TemplateElement: checkString,
      ObjectExpression(node) {
        if (!isStyleObject(node)) return;
        for (const prop of node.properties) {
          if (prop.type !== "Property" || prop.value.type !== "Literal") continue;
          if (typeof prop.value.value !== "number" || prop.value.value === 0) continue;
          const key = prop.key.type === "Identifier" ? prop.key.name : String(prop.key.value);
          if (!UNITLESS.has(key)) context.report({ node: prop.value, messageId: "length" });
        }
      },
    };
  },
};

export default {
  meta: { name: "eslint-plugin-shj" },
  rules: {
    "no-cjk-literal": noCjkLiteral,
    "no-asset-path": noAssetPath,
    "no-raw-style-value": noRawStyleValue,
  },
};
