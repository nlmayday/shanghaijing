// 构建插件：写出 dist/budget-manifest.json，供 check-budget.ts 按 gzip 大小检查预算。
import { relative } from "node:path";
import { gzipSync } from "node:zlib";
import type { Plugin } from "vite";
import type { BuildManifest, ManifestChunk } from "./check-budget.ts";

export const BUDGET_MANIFEST_FILE = "budget-manifest.json";

export function budgetManifest(root: string): Plugin {
  const rel = (id: string): string => relative(root, id.replace(/^\0/u, "")).split("\\").join("/");
  return {
    name: "shj-budget-manifest",
    apply: "build",
    generateBundle(_options, bundle) {
      const chunks: ManifestChunk[] = [];
      for (const item of Object.values(bundle)) {
        if (item.type !== "chunk") continue;
        chunks.push({
          fileName: item.fileName,
          isEntry: item.isEntry,
          isDynamicEntry: item.isDynamicEntry,
          facade: item.facadeModuleId ? rel(item.facadeModuleId) : null,
          imports: item.imports,
          dynamicImports: item.dynamicImports,
          modules: Object.keys(item.modules).map(rel),
          gzipBytes: gzipSync(item.code, { level: 9 }).length,
        });
      }
      chunks.sort((a, b) => a.fileName.localeCompare(b.fileName));
      const manifest: BuildManifest = { version: 1, chunks };
      this.emitFile({ type: "asset", fileName: BUDGET_MANIFEST_FILE, source: JSON.stringify(manifest, null, 2) });
    },
  };
}
