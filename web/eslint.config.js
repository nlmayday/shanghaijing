import reactHooks from "eslint-plugin-react-hooks";
import tseslint from "typescript-eslint";
import shj from "./scripts/eslint-rules/index.js";

// 检查规则见 AGENTS.md §6、§7。lint-fixtures/ 是故意写错的夹具，平时忽略，由 scripts/lint-rules.test.ts 单独检查。
export default tseslint.config(
  { ignores: ["dist/**", "coverage/**", "src/gen/**", "lint-fixtures/**"] },
  ...tseslint.configs.recommended,
  {
    files: ["**/*.{ts,tsx}"],
    plugins: { "react-hooks": reactHooks },
    rules: {
      ...reactHooks.configs.recommended.rules,
      "@typescript-eslint/no-explicit-any": "error",
      "@typescript-eslint/consistent-type-imports": "error",
      "no-console": ["error", { allow: ["warn", "error"] }],
    },
  },
  {
    // 玩家包里的代码与夹具：文案、资源路径、样式值三条规则。
    files: ["src/**/*.{ts,tsx}", "lint-fixtures/**/*.{ts,tsx}"],
    ignores: ["src/**/*.test.{ts,tsx}"],
    plugins: { shj },
    rules: {
      "shj/no-cjk-literal": "error",
      "shj/no-asset-path": "error",
      "shj/no-raw-style-value": "error",
    },
  },
  {
    // 文案表本身可以写中文。
    files: ["src/i18n/locales/**"],
    rules: { "shj/no-cjk-literal": "off" },
  },
  {
    // 资源层是唯一知道文件位置的地方（读清单、拼地址）。
    files: ["src/assets/**"],
    rules: { "shj/no-asset-path": "off" },
  },
  {
    files: ["scripts/**/*.{ts,js}"],
    rules: { "no-console": "off" },
  },
);
