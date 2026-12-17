# tools/placeholder

归属：D（P0-D03、P2-D16）。占位图生成、资源清单生成与校验、占位报告、序列帧图集与帧表、皮肤包、上传顺序。`make assets` 调用 `build`，`make assets-report` 调用 `report`，`deploy/publish_packs.sh` 调用 `plan`。规范见 `docs/architecture/assets.md`。

## 资源清单 `web/public/packs/manifest.json`（生成物，不进 git）

```json
{ "version": 1, "build": "3f2a…（16 位内容哈希）", "entries": [
  { "id": "SKL_QMJA1_DEFAULT_ICON_V001", "type": "icon", "file": "icons/SKL_QMJA1_DEFAULT_ICON_V001.1a2b3c4d.webp",
    "width": 512, "height": 512, "placeholder": true, "license": "SHJ_PLACEHOLDER" },
  { "id": "MON_M101_DEFAULT_SPRITE_V001", "type": "atlas", "file": "sprites/MON_M101_DEFAULT_SPRITE_V001.5e6f7a8b.webp",
    "frames": "sprites/MON_M101_DEFAULT_SPRITE_V001.9c0d1e2f.json",
    "width": 4032, "height": 1536, "placeholder": false, "license": "MON_M101_DEFAULT_SPRITE_V001" }
] }
```

- `id`：资源 ID，`03_content/13`§2 的命名；`file` 相对资源包根（`web/public/packs/`）。
- 文件名：我们打出的图与帧表都是 `<资源ID>.<哈希8>.<扩展名>`，哈希8 是写出内容 SHA-256 的前 8 位，内容不变名字不变；旧版本的文件在重新打包时删掉。`manifest.json`、`licenses.json` 和 Flare 转换产物（`flare/`）不带哈希。
- `type`：`icon`、`portrait`、`bust`、`art`、`illust`、`emblem`、`decor`、`ground`、`landmark`（单张 WebP；`keep_png` 列出的保留 PNG），`atlas`（两种：资源类型 ATLAS 的地表图集，单张图、没有 `frames`；以及 P2-D16 的序列帧图集，带 `frames`），`sprite`、`tileset`（Flare 转换产物的 JSON，帧表格式见 `tools/assetpack/src/sprites.ts`；没有 Flare 包时是生成的占位 WebP）。
- `frames`（可选，P2-D16）：序列帧图集的帧表，相对资源包根。只有 `art/sprites/` 的图集有。
- `fit`（可选）：有定稿图的地标（LANDMARK）的摆放规格 `{ srcSizePx, anchorPx, srcPxPerM, shadowRadiiM, shadowAlpha? }`，数字来自 `data/assets/landmark_fits.yaml`，源图尺寸从 PNG 读；格式、检查与新增步骤见 `docs/architecture/assets.md` 第 9 节。
- `width`、`height`：`file` 那张图的像素尺寸（序列帧图集是整张图集，格子大小看帧表的 `cell`）。
- `placeholder`：`art/` 里有这个 ID 的正式图时为 `false`。
- `build`：资源包内容哈希（16 位十六进制），任何打包文件（含帧表）变化都会变；客户端据此判断缓存是否过期并给资源地址加版本参数。
- `license`：`ASSET_LICENSES.csv` 的 `resource_id`；找不到时：开发模式跳过这张图、打印警告、继续用占位；`ASSETS_STRICT=1`（门禁的公开仓库与许可检查）时构建失败（ART-AT-012，裁决 d7）。`art/` 下以 `_` 开头的目录不扫描。`web/public/packs/licenses.json` 是用到的许可行，供版权信息页。

登记来源：`data/config` 里出现的全部资源 ID；正式数据录入前用 `fixtures/registry.yaml`。Flare 精灵的 ID 是 `MON_FLARE<名字>_DEFAULT_SPRITE_V001` 这一类（`src/flare.ts`），全部是占位。

## 序列帧图集（P2-D16）

`art/sprites/<资源ID>.png` 加同名 `<资源ID>.json` 帧表（格式见 `docs/architecture/assets.md` §4）。打包时：

- 校验帧表：`cell` 两个正整数；`anchor` 在格内；`directions` 恰为 `S,SW,W,NW,N,NE,E,SE`；必须有 `idle` 动作（客户端认 idle、walk 或 run、attack、hit、death，缺的退回 idle）；每个动作 `first`、`frames`、`ms`、`loop` 齐全且 `first+frames` 不超过图集列数，`hit_frame` 在动作内；图集宽高是格子的整数倍、行数为 8；`id` 字段（有的话）与文件名一致。任一不合格构建失败，错误写明资源 ID 与原因。
- 图集转无损带透明的 WebP（`data/assets/pipeline.yaml` 的 `sprite_atlas`，必须是 lossless，不缩放），帧表原样带上，只把 `image` 改成同目录下带哈希的 WebP 文件名。
- 有图集定稿的 ID 优先用定稿，不再用 Flare 映射或占位。
- 只有 PNG、没有帧表的序列帧（`art/sprites/` 下的，或别的类别里资源类型为 SPRITE 的）**不当正式图**：打印警告并跳过，这个 ID 照旧用 Flare 映射或占位。选警告而不是报错：与未登记许可的图一样，半成品放错位置不该挡住所有人的 `make assets`，而它永远不会进包。

## 皮肤包（P2-D16）

`art/_skins/<皮肤名>/` 与 `art/` 同样的类别目录结构，打出 `packs/skins/<皮肤名>/manifest.json`（加 `licenses.json`），只含皮肤覆盖的 ID：

```json
{ "version": 1, "skin": "xue", "build": "…", "entries": [
  { "id": "MON_M101_DEFAULT_SPRITE_V001", "type": "atlas", "file": "sprites/MON_M101_DEFAULT_SPRITE_V001.0a1b2c3d.webp",
    "frames": "sprites/MON_M101_DEFAULT_SPRITE_V001.4e5f6a7b.json",
    "width": 4032, "height": 1536, "placeholder": false, "license": "MON_M101_DEFAULT_SPRITE_V001@xue" }
] }
```

- `file`、`frames` 相对皮肤目录 `skins/<皮肤名>/`，客户端覆盖时自己补前缀（P2-C21，`web/src/assets/skin.ts`）。
- 皮肤的 ID 必须在基础清单里；基础是序列帧图集时皮肤也必须是图集，`cell`、`anchor`、`directions`、动作名集合与基础一致；基础不是图集时皮肤不能是图集。不符合的构建失败。
- 许可：每张皮肤图在 `ASSET_LICENSES.csv` 里要有 `<资源ID>@<皮肤名>` 一行（规则同上，缺了开发模式跳过并警告）。
- `packs/skins/` 每次整体重建。

## 上传顺序（P2-D16）

`node src/cli.ts plan [--out 目录]` 列出资源包上传对象存储的顺序：先全部图片，再帧表与其余数据，再皮肤清单，最后 `manifest.json`；以 `_` 或 `.` 开头的目录和文件不上传。每行 `文件<TAB>Cache-Control<TAB>Content-Type`：带哈希的文件永久缓存（`immutable`），清单与不带哈希的文件 `no-cache`。上传脚本见 `deploy/publish_packs.sh`。

## 登记增量与 Flare 映射 `data/assets/registry.yaml`（P1-D14）

配置里还没有引用的资源写在 `ids`（如 HUD 位图图标）。`flare_sprites` 把我们的精灵 ID 映射到转换后的 Flare 精灵（`sprites/<组>/<名>.json`）：有 Flare 包且没有正式图时清单条目指向 Flare 文件，`license` 是该 ID 自己在 `ASSET_LICENSES.csv` 的一行；没有 Flare 包时退回生成的占位图。预警形状不出图（DEC-2026-114），不登记。
