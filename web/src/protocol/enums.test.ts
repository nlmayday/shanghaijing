// 纯 TS 枚举表与金样例、生成代码三方对照（DEC-2026-118①）。
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { renderEnums } from "../../scripts/gen-proto-enums";
import { LoginOutcome as PbLoginOutcome, RealNameCheck as PbRealNameCheck } from "../gen/shj/v1/account_pb";
import { ErrorCode as PbErrorCode } from "../gen/shj/v1/errors_pb";
import {
  ERROR_CODE_PREFIX,
  ErrorCode,
  LOGIN_OUTCOME_PREFIX,
  LoginOutcome,
  REAL_NAME_CHECK_PREFIX,
  RealNameCheck,
} from "./enums";
import { loadGolden } from "./testing/golden";

const golden = loadGolden();

const tables = [
  { full: "shj.v1.ErrorCode", prefix: ERROR_CODE_PREFIX, table: ErrorCode, generated: PbErrorCode },
  { full: "shj.v1.LoginOutcome", prefix: LOGIN_OUTCOME_PREFIX, table: LoginOutcome, generated: PbLoginOutcome },
  { full: "shj.v1.RealNameCheck", prefix: REAL_NAME_CHECK_PREFIX, table: RealNameCheck, generated: PbRealNameCheck },
] as const;

function numericEntries(e: object): [string, number][] {
  return Object.entries(e).filter((kv): kv is [string, number] => typeof kv[1] === "number");
}

describe.each(tables)("$full", ({ full, prefix, table, generated }) => {
  it("与金样例逐项相同（名字去前缀、编号一致、不多不少）", () => {
    const values = golden.enums[full] ?? [];
    expect(values.length).toBeGreaterThan(1);
    const want = values.map((v) => [v.name.slice(prefix.length), v.number]);
    expect(values.every((v) => v.name.startsWith(prefix))).toBe(true);
    expect(Object.entries(table)).toEqual(want);
  });

  it("与 protobuf-es 生成的枚举相同", () => {
    expect(Object.entries(table).sort()).toEqual(numericEntries(generated).sort());
  });
});

describe("生成文件", () => {
  it("src/protocol/enums.ts 与生成脚本的输出一致（不一致时执行 node scripts/gen-proto-enums.ts）", () => {
    const onDisk = readFileSync(new URL("./enums.ts", import.meta.url), "utf8");
    expect(onDisk).toBe(renderEnums(golden.enums));
  });
});
