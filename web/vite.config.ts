import react from "@vitejs/plugin-react";
import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";
import { budgetManifest } from "./scripts/budget-plugin.ts";
import { devPagesFor } from "./scripts/dev-pages.ts";
import { rangeEntryFor } from "./scripts/range-entry.ts";
import { bakedMaps } from "./scripts/maps-plugin.ts";
import { stripJsonNotesPlugin } from "./scripts/strip-json-notes.ts";

const root = fileURLToPath(new URL(".", import.meta.url));

// 构建时记下资源包的构建标识；运行时清单与它不一致就提示刷新（P0-C06）。清单还没有 build 字段时为 null。
function assetBuild(): string | null {
  const file = fileURLToPath(new URL("public/packs/manifest.json", import.meta.url));
  if (!existsSync(file)) return null;
  const parsed = JSON.parse(readFileSync(file, "utf8")) as { build?: unknown };
  return typeof parsed.build === "string" ? parsed.build : null;
}

// 客户端版本号取自 package.json 的 version，构建时注入（登录页右下角显示）。
function packageVersion(): string {
  const parsed = JSON.parse(readFileSync(fileURLToPath(new URL("package.json", import.meta.url)), "utf8")) as { version?: unknown };
  return typeof parsed.version === "string" ? parsed.version : "0.0.0";
}

// 开发页开关见 scripts/dev-pages.ts：开发机部署构建带，正式发布构建不带。
export default defineConfig(({ mode }) => ({
  root,
  plugins: [stripJsonNotesPlugin(), react(), budgetManifest(root), bakedMaps(root)],
  base: "./",
  define: {
    __SHJ_DEV_PAGES__: JSON.stringify(devPagesFor(mode)),
    // 本机试验场入口：只在 make range 的开发服务里（scripts/range-entry.ts）。
    __SHJ_RANGE__: JSON.stringify(rangeEntryFor(mode, process.env["VITE_SHJ_RANGE"])),
    __SHJ_VERSION__: JSON.stringify(packageVersion()),
    __SHJ_ASSET_BUILD__: JSON.stringify(assetBuild()),
  },
  build: {
    target: "es2022",
    sourcemap: false,
    modulePreload: { polyfill: false },
  },
  test: {
    environment: "node",
    setupFiles: ["src/test-setup/copy.ts"],
    include: ["src/**/*.test.{ts,tsx}", "scripts/**/*.test.ts"],
    coverage: {
      provider: "v8",
      include: ["src/**/*.{ts,tsx}"],
      exclude: ["src/**/*.test.{ts,tsx}", "src/gen/**", "src/main.tsx"],
      reporter: ["text-summary", "html"],
    },
  },
}));
