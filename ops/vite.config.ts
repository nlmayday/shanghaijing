// 数值工作台网页（P0-D16）。构建到 ops/dist，由 deploy/deploy.sh 部署到开发机的 ops-web（deploy/PORTS.md）；
// 不打进玩家包。开发服务器把计算接口转给本机 `make workbench`（127.0.0.1:18000）。
import react from "@vitejs/plugin-react";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

const root = fileURLToPath(new URL(".", import.meta.url));

// make range（P1-D16）：SHJ_RANGE_GAME 指向本机试验场游戏服，试验场页的 /range/ 接口经此同源转发。
const rangeGame = process.env.SHJ_RANGE_GAME;

export default defineConfig({
  root,
  plugins: [react()],
  base: "./",
  server: {
    host: "127.0.0.1",
    proxy: {
      "/shj.v1.CalcService/": "http://127.0.0.1:18000",
      ...(rangeGame ? { "/range/": rangeGame } : {}),
    },
  },
  build: {
    target: "es2022",
    sourcemap: false,
  },
  test: {
    environment: "node",
    include: ["src/**/*.test.{ts,tsx}"],
  },
});
