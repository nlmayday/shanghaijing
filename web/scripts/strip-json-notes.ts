// 打包时去掉配置 JSON 的说明字段（世界分包预算，总指挥 2026-12-25）。
// 说明字段是写给人看的：键名为 note，或以 Note / _note 结尾。代码不读它们（strip-json-notes.test.ts 与
// 文案、预算检查兜底），去掉后配置 JSON 在分包里约小三分之二。只处理 src 下被导入的 .json，见 vite.config.ts。
import type { Plugin } from "vite";

export function isNoteKey(key: string): boolean {
  return key === "note" || /[a-z0-9]Note$/u.test(key) || key.endsWith("_note");
}

function strip(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(strip);
  if (value !== null && typeof value === "object") {
    return Object.fromEntries(Object.entries(value).filter(([k]) => !isNoteKey(k)).map(([k, v]) => [k, strip(v)]));
  }
  return value;
}

export function stripJsonNotes(source: string): string {
  return JSON.stringify(strip(JSON.parse(source) as unknown));
}

/** vite 插件：在内置 JSON 插件之前把 src 下 .json 的说明字段去掉。 */
export function stripJsonNotesPlugin(): Plugin {
  return {
    name: "shj-strip-json-notes",
    enforce: "pre",
    transform(code, id) {
      if (!id.endsWith(".json") || !id.includes("/src/")) return null;
      return { code: stripJsonNotes(code), map: null };
    },
  };
}
