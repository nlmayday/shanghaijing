// 结果显示：按 protojson 字段名的单位后缀把整数换成人读的单位（proto/shj/v1/README.md“数值与单位”）。
// 只做单位换算，不做任何计算；数字全部来自接口响应。
import type { JsonObject, JsonValue } from "@bufbuild/protobuf";
import { TEXT } from "../i18n/zh";
import { fromUnit, type Unit } from "./units";

const SUFFIXES: readonly (readonly [string, Unit, string])[] = [
  ["Bps", "percent", "%"],
  ["Fp", "ratio", "×"],
  ["Ms", "seconds", " s"],
  ["Micro", "micro", ""],
];

const INTEGER = /^-?\d+$/;

/** 显示一个字段值：整数按后缀换单位，其余原样。 */
export function formatValue(key: string, value: JsonValue): string {
  if (value === null) return "—";
  if (key === "staticEstimateUnavailable" && value === true) return TEXT.noStaticEstimate;
  if (typeof value === "boolean") return value ? "✓" : "✗";
  if (typeof value === "object") return JSON.stringify(value);
  const text = String(value);
  if (!INTEGER.test(text)) return text;
  if (text === "-1" && key.endsWith("Ms")) return TEXT.notReached; // 毕业周期：仿真上限内未达成
  for (const [suffix, unit, sign] of SUFFIXES) {
    if (key.endsWith(suffix)) return fromUnit(text, unit) + sign;
  }
  return text;
}

/** 复制用文本：快照身份、种子、输入、输出。 */
export function copyText(request: JsonObject, response: JsonObject): string {
  const meta = (typeof response.meta === "object" && response.meta !== null && !Array.isArray(response.meta) ? response.meta : {}) as JsonObject;
  const lines = [
    `config_version=${String(meta.configVersion ?? "")}`,
    `config_hash=${String(meta.configHash ?? "")}`,
    `formula_version=${String(meta.formulaVersion ?? "")}`,
    `seed=${String(meta.seed ?? "")}`,
    `rng_version=${String(meta.rngVersion ?? "")}`,
    `request=${JSON.stringify(request)}`,
    `response=${JSON.stringify(response)}`,
  ];
  return lines.join("\n");
}
