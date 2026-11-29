// 测试用：读样例地图的期望烘焙产物（data/maps/test_s05_square）。不进正式构建。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

export function readSampleJson(file: string): unknown {
  const url = new URL(`../../../../data/maps/test_s05_square/${file}`, import.meta.url);
  return JSON.parse(readFileSync(fileURLToPath(url), "utf8")) as unknown;
}
