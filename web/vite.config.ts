import react from "@vitejs/plugin-react";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";
import { budgetManifest } from "./scripts/budget-plugin.ts";

const root = fileURLToPath(new URL(".", import.meta.url));

// 开发页（样张页、世界原型调试项）只在非 production 模式的构建里出现：
// `vite` 开发服务器与 `vite build --mode devhost`（部署到开发机）带开发页，`vite build` 不带。
export default defineConfig(({ mode }) => ({
  root,
  plugins: [react(), budgetManifest(root)],
  base: "./",
  define: {
    __SHJ_DEV_PAGES__: JSON.stringify(mode !== "production"),
  },
  build: {
    target: "es2022",
    sourcemap: false,
    modulePreload: { polyfill: false },
  },
  test: {
    environment: "node",
    include: ["src/**/*.test.{ts,tsx}", "scripts/**/*.test.ts"],
    coverage: {
      provider: "v8",
      include: ["src/**/*.{ts,tsx}"],
      exclude: ["src/**/*.test.{ts,tsx}", "src/gen/**", "src/main.tsx"],
      reporter: ["text-summary", "html"],
    },
  },
}));
