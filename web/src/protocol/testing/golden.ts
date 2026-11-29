// 测试用：读入库的账号消息金样例（proto/shj/v1/testdata/account_golden.json，DEC-2026-118①）。
import { readFileSync } from "node:fs";
import type { JsonValue } from "../json-codec";

export interface GoldenCase {
  readonly name: string;
  readonly type: string;
  readonly json: JsonValue;
  readonly accepts?: readonly JsonValue[];
  readonly rejects?: readonly JsonValue[];
}

export interface Golden {
  readonly enums: Readonly<Record<string, readonly { readonly name: string; readonly number: number }[]>>;
  readonly cases: readonly GoldenCase[];
}

export const GOLDEN_URL = new URL("../../../../proto/shj/v1/testdata/account_golden.json", import.meta.url);

export function loadGolden(): Golden {
  return JSON.parse(readFileSync(GOLDEN_URL, "utf8")) as Golden;
}
