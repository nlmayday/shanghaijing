// 客户端冒烟的目标地址：SHJ_WEB_URL 直接给出玩家网页地址；没给时用 SHJ_DEV_HOST 加 player-web 的端口（deploy/PORTS.md）。
const PLAYER_WEB_PORT = 18020;

export function webBaseURL(): string {
  const direct = process.env["SHJ_WEB_URL"];
  if (direct) return direct;
  const host = process.env["SHJ_DEV_HOST"];
  if (host) return `http://${host}:${PLAYER_WEB_PORT}`;
  throw new Error("设置 SHJ_WEB_URL 或 SHJ_DEV_HOST，指向玩家网页");
}
