// 不依赖 protobuf 运行时的 protojson 编解码（DEC-2026-118①）。
// 只覆盖账号接口用到的字段种类；与 Go protojson 的一致性由 account-json.test.ts 对照金样例检查。
// 规则（与 protojson 一致）：
// - 编码：字段名用小驼峰；零值（空串、false、0、未知以外的 0 号枚举、空数组、未设置的子消息）省略；
//   int64 写成十进制字符串；枚举写值名，表里没有的编号写数字；设置了的空子消息写 {}。
// - 解码：小驼峰与原字段名都接受；null 当作未设置；int64、uint32 与 int32 接受数字或十进制字符串；
//   枚举接受值名或编号；未知字段、类型不符、越界都拒绝。

export type JsonValue = string | number | boolean | null | JsonValue[] | { [key: string]: JsonValue };
export type JsonObject = { [key: string]: JsonValue };

/** 枚举表：键是去掉前缀的值名，值是编号；JSON 里的名字是 prefix + 键。 */
export interface EnumKind {
  readonly prefix: string;
  readonly values: Readonly<Record<string, number>>;
}

export type FieldKind = "string" | "bool" | "uint32" | "int32" | "int64" | EnumKind | MessageSpec<unknown>;

/** [proto 字段名, 种类, 是否 repeated]。JSON 名是字段名的小驼峰写法，解码时两种写法都接受。 */
export type FieldSpec = readonly [protoName: string, kind: FieldKind, repeated?: boolean];

export interface MessageSpec<T> {
  readonly typeName: string;
  readonly fields: readonly FieldSpec[];
  /** 只用于类型推断，运行时不存在。 */
  readonly _type?: T;
}

export type MessageInit<T> = Partial<Omit<T, "$typeName">>;

/** 响应体不是该消息合法的 protojson。 */
export class ProtocolJsonError extends Error {
  override readonly name = "ProtocolJsonError";
}

type Fields = Record<string, unknown>;

const INT64_MIN = -(2n ** 63n);
const INT64_MAX = 2n ** 63n - 1n;
const UINT32_MAX = 2 ** 32 - 1;
const INT32_MIN = -(2 ** 31);
const INT32_MAX = 2 ** 31 - 1;
const DECIMAL = /^-?(0|[1-9][0-9]*)$/u;

function jsonName(protoName: string): string {
  return protoName.replace(/_([a-z0-9])/gu, (_, c: string) => c.toUpperCase());
}

function isSpec(kind: FieldKind): kind is MessageSpec<unknown> {
  return typeof kind === "object" && "typeName" in kind;
}

function isObject(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

function zeroOf(kind: FieldKind): unknown {
  if (kind === "string") return "";
  if (kind === "bool") return false;
  if (kind === "int64") return 0n;
  if (isSpec(kind)) return undefined;
  return 0;
}

export function createMessage<T>(spec: MessageSpec<T>, init: MessageInit<T> = {}): T {
  const out: Fields = { $typeName: spec.typeName };
  for (const [name, kind, repeated] of spec.fields) out[jsonName(name)] = repeated ? [] : zeroOf(kind);
  return { ...out, ...init } as T;
}

// ---------------------------------------------------------------- 编码

function encodeEnum(kind: EnumKind, n: number): JsonValue {
  const key = Object.keys(kind.values).find((k) => kind.values[k] === n);
  return key === undefined ? n : kind.prefix + key;
}

function encodeValue(kind: FieldKind, v: unknown): JsonValue {
  if (kind === "int64") return String(v);
  if (kind === "string" || kind === "bool" || kind === "uint32" || kind === "int32") return v as JsonValue;
  if (isSpec(kind)) return encodeMessage(kind, v);
  return encodeEnum(kind, v as number);
}

function isZero(kind: FieldKind, v: unknown): boolean {
  if (isSpec(kind)) return v === undefined || v === null;
  if (kind === "int64") return BigInt(v as bigint) === 0n;
  return v === zeroOf(kind);
}

export function encodeMessage<T>(spec: MessageSpec<T>, message: T): JsonObject {
  const src = message as Fields;
  const out: JsonObject = {};
  for (const [name, kind, repeated] of spec.fields) {
    const key = jsonName(name);
    const v = src[key];
    if (repeated) {
      const list = (v ?? []) as readonly unknown[];
      if (list.length > 0) out[key] = list.map((item) => encodeValue(kind, item));
    } else if (v !== undefined && !isZero(kind, v)) {
      out[key] = encodeValue(kind, v);
    }
  }
  return out;
}

// ---------------------------------------------------------------- 解码

function fail(path: string, what: string): never {
  throw new ProtocolJsonError(`${path}: ${what}`);
}

function decodeInteger(path: string, v: unknown): number | bigint {
  if (typeof v === "number") {
    if (!Number.isSafeInteger(v)) fail(path, "not an integer");
    return v;
  }
  if (typeof v === "string" && DECIMAL.test(v)) return BigInt(v);
  return fail(path, "not an integer");
}

function decodeInt64(path: string, v: unknown): bigint {
  const n = BigInt(decodeInteger(path, v));
  if (n < INT64_MIN || n > INT64_MAX) fail(path, "int64 out of range");
  return n;
}

function decodeRanged(path: string, v: unknown, min: number, max: number): number {
  const n = Number(decodeInteger(path, v));
  if (n < min || n > max) fail(path, "out of range");
  return n;
}

function decodeEnum(path: string, kind: EnumKind, v: unknown): number {
  if (typeof v === "string") {
    const key = v.startsWith(kind.prefix) ? v.slice(kind.prefix.length) : undefined;
    const n = key === undefined ? undefined : kind.values[key];
    return n ?? fail(path, `unknown enum value ${v}`);
  }
  if (typeof v === "number") return decodeRanged(path, v, INT32_MIN, INT32_MAX);
  return fail(path, "not an enum");
}

function decodeValue(path: string, kind: FieldKind, v: unknown): unknown {
  switch (kind) {
    case "string":
      return typeof v === "string" ? v : fail(path, "not a string");
    case "bool":
      return typeof v === "boolean" ? v : fail(path, "not a bool");
    case "int64":
      return decodeInt64(path, v);
    case "uint32":
      return decodeRanged(path, v, 0, UINT32_MAX);
    case "int32":
      return decodeRanged(path, v, INT32_MIN, INT32_MAX);
    default:
      return isSpec(kind) ? decodeAt(path, kind, v) : decodeEnum(path, kind, v);
  }
}

function decodeField(path: string, kind: FieldKind, repeated: boolean, v: unknown): unknown {
  if (!repeated) return decodeValue(path, kind, v);
  if (!Array.isArray(v)) return fail(path, "not an array");
  return v.map((item, i) => (item === null ? fail(`${path}[${i}]`, "null element") : decodeValue(`${path}[${i}]`, kind, item)));
}

function decodeAt<T>(path: string, spec: MessageSpec<T>, json: unknown): T {
  if (!isObject(json)) return fail(path, "not an object");
  const out = createMessage(spec) as Fields;
  const known = new Set<string>();
  for (const [name, kind, repeated = false] of spec.fields) {
    const key = jsonName(name);
    known.add(key).add(name);
    const v = json[key] !== undefined ? json[key] : json[name];
    if (v !== undefined && v !== null) out[key] = decodeField(`${path}.${key}`, kind, repeated, v);
  }
  const unknown = Object.keys(json).find((k) => !known.has(k));
  if (unknown !== undefined) fail(path, `unknown field ${unknown}`);
  return out as T;
}

export function decodeMessage<T>(spec: MessageSpec<T>, json: unknown): T {
  return decodeAt(spec.typeName, spec, json);
}
