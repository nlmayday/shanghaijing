// 本机试验场入口（P1-D15 配套）：只在 make range 起的 vite 开发服务里打开（tools/range/run.sh 设 VITE_SHJ_RANGE=1）。
// 开发机部署构建（--mode devhost）与正式发布构建一律关闭，入口代码在这两种构建里被摇树去掉（chunks.test 守着）。
export function rangeEntryFor(mode: string, flag: string | undefined): boolean {
  return mode === "development" && flag === "1";
}
