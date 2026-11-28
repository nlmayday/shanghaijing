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
