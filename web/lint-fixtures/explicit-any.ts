// 夹具：使用 any，检查必须拒绝。
export function parse(raw: any): string {
  return String(raw);
}
