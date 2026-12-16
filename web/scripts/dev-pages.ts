// 开发页（样张页、世界原型调试项、#/world?sprite=qmj 动画预览）只在非 production 模式的构建里出现：
// `vite` 开发服务器与 `vite build --mode devhost`（deploy/deploy.sh 部署开发机用）带开发页，`vite build`（正式发布）不带。
export function devPagesFor(mode: string): boolean {
  return mode !== "production";
}
