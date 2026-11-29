// 首屏包体分析：对首屏入口脚本按源码模块归因，列出各模块的原始与 gzip 估计大小。
// 用法：node scripts/analyze-first-screen.ts（在临时目录带 sourcemap 构建，不改动 dist）。
import { mkdtempSync, readFileSync, readdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { gzipSync } from "node:zlib";
import { build } from "vite";

interface SourceMap {
  readonly sources: readonly string[];
  readonly mappings: string;
}

const B64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

function decodeVlq(segment: string): number[] {
  const out: number[] = [];
  let shift = 0;
  let value = 0;
  for (const ch of segment) {
    const digit = B64.indexOf(ch);
    value += (digit & 31) << shift;
    if ((digit & 32) !== 0) {
      shift += 5;
    } else {
      out.push((value & 1) === 1 ? -(value >> 1) : value >> 1);
      value = 0;
      shift = 0;
    }
  }
  return out;
}

/** 把生成代码按映射段归到源文件。 */
function attribute(code: string, map: SourceMap): Map<string, string> {
  const lines = code.split("\n");
  const owners = new Map<string, string[]>();
  let srcIdx = 0;
  const mapLines = map.mappings.split(";");
  lines.forEach((line, i) => {
    let col = 0;
    const marks: Array<{ col: number; src: number }> = [];
    for (const s of (mapLines[i] ?? "").split(",").filter((x) => x.length > 0)) {
      const f = decodeVlq(s);
      col += f[0] ?? 0;
      if (f.length >= 4) {
        srcIdx += f[1] ?? 0;
        marks.push({ col, src: srcIdx });
      }
    }
    marks.forEach((m, k) => {
      const end = marks[k + 1]?.col ?? line.length;
      const name = map.sources[m.src] ?? "?";
      const arr = owners.get(name) ?? [];
      arr.push(line.slice(m.col, end));
      owners.set(name, arr);
    });
  });
  return new Map([...owners].map(([k, v]) => [k, v.join("\n")]));
}

function label(source: string): string {
  const m = /node_modules\/(?:\.pnpm\/[^/]+\/node_modules\/)?((?:@[^/]+\/)?[^/]+)/u.exec(source);
  return m?.[1] !== undefined ? `pkg:${m[1]}` : source.replace(/^(\.\.\/)+/u, "");
}

async function main(): Promise<void> {
  const out = mkdtempSync(join(tmpdir(), "shj-analyze-"));
  try {
    await build({ logLevel: "silent", build: { outDir: out, sourcemap: true, emptyOutDir: true } });
    const dir = join(out, "assets");
    for (const f of readdirSync(dir).filter((n) => /^index-.*\.js$/u.test(n))) {
      const code = readFileSync(join(dir, f), "utf8");
      const map = JSON.parse(readFileSync(join(dir, `${f}.map`), "utf8")) as SourceMap;
      const rows = new Map<string, string>();
      for (const [src, text] of attribute(code, map)) {
        const k = label(src);
        rows.set(k, (rows.get(k) ?? "") + text);
      }
      const list = [...rows].map(([k, v]) => ({ k, raw: Buffer.byteLength(v), gz: gzipSync(v).length }));
      list.sort((a, b) => b.gz - a.gz);
      console.log(`${f}: raw ${Buffer.byteLength(code)} B, gzip ${gzipSync(code).length} B`);
      for (const r of list.slice(0, 45)) console.log(`${String(r.gz).padStart(7)} gz ${String(r.raw).padStart(8)} raw  ${r.k}`);
    }
  } finally {
    rmSync(out, { recursive: true, force: true });
  }
}

await main();
