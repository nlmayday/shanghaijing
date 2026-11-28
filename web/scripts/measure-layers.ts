// 分层体积：把某一层的入口单独打包，报告 gzip 后大小（例如网络层在被世界模块引用前就能看到它多大）。
// 用法：node scripts/measure-layers.ts [--config 路径]；层登记在 budget.config.json 的 layers。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { gzipSync } from "node:zlib";
import { build, type Rollup } from "vite";

export interface LayerConfig {
  readonly id: string;
  readonly entry: string;
  readonly limitGzipBytes: number | null;
}

export interface LayerSize {
  readonly id: string;
  readonly gzipBytes: number;
  readonly limitGzipBytes: number | null;
}

const webRoot = fileURLToPath(new URL("..", import.meta.url));

export async function measureLayer(layer: LayerConfig): Promise<LayerSize> {
  const out = (await build({
    root: webRoot,
    configFile: false,
    logLevel: "silent",
    build: {
      write: false,
      target: "es2022",
      modulePreload: false,
      rollupOptions: { input: layer.entry, preserveEntrySignatures: "strict" },
    },
  })) as Rollup.RollupOutput | Rollup.RollupOutput[];
  const outputs = Array.isArray(out) ? out : [out];
  const code = outputs
    .flatMap((o) => o.output)
    .filter((c): c is Rollup.OutputChunk => c.type === "chunk")
    .map((c) => c.code)
    .join("\n");
  return { id: layer.id, gzipBytes: gzipSync(code, { level: 9 }).length, limitGzipBytes: layer.limitGzipBytes };
}

async function main(): Promise<void> {
  const i = process.argv.indexOf("--config");
  const configPath = i >= 0 && process.argv[i + 1] ? process.argv[i + 1] : fileURLToPath(new URL("../budget.config.json", import.meta.url));
  const config = JSON.parse(readFileSync(configPath as string, "utf8")) as { layers?: LayerConfig[] };
  let failed = false;
  console.log("分层体积（单独打包，gzip 后）：");
  for (const layer of config.layers ?? []) {
    const size = await measureLayer(layer);
    const kb = (n: number): string => (n / 1024).toFixed(1);
    const limit = size.limitGzipBytes === null ? "不计预算" : `上限 ${kb(size.limitGzipBytes)} KB`;
    console.log(`${layer.id.padEnd(12)} ${kb(size.gzipBytes).padStart(7)} KB  ${limit}  ${layer.entry}`);
    if (size.limitGzipBytes !== null && size.gzipBytes > size.limitGzipBytes) {
      console.error(`分层体积超出预算：${layer.id}`);
      failed = true;
    }
  }
  if (failed) process.exit(1);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) await main();
