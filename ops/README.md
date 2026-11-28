# ops

归属：D。

GM 试验场、数值工作台、运营后台。不打进玩家包。

## 数值工作台（P0-D16）

- `pnpm -C ops dev`：本机开发，计算接口转给 `make workbench`（127.0.0.1:18000）。
- `pnpm -C ops build`：构建到 `ops/dist`，`make deploy` 部署到开发机的 ops-web（端口见 `deploy/PORTS.md`），计算接口由 nginx 同源转给 workbench。
- 页面清单与表单规格在 `src/app/pages.ts`；表单只收输入，单位换算在 `src/api/units.ts`（字符串十进制，不经浮点）；页面上的数字全部来自接口响应。
- 样式只用 `web/src/styles/tokens.css` 的变量；文案在 `src/i18n/zh.ts`。`src/static.test.ts` 检查这些约束。

归属规则见 `docs/tasks/README.md` 第 2 节。别的线需要改这里，在归属线文件的“他方请求”里登记。
