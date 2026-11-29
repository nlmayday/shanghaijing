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
    // 登录前必下的代码不带 protobuf 运行时（DEC-2026-118①）：生成代码只许 import type，
    // 编解码走 src/protocol 的手写 JSON。运行时随世界模块懒加载。
    files: ["src/app/account/**", "src/app/panels/roster/**", "src/state/account/**", "src/protocol/**", "src/i18n/**"],
    ignores: ["src/**/*.test.{ts,tsx}", "src/**/test-helpers.ts", "src/protocol/testing/**"],
    rules: {
      "@typescript-eslint/no-restricted-imports": [
        "error",
        {
          paths: [{ name: "@bufbuild/protobuf", allowTypeImports: true, message: "登录前分包不带 protobuf 运行时（DEC-2026-118①）" }],
          patterns: [{ group: ["**/gen/shj/**"], allowTypeImports: true, message: "生成代码只许 import type；常量用 src/protocol/enums.ts" }],
        },
      ],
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
