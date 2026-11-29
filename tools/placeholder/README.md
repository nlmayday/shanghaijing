# tools/placeholder

归属：D（P0-D03）。占位图生成、资源清单生成与校验、占位报告。`make assets` 调用 `build`，`make assets-report` 调用 `report`。

## 资源清单 `web/public/packs/manifest.json`（生成物，不进 git）

```json
{ "version": 1, "build": "3f2a…（16 位内容哈希）", "entries": [
  { "id": "SKL_QMJA1_DEFAULT_ICON_V001", "type": "icon", "file": "icons/SKL_QMJA1_DEFAULT_ICON_V001.png",
    "width": 512, "height": 512, "placeholder": true, "license": "SHJ_PLACEHOLDER" }
] }
```

- `id`：资源 ID，`03_content/13`§2 的命名；`file` 相对 `web/public/packs/`。
- `type`：`icon`、`portrait`、`art`、`emblem`、`decor`、`ground`、`landmark`（单张 PNG），`sprite`、`tileset`（Flare 转换产物的 JSON，帧表格式见 `tools/assetpack/src/sprites.ts`）。
- `placeholder`：`art/<类别>/<资源ID>.png` 存在时为 `false`，文件换成正式图。
- `build`：资源包内容哈希（16 位十六进制），任何打包文件变化都会变；客户端据此判断缓存是否过期并给资源地址加版本参数。
- `license`：`ASSET_LICENSES.csv` 的 `resource_id`；找不到时：开发模式跳过这张图、打印警告、继续用占位；`ASSETS_STRICT=1`（门禁的公开仓库与许可检查）时构建失败（ART-AT-012，裁决 d7）。`art/` 下以 `_` 开头的目录不扫描。`web/public/packs/licenses.json` 是用到的许可行，供版权信息页。

登记来源：`data/config` 里出现的全部资源 ID；正式数据录入前用 `fixtures/registry.yaml`。Flare 精灵的 ID 是 `MON_FLARE<名字>_DEFAULT_SPRITE_V001` 这一类（`src/flare.ts`），全部是占位。

## 登记增量与 Flare 映射 `data/assets/registry.yaml`（P1-D14）

配置里还没有引用的资源写在 `ids`（如 HUD 位图图标）。`flare_sprites` 把我们的精灵 ID 映射到转换后的 Flare 精灵（`sprites/<组>/<名>.json`）：有 Flare 包且没有正式图时清单条目指向 Flare 文件，`license` 是该 ID 自己在 `ASSET_LICENSES.csv` 的一行；没有 Flare 包时退回生成的占位图。预警形状不出图（DEC-2026-114），不登记。
