# web

归属：C。

玩家客户端：React 界面 + PixiJS 世界。规范见 `AGENTS.md` 第 6、7 节。

## 命令

```sh
pnpm -C web dev            # 本机开发服务器（带开发页：样张页等）
pnpm -C web check          # 检查规则、类型检查、测试、构建与包体积预算，make check 调用它
pnpm -C web build          # 正式构建（不含开发页）
pnpm -C web build:devhost  # 部署到开发机用的构建（含开发页）
```

## 目录

| 目录 | 层 | 内容 |
|---|---|---|
| `src/app` | 入口 | 路由、首屏、懒加载的系统面板（`app/panels/<id>/`）、开发页（`app/dev/`） |
| `src/world` | 渲染层 | PixiJS 世界，整个目录懒加载 |
| `src/ui` | HUD 与面板控件 | 通用控件，样式只用 tokens |
| `src/net` | 网络层 | 编解码、连接与重连 |
| `src/state` | 状态层 | 服务端快照与标注过的本地预测 |
| `src/assets` | 资源层 | 资源清单、按 ID 加载、缓存与降级 |
| `src/styles` | 样式 | `tokens.css` 与全局样式 |
| `src/i18n` | 文案 | 文案表与取用函数 |
| `src/gen` | 生成代码 | `make gen` 由 proto 生成，不手改，不进 git；新检出先 `make gen` |

## 检查规则

`eslint.config.js` 与 `scripts/check-styles.ts`：不用 `any`；`src` 里不写中文字面量（文案表 `src/i18n/locales/` 除外）；
不写裸色值和裸像素值（`tokens.css` 除外）；不写资源文件路径（`src/assets/` 除外）。
`scripts/check-i18n.ts` 对照文案表与代码（未用的键、缺失的键、键名格式 `loc.<域>.<对象>[.<字段>]`）。
`lint-fixtures/` 是每条规则会被拒绝的夹具，由 `scripts/lint-rules.test.ts` 检查。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。

## 包体积预算怎么算

预算在 `budget.config.json`，由 `scripts/check-budget.ts` 在构建后检查，按玩家打开某个界面时实际新增下载的量（gzip）算：

- 每个懒加载入口算它的静态导入链，减去打开它之前一定已经下载的分包（首屏，以及引用它的分包）。
- 第三方库自己懒加载的分包（`ownedDynamic`，如 PixiJS 内部的分包）算进引用它的那个单元，不单列。
- 互斥分包组（`exclusiveDynamic`）在一个单元里只算组内最大的那个（总指挥 2026-12-25）。PixiJS 按浏览器能力只下载一套渲染器（WebGL、WebGPU、Canvas 三选一），所以世界模块按入口链加最大的那套渲染器计，它们共用的分包照常计入。2026-12-25 实测进世界只下载了 `WebGLRenderer`。
- 文案表按场景分包：首屏只放白名单里的文案（`src/i18n/locales/first-screen.ts`）；世界文案随世界分包加载；游戏内错误码、技能说明等长文案在世界后加载表里，会话开始前异步加载，有单独的预算类别。
- 配置 JSON 里写给人看的说明字段（`note`、`xxxNote`）打包时去掉（`scripts/strip-json-notes.ts`），代码不能读这些字段。
