// 各页签共用的入参：连接方式、已连上的试验场、下载函数。
import type { RangeConn, RangeSession } from "./api";

export interface TabProps {
  readonly conn: RangeConn;
  readonly session?: RangeSession;
  readonly download: (name: string, text: string) => void;
}

/** 角色目标：GmTarget 的 protojson。 */
export function characterTarget(id: string): { characterId: string } {
  return { characterId: id };
}
