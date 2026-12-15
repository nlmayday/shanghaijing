// 角色删除与恢复消息（P2-B16）的字段表与枚举表，用 protobuf 运行时再做一层对照。
// 金样例已含这几条，由 account-json.test.ts 一并对照；为了登录分包预算，字段表单独放在这里按需加载，不并入 ACCOUNT_SPECS 与 enums.ts。
import { fromJson, toJson, type DescMessage, type JsonValue } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import * as pb from "../gen/shj/v1/account_pb";
import { decodeMessage, encodeMessage, type MessageSpec } from "./json-codec";
import {
  CharacterDeleteViewSpec,
  CharacterLifecycleSpec,
  CharacterLifecycleState,
  DeleteBlockReason,
  DeleteCharacterRequestSpec,
  DeleteCharacterResponseSpec,
  DeleteNotice,
  DeleteQuotaSpec,
  GetCharacterDeleteViewRequestSpec,
  GetCharacterDeleteViewResponseSpec,
  LIFECYCLE_SPECS,
  ListCharacterLifecyclesRequestSpec,
  ListCharacterLifecyclesResponseSpec,
  RestoreBlockReason,
  RestoreCharacterRequestSpec,
  RestoreCharacterResponseSpec,
  ReverifyIdentityRequestSpec,
  ReverifyIdentityResponseSpec,
  ReverifyPurpose,
} from "./lifecycle-json";

const LIFE = {
  characterId: "7",
  state: "CHARACTER_LIFECYCLE_STATE_PENDING_DELETE",
  purgeAtUnixMs: "1800000000000",
  restoreBlock: "RESTORE_BLOCK_REASON_NO_SLOT",
  deletedAtUnixMs: "1799000000000",
};

const VIEW = {
  characterId: "7",
  name: "甲",
  recycleDays: 7,
  blocks: ["DELETE_BLOCK_REASON_ONLINE", "DELETE_BLOCK_REASON_QUOTA"],
  quota: { used: 3, limit: 3, windowDays: 30, nextAvailableAtUnixMs: "1800000000000" },
  notices: ["DELETE_NOTICE_MARKET_ESCROW", "DELETE_NOTICE_DIVIDEND"],
};

type Sample = readonly [MessageSpec<unknown>, DescMessage, unknown];

const SAMPLES: readonly Sample[] = [
  [ListCharacterLifecyclesRequestSpec, pb.ListCharacterLifecyclesRequestSchema, {}],
  [ListCharacterLifecyclesResponseSpec, pb.ListCharacterLifecyclesResponseSchema, { lifecycles: [LIFE] }],
  [CharacterLifecycleSpec, pb.CharacterLifecycleSchema, LIFE],
  [GetCharacterDeleteViewRequestSpec, pb.GetCharacterDeleteViewRequestSchema, { characterId: "7" }],
  [GetCharacterDeleteViewResponseSpec, pb.GetCharacterDeleteViewResponseSchema, { view: VIEW }],
  [CharacterDeleteViewSpec, pb.CharacterDeleteViewSchema, VIEW],
  [DeleteQuotaSpec, pb.DeleteQuotaSchema, VIEW.quota],
  [
    ReverifyIdentityRequestSpec,
    pb.ReverifyIdentityRequestSchema,
    { requestId: "r1", password: "pw", purpose: "REVERIFY_PURPOSE_DELETE_CHARACTER", characterId: "7", deviceId: "d" },
  ],
  [ReverifyIdentityResponseSpec, pb.ReverifyIdentityResponseSchema, { reverifyToken: "tk", expiresAtUnixMs: "1800000000000" }],
  [DeleteCharacterRequestSpec, pb.DeleteCharacterRequestSchema, { requestId: "r2", characterId: "7", confirmName: "甲", reverifyToken: "tk" }],
  [DeleteCharacterResponseSpec, pb.DeleteCharacterResponseSchema, { lifecycle: LIFE }],
  [RestoreCharacterRequestSpec, pb.RestoreCharacterRequestSchema, { requestId: "r3", characterId: "7" }],
  [
    RestoreCharacterResponseSpec,
    pb.RestoreCharacterResponseSchema,
    { lifecycle: { ...LIFE, state: "CHARACTER_LIFECYCLE_STATE_ACTIVE" }, character: { characterId: "7", name: "甲", classId: "qmj", realmNode: 1 } },
  ],
];

describe("删除与恢复消息的字段表", () => {
  it("每条消息都有字段表，类型名对得上生成描述", () => {
    expect(LIFECYCLE_SPECS.map((s) => s.typeName).sort()).toEqual(SAMPLES.map(([s]) => s.typeName).sort());
    for (const [spec, schema] of SAMPLES) expect(spec.typeName).toBe(schema.typeName);
  });

  it.each(SAMPLES.map(([spec, schema, json]) => [spec.typeName, spec, schema, json] as const))(
    "%s：解码与 protobuf 运行时一致，再编码得到原 JSON",
    (_name, spec, schema, json) => {
      expect(decodeMessage(spec, json)).toEqual(fromJson(schema, json as JsonValue));
      expect(encodeMessage(spec, decodeMessage(spec, json))).toEqual(toJson(schema, fromJson(schema, json as JsonValue)));
    },
  );
});

describe("删除与恢复枚举表", () => {
  it("编号与生成的枚举一致", () => {
    const pairs: readonly (readonly [Record<string, number>, Record<string, string | number>, string])[] = [
      [CharacterLifecycleState, pb.CharacterLifecycleState, "CHARACTER_LIFECYCLE_STATE_"],
      [RestoreBlockReason, pb.RestoreBlockReason, "RESTORE_BLOCK_REASON_"],
      [DeleteBlockReason, pb.DeleteBlockReason, "DELETE_BLOCK_REASON_"],
      [DeleteNotice, pb.DeleteNotice, "DELETE_NOTICE_"],
      [ReverifyPurpose, pb.ReverifyPurpose, "REVERIFY_PURPOSE_"],
    ];
    for (const [table, generated] of pairs) {
      const names = Object.entries(generated).filter((e): e is [string, number] => typeof e[1] === "number");
      expect(Object.keys(table).sort()).toEqual(names.map(([k]) => k).sort());
      for (const [k, v] of names) expect(table[k]).toBe(v);
    }
  });
});
