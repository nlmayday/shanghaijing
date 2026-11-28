// 表单编码：把页面上的文本输入按字段规格换算单位，组装成 P0-S06 请求消息的 protojson。
// 组装结果再经生成代码的 fromJson/toJson 过一遍，字段名或类型写错会在这里报错。
import { fromJson, toJson, type DescMessage, type JsonObject, type JsonValue } from "@bufbuild/protobuf";
import { toUnit, UnitError, type Unit } from "./units";

export type FieldKind =
  | Unit
  | "hours"
  | "text"
  | "bool"
  | "enum"
  | "textList"
  | "secondsList"
  | "recoveryEvents"
  | "affixList"
  | "attrSources"
  | "soulParents";

export interface FieldSpec {
  /** protojson 字段路径（lowerCamelCase，用 . 分隔）。 */
  readonly path: string;
  readonly kind: FieldKind;
  /** enum 的可选值（协议枚举名或配置枚举值）；为空时自由输入。 */
  readonly options?: readonly string[];
}

export interface FormSpec {
  readonly request: DescMessage;
  readonly fields: readonly FieldSpec[];
}

export type FormValues = Readonly<Record<string, string>>;

export interface CalcCtxInput {
  readonly seed: string;
  readonly overrides: readonly { readonly key: string; readonly value: string }[];
}

export class FormError extends Error {
  constructor(
    readonly path: string,
    readonly input: string,
  ) {
    super(`${path}: ${input}`);
  }
}

const SECONDS_PER_HOUR = 3600n;

function split(raw: string, sep: RegExp): string[] {
  return raw
    .split(sep)
    .map((s) => s.trim())
    .filter((s) => s !== "");
}

/** 属性值：带 % 的按百分比换成万分比，否则是整数。 */
function statValue(text: string): string {
  return text.endsWith("%") ? toUnit(text.slice(0, -1), "percent") : toUnit(text, "int");
}

const LAYERS: Readonly<Record<string, string>> = {
  P: "ATTRIBUTE_LAYER_PERMANENT",
  C: "ATTRIBUTE_LAYER_COMBAT",
};

function convertList(kind: FieldKind, raw: string): JsonValue {
  switch (kind) {
    case "textList":
      return split(raw, /[,，\s]+/);
    case "secondsList":
      return split(raw, /[,，\s]+/).map((s) => toUnit(s, "seconds"));
    case "recoveryEvents": // 「秒@最大生命百分比」，如 0@20, 1@15
      return split(raw, /[,，;；]+/).map((item) => {
        const [sec = "", pct = ""] = item.split("@").map((s) => s.trim());
        return { offsetMs: toUnit(sec, "seconds"), kind: "RECOVERY_KIND_HEAL", amountMaxHpBps: toUnit(pct, "percent") };
      });
    case "affixList": // 「词条ID:档位」
      return split(raw, /[,，;；\s]+/).map((item) => {
        const [affixId = "", tier = ""] = item.split(":");
        if (!affixId) throw new UnitError(item);
        return { affixId, tier: toUnit(tier, "int") };
      });
    case "attrSources": // 「属性ID 层(P/C) 值」，多条用 ; 分隔，如 CRIT_CHANCE P 58%; CRIT_CHANCE C 25%
      return split(raw, /[;；]+/).map((item, i) => {
        const [statId = "", layer = "", value = ""] = split(item, /\s+/);
        const l = LAYERS[layer.toUpperCase()];
        if (!statId || !l) throw new UnitError(item);
        return { sourceId: `workbench-${i + 1}`, group: "workbench", statId, kind: "ATTRIBUTE_VALUE_KIND_FLAT", layer: l, rawValue: statValue(value) };
      });
    case "soulParents": // 「物种:品阶:资质:兽魂境界:来源」，多条用 ; 分隔
      return { parents: split(raw, /[;；]+/).map((item) => {
        const [speciesId = "", qualityId = "", apt = "", soulRealmId = "", sourceType = ""] = item.split(":").map((s) => s.trim());
        return { speciesId, qualityId, aptitudeMicro: toUnit(apt, "micro"), soulRealmId, sourceType };
      }) };
  }
  throw new UnitError(raw);
}

function convert(kind: FieldKind, raw: string): JsonValue {
  switch (kind) {
    case "text":
    case "enum":
      return raw;
    case "bool":
      return raw === "true";
    case "hours":
      return (BigInt(toUnit(raw, "seconds")) * SECONDS_PER_HOUR).toString();
    case "int":
    case "percent":
    case "ratio":
    case "seconds":
    case "micro":
      return toUnit(raw, kind);
  }
  return convertList(kind, raw);
}

function setPath(obj: JsonObject, path: string, value: JsonValue): void {
  const keys = path.split(".");
  let cur: JsonObject = obj;
  keys.slice(0, -1).forEach((k) => {
    const next = cur[k];
    if (next === undefined || next === null || typeof next !== "object" || Array.isArray(next)) {
      const fresh: JsonObject = {};
      cur[k] = fresh;
      cur = fresh;
    } else {
      cur = next;
    }
  });
  const last = keys[keys.length - 1];
  if (last !== undefined) cur[last] = value;
}

function hasCtx(desc: DescMessage): boolean {
  return desc.fields.some((f) => f.localName === "ctx");
}

/** 把表单编码成请求的 protojson。空输入的字段不出现；非法输入抛 FormError。 */
export function encodeForm(spec: FormSpec, values: FormValues, ctx?: CalcCtxInput): JsonObject {
  const obj: JsonObject = {};
  for (const f of spec.fields) {
    const raw = (values[f.path] ?? "").trim();
    if (raw === "" || (f.kind === "bool" && raw !== "true")) continue;
    try {
      setPath(obj, f.path, convert(f.kind, raw));
    } catch (e) {
      if (e instanceof UnitError) throw new FormError(f.path, raw);
      throw e;
    }
  }
  if (ctx && hasCtx(spec.request)) {
    const c: JsonObject = {};
    if (ctx.seed.trim() !== "") c.seed = toUnit(ctx.seed, "int");
    const ovs = ctx.overrides.filter((o) => o.key.trim() !== "");
    if (ovs.length > 0) c.overrides = ovs.map((o) => ({ key: o.key.trim(), value: o.value.trim() }));
    obj.ctx = c;
  }
  try {
    return toJson(spec.request, fromJson(spec.request, obj)) as JsonObject;
  } catch (e) {
    throw new FormError(spec.request.typeName, e instanceof Error ? e.message : String(e));
  }
}
