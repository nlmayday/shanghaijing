// 从账号消息金样例生成纯 TS 枚举表 src/protocol/enums.ts（DEC-2026-118①）。
// 枚举表只有常量，不引 protobuf 运行时；每项的类型写成 protobuf-es 生成枚举的成员类型，
// 编号对不上时类型检查就失败。src/protocol/enums.test.ts 检查文件与本脚本输出一致。
// 用法：node scripts/gen-proto-enums.ts
import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

export interface GoldenEnumValue {
  readonly name: string;
  readonly number: number;
}

export type GoldenEnums = Readonly<Record<string, readonly GoldenEnumValue[]>>;

/** 生成文件引用的枚举：金样例里的全名 → 生成类型所在模块。 */
const SOURCES: readonly (readonly [fullName: string, module: string])[] = [
  ["shj.v1.ErrorCode", "../gen/shj/v1/errors_pb"],
  ["shj.v1.LoginOutcome", "../gen/shj/v1/account_pb"],
  ["shj.v1.RealNameCheck", "../gen/shj/v1/account_pb"],
];

function screamingSnake(name: string): string {
  return name.replace(/([a-z0-9])([A-Z])/gu, "$1_$2").toUpperCase();
}

function renderEnum(fullName: string, values: readonly GoldenEnumValue[]): string[] {
  const name = fullName.slice(fullName.lastIndexOf(".") + 1);
  const prefix = `${screamingSnake(name)}_`;
  const keys = values.map((v) => {
    if (!v.name.startsWith(prefix)) throw new Error(`${fullName}: ${v.name} 不以 ${prefix} 开头`);
    return { key: v.name.slice(prefix.length), number: v.number };
  });
  return [
    "",
    `export type ${name} = Pb${name};`,
    `export const ${screamingSnake(name)}_PREFIX = "${prefix}";`,
    `export const ${name}: {`,
    ...keys.map((k) => `  readonly ${k.key}: Pb${name}.${k.key};`),
    "} = {",
    ...keys.map((k) => `  ${k.key}: ${k.number},`),
    "};",
  ];
}

export function renderEnums(enums: GoldenEnums): string {
  const byModule = new Map<string, string[]>();
  for (const [full, mod] of SOURCES) {
    const name = full.slice(full.lastIndexOf(".") + 1);
    byModule.set(mod, [...(byModule.get(mod) ?? []), `${name} as Pb${name}`]);
  }
  const lines = [
    "// 由 scripts/gen-proto-enums.ts 从 proto/shj/v1/testdata/account_golden.json 生成，不手改（DEC-2026-118①）。",
    "// 账号客户端用这里的常量，不引 protobuf 运行时；类型就是 protobuf-es 生成的枚举类型。",
    ...[...byModule].sort(([a], [b]) => a.localeCompare(b)).map(([mod, names]) => `import type { ${names.join(", ")} } from "${mod}";`),
  ];
  for (const [full] of SOURCES) {
    const values = enums[full];
    if (!values) throw new Error(`金样例里没有枚举 ${full}`);
    lines.push(...renderEnum(full, values));
  }
  return `${lines.join("\n")}\n`;
}

function main(): void {
  const golden = fileURLToPath(new URL("../../proto/shj/v1/testdata/account_golden.json", import.meta.url));
  const target = fileURLToPath(new URL("../src/protocol/enums.ts", import.meta.url));
  const doc = JSON.parse(readFileSync(golden, "utf8")) as { readonly enums: GoldenEnums };
  writeFileSync(target, renderEnums(doc.enums));
  console.log(`已生成 ${target}`);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) main();
