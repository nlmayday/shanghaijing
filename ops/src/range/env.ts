// 试验场页运行在哪种环境（P1-D16）：make range 起 ops 开发服务时设 VITE_SHJ_RANGE=1 与 VITE_SHJ_RANGE_WEB（玩家网页地址）；
// 其余（开发机部署的 ops）为开发机模式，GM 口令等由使用者填写。
import type { RangeConn } from "./api";

export const RANGE_HASH = "range";

export function rangeConnFromEnv(): RangeConn {
  return import.meta.env.VITE_SHJ_RANGE === "1" ? { kind: "local" } : { kind: "dev", key: "", session: "", operator: "" };
}

export function rangeWebFromEnv(): string {
  const v: unknown = import.meta.env.VITE_SHJ_RANGE_WEB;
  return typeof v === "string" ? v : "";
}
