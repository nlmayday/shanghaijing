// 手写编解码与 Go protojson 金样例逐条双向对照（DEC-2026-118①）。
// 测试里可以用 protobuf 运行时做第二份参照：它只进测试，不进任何分包。
import { fromJson, type DescMessage, type JsonValue as PbJsonValue } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import * as accountPb from "../gen/shj/v1/account_pb";
import { ErrorReplySchema } from "../gen/shj/v1/errors_pb";
import { ACCOUNT_SPECS, CharacterAppearanceSpec, CreateCharacterRequestSpec, LoginResponseSpec } from "./account-json";
import { createMessage, decodeMessage, encodeMessage, ProtocolJsonError, type MessageSpec } from "./json-codec";
import { LIFECYCLE_SPECS } from "./lifecycle-json";
import { loadGolden } from "./testing/golden";

const golden = loadGolden();
// 生命周期消息的字段表为登录分包预算单独放在 lifecycle-json.ts，这里与 ACCOUNT_SPECS 合并对照金样例。
// LIFECYCLE_SPECS 还含三个内嵌消息，它们没有独立样例，经外层消息的样例覆盖；ACCOUNT_SPECS 只列外层消息，这里同样只取外层。
const NESTED = new Set(["shj.v1.CharacterLifecycle", "shj.v1.CharacterDeleteView", "shj.v1.DeleteQuota"]);
const ALL_SPECS: readonly MessageSpec<unknown>[] = [
  ...ACCOUNT_SPECS,
  ...LIFECYCLE_SPECS.filter((s) => !NESTED.has(s.typeName)),
];
const specs = new Map(ALL_SPECS.map((s) => [s.typeName, s]));

function isMessageDesc(v: unknown): v is DescMessage {
  return typeof v === "object" && v !== null && "kind" in v && v.kind === "message";
}

const exported: unknown[] = [...Object.values(accountPb), ErrorReplySchema];
const schemas = new Map(exported.filter(isMessageDesc).map((d) => [d.typeName, d]));

function specFor(type: string): MessageSpec<unknown> {
  const spec = specs.get(type);
  if (!spec) throw new Error(`没有 ${type} 的字段表`);
  return spec;
}

function schemaFor(type: string): DescMessage {
  const schema = schemas.get(type);
  if (!schema) throw new Error(`没有 ${type} 的生成描述`);
  return schema;
}

describe("金样例覆盖", () => {
  it("每个字段表都有样例，每个样例类型都有字段表", () => {
    const types = new Set(golden.cases.map((c) => c.type));
    expect([...specs.keys()].sort()).toEqual([...types].sort());
  });

  it("样例数量不少于消息数的两倍，且含 accepts 与 rejects", () => {
    expect(golden.cases.length).toBeGreaterThanOrEqual(ALL_SPECS.length * 2);
    expect(golden.cases.some((c) => (c.accepts?.length ?? 0) > 0)).toBe(true);
    expect(golden.cases.some((c) => (c.rejects?.length ?? 0) > 0)).toBe(true);
  });
});

describe.each(golden.cases)("$name", (c) => {
  const spec = specFor(c.type);
  const schema = schemaFor(c.type);

  it("解码结果与 protobuf 运行时一致", () => {
    expect(decodeMessage(spec, c.json)).toEqual(fromJson(schema, c.json as PbJsonValue));
  });

  it("编码解码结果得到与 Go protojson 相同的 JSON", () => {
    expect(encodeMessage(spec, decodeMessage(spec, c.json))).toEqual(c.json);
  });

  it("编码运行时构造的对象同样得到 Go protojson 的 JSON", () => {
    expect(encodeMessage(spec, fromJson(schema, c.json as PbJsonValue))).toEqual(c.json);
  });

  it.each(c.accepts ?? [])("protojson 接受的写法解码结果相同：%j", (input) => {
    expect(decodeMessage(spec, input)).toEqual(decodeMessage(spec, c.json));
  });

  it.each(c.rejects ?? [])("protojson 拒绝的输入同样拒绝：%j", (input) => {
    expect(() => decodeMessage(spec, input)).toThrow(ProtocolJsonError);
  });
});

describe("构造与编码", () => {
  it("createMessage 补齐默认值并带类型名", () => {
    expect(createMessage(LoginResponseSpec)).toEqual(fromJson(accountPb.LoginResponseSchema, {}));
  });

  it("子消息存在但为空时编码为 {}，不存在时省略", () => {
    const withEmpty = createMessage(CreateCharacterRequestSpec, { name: "n", appearance: createMessage(CharacterAppearanceSpec) });
    expect(encodeMessage(CreateCharacterRequestSpec, withEmpty)).toEqual({ name: "n", appearance: {} });
    expect(encodeMessage(CreateCharacterRequestSpec, createMessage(CreateCharacterRequestSpec, { name: "n" }))).toEqual({ name: "n" });
  });

  it("响应体不是对象时拒绝", () => {
    for (const bad of [null, "x", 1, [], undefined]) {
      expect(() => decodeMessage(LoginResponseSpec, bad)).toThrow(ProtocolJsonError);
    }
  });
});
